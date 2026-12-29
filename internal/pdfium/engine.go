package pdfium

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	gopdfium "github.com/klippa-app/go-pdfium"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/multi_threaded"
)

// Engine owns the shared go-pdfium multi_threaded worker pool. PDFium is
// initialized once per process: the pool starts its worker in the background
// and hands out one instance at a time.
type Engine struct {
	pool gopdfium.Pool

	mu           sync.Mutex
	nextHandle   uintptr
	bookmarkRefs map[uintptr]string
	bookmarkIDs  map[string]uintptr
}

var (
	engineMu   sync.Mutex
	shared     *Engine
	sharedErr  error
	workerInit sync.Once
)

// LoadEngine returns the process-wide PDFium engine, starting the worker pool
// on first use. path optionally names the pdfium-worker executable or a
// directory that holds it. An empty path searches the directory beside the
// executable, the working directory and PATH. The pool must be closed with
// Shutdown when the application exits.
func LoadEngine(path string) (*Engine, error) {
	engineMu.Lock()
	defer engineMu.Unlock()
	if shared != nil {
		return shared, nil
	}
	if sharedErr != nil {
		return nil, sharedErr
	}
	worker, err := resolveWorker(path)
	if err != nil {
		sharedErr = err
		return nil, err
	}
	// Each open document holds one pool instance for as long as it is
	// displayed. A window keeps up to eight tab viewers, and a refresh opens
	// its replacement before closing the document it replaces.
	pool := multi_threaded.Init(multi_threaded.Config{
		MinIdle:  1,
		MaxIdle:  2,
		MaxTotal: 10,
		Command: multi_threaded.Command{
			BinPath:      worker,
			StartTimeout: 30 * time.Second,
		},
	})
	shared = &Engine{
		pool:         pool,
		bookmarkRefs: make(map[uintptr]string),
		bookmarkIDs:  make(map[string]uintptr),
	}
	return shared, nil
}

// Shutdown stops the worker pool and releases its processes. It is safe to
// call when no engine was started.
func Shutdown() error {
	engineMu.Lock()
	defer engineMu.Unlock()
	if shared == nil {
		return nil
	}
	err := shared.pool.Close()
	shared = nil
	sharedErr = nil
	return err
}

// workerName is the file name of the pdfium-worker executable on goos.
// Windows appends an .exe suffix that os.Stat does not add, so every probe
// below uses the full name.
func workerName(goos string) string {
	if goos == "windows" {
		return "pdfium-worker.exe"
	}
	return "pdfium-worker"
}

func resolveWorker(override string) (string, error) {
	name := workerName(runtime.GOOS)
	candidates := make([]string, 0, 8)
	if override != "" {
		if info, err := os.Stat(override); err == nil && info.IsDir() {
			candidates = append(candidates, filepath.Join(override, name))
		} else {
			candidates = append(candidates, override)
		}
	}
	if env := os.Getenv("GOGOPDF_PDFIUM_WORKER"); env != "" {
		candidates = append(candidates, env)
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), name))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, name),
			filepath.Join(wd, "build", name),
			filepath.Join(wd, "cmd", "pdfium-worker", name),
		)
	}
	if found, err := exec.LookPath(name); err == nil {
		candidates = append(candidates, found)
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%w: cannot locate %s; build cmd/pdfium-worker or set Options.LibraryPath", ErrLibrary, name)
}

func (e *Engine) instance(ctx context.Context) (gopdfium.Pdfium, error) {
	ictx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	inst, err := e.pool.GetInstanceWithContext(ictx)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("%w: %v", ErrLibrary, err)
	}
	return inst, nil
}

// isPasswordError recognizes the worker errno text as well as the sentinel.
func isPasswordError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, pdfiumerrors.ErrPassword) {
		return true
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "invalid password") || strings.Contains(text, "4:")
}
