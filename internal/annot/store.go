package annot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Companion files store GoGoPDF annotations next to the PDF they belong to:
// example.pdf -> example.pdf.GoGoPDF.json. The original PDF is never modified
// by the companion store.
const (
	// StoreVersion is the current companion-file format version.
	StoreVersion = 1
	// CompanionSuffix is appended to a PDF path to name its companion file.
	CompanionSuffix = ".GoGoPDF.json"
)

// Store errors. Callers match them with errors.Is to choose the right prompt
// or recovery step.
var (
	// ErrCorrupt reports a companion file that cannot be parsed or fails
	// validation. The file is left untouched for the user to inspect.
	ErrCorrupt = errors.New("annotation file is corrupt")
	// ErrUnsupportedVersion reports a companion file written by a newer
	// GoGoPDF with a format version this build cannot read.
	ErrUnsupportedVersion = errors.New("unsupported annotation file version")
	// ErrFingerprint reports that a companion file belongs to a different
	// revision of the PDF than the one being opened.
	ErrFingerprint = errors.New("document fingerprint mismatch")
	// ErrNotFound reports that no companion file matched a fingerprint.
	ErrNotFound = errors.New("annotation file not found")
)

// DocumentRef identifies the PDF a companion file was saved for. The
// fingerprint is a hash of the complete file contents, so it changes whenever
// the PDF changes and is independent of its path or name.
type DocumentRef struct {
	Fingerprint string `json:"fingerprint"`
	Name        string `json:"name,omitempty"`
	Pages       int    `json:"pages,omitempty"`
	Size        int64  `json:"size,omitempty"`
}

// File is the on-disk companion document.
type File struct {
	Version     int          `json:"version"`
	Document    DocumentRef  `json:"document"`
	Annotations []Annotation `json:"annotations"`
	SavedAt     time.Time    `json:"savedAt,omitempty"`
}

// CompanionPath returns the companion file path for a PDF path.
func CompanionPath(pdfPath string) string { return pdfPath + CompanionSuffix }

// FingerprintFile returns the content fingerprint of the file at path. It
// streams the file in fixed-size blocks so large PDFs are not loaded into
// memory.
func FingerprintFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return Fingerprint(f)
}

// Fingerprint returns the content fingerprint of r.
func Fingerprint(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// FingerprintBytes returns the content fingerprint of data.
func FingerprintBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Save writes f to the companion file of pdfPath. Version and SavedAt are
// filled in. The write is atomic: the JSON is written to a temporary file in
// the same directory and then renamed over the target, so a crash or a full
// disk never leaves a half-written companion file behind.
func Save(pdfPath string, f *File) error {
	if pdfPath == "" {
		return errors.New("annotation store: empty pdf path")
	}
	if f == nil {
		return errors.New("annotation store: nil file")
	}
	if f.Document.Fingerprint == "" {
		return errors.New("annotation store: missing document fingerprint")
	}
	out := *f
	out.Version = StoreVersion
	out.SavedAt = time.Now().UTC()
	if out.Annotations == nil {
		out.Annotations = []Annotation{}
	}
	for i, a := range out.Annotations {
		if err := a.Validate(); err != nil {
			return fmt.Errorf("annotation store: annotation %d: %w", i, err)
		}
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("annotation store: encode: %w", err)
	}
	data = append(data, '\n')
	if err := writeAtomic(CompanionPath(pdfPath), data); err != nil {
		return fmt.Errorf("annotation store: %w", err)
	}
	return nil
}

// writeAtomic replaces path with data through a temporary sibling file.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	// CreateTemp uses 0600; companion files are ordinary user data.
	if err := os.Chmod(tmpName, 0o644); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// Read parses and validates a companion file, without checking it against the
// PDF. It returns ErrUnsupportedVersion for a newer format and ErrCorrupt for
// malformed content.
func Read(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := parseFile(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return f, nil
}

func parseFile(data []byte) (*File, error) {
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if f.Version > StoreVersion {
		return nil, fmt.Errorf("%w: file version %d, supported up to %d", ErrUnsupportedVersion, f.Version, StoreVersion)
	}
	if f.Version < 1 {
		return nil, fmt.Errorf("%w: missing or invalid version %d", ErrCorrupt, f.Version)
	}
	if strings.TrimSpace(f.Document.Fingerprint) == "" {
		return nil, fmt.Errorf("%w: missing document fingerprint", ErrCorrupt)
	}
	if err := validateList(f.Annotations); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if f.Annotations == nil {
		f.Annotations = []Annotation{}
	}
	return &f, nil
}

func validateList(list []Annotation) error {
	seen := make(map[string]struct{}, len(list))
	for i, a := range list {
		if err := a.Validate(); err != nil {
			return fmt.Errorf("annotation %d: %w", i, err)
		}
		if _, dup := seen[a.ID]; dup {
			return fmt.Errorf("annotation %d: duplicate id %q", i, a.ID)
		}
		seen[a.ID] = struct{}{}
	}
	return nil
}

// Load reads the companion file for pdfPath and checks that it belongs to the
// PDF with the given fingerprint. When the fingerprint differs, the parsed
// file is still returned together with an error wrapping ErrFingerprint so the
// caller can offer to keep or discard the annotations.
func Load(pdfPath, fingerprint string) (*File, error) {
	f, err := Read(CompanionPath(pdfPath))
	if err != nil {
		return nil, err
	}
	if f.Document.Fingerprint != fingerprint {
		return f, fmt.Errorf("%w: file belongs to %s, document is %s", ErrFingerprint, f.Document.Fingerprint, fingerprint)
	}
	return f, nil
}

// LoadFrom reads a companion file from an explicit path (for example one the
// user located after moving the PDF) and verifies its fingerprint. A mismatch
// returns the parsed file together with an error wrapping ErrFingerprint.
func LoadFrom(path, fingerprint string) (*File, error) {
	f, err := Read(path)
	if err != nil {
		return nil, err
	}
	if f.Document.Fingerprint != fingerprint {
		return f, fmt.Errorf("%w: file belongs to %s, document is %s", ErrFingerprint, f.Document.Fingerprint, fingerprint)
	}
	return f, nil
}

// FindByFingerprint searches dir (not recursively) for a companion file that
// belongs to the PDF with the given fingerprint. It returns the companion
// file path of the first match. This recovers annotations after a PDF was
// moved or renamed while its companion kept the old name: the old companion
// still matches the content fingerprint and can be loaded with LoadFrom. The
// orphaned companion is left in place; candidates are checked in name order
// and unreadable or unrelated files are ignored.
func FindByFingerprint(dir, fingerprint string) (string, error) {
	if fingerprint == "" {
		return "", ErrNotFound
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, CompanionSuffix) {
			continue
		}
		path := filepath.Join(dir, name)
		f, err := Read(path)
		if err != nil || f.Document.Fingerprint != fingerprint {
			continue
		}
		return path, nil
	}
	return "", ErrNotFound
}
