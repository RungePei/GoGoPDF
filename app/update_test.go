package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/egoist/mygo/ui"
)

// parseProxyURL accepts the proxy addresses Go's transport speaks and
// nothing else: a scheme of http, https or SOCKS5, a host, and no path,
// query or fragment beyond the slash a bare authority carries.
func TestParseProxyURL(t *testing.T) {
	valid := []string{
		"http://127.0.0.1:7890",
		"https://proxy.example.com:8443",
		"socks5://127.0.0.1:1080",
		"socks5h://127.0.0.1:1080",
		"HTTP://127.0.0.1:7890",
		"http://user:pass@proxy.example.com:3128",
		"http://proxy.example.com",
		"http://proxy.example.com/",
		"  http://127.0.0.1:7890  ",
	}
	for _, raw := range valid {
		if _, err := parseProxyURL(raw); err != nil {
			t.Errorf("parseProxyURL(%q) = %v, want a proxy address", raw, err)
		}
	}
	invalid := []string{
		"",
		"   ",
		"127.0.0.1:7890",
		"proxy.example.com:7890",
		"socks4://127.0.0.1:1080",
		"ftp://proxy.example.com:21",
		"http://",
		"http://host:7890/path",
		"http://host:7890?q=1",
		"http://host:7890#frag",
		"://",
		"http://[::1",
	}
	for _, raw := range invalid {
		if proxy, err := parseProxyURL(raw); err == nil {
			t.Errorf("parseProxyURL(%q) = %v, want an error", raw, proxy)
		}
	}
}

// updateProxyClient takes the system's proxy for the follow choice and for a
// manual choice with nothing typed yet, and the typed address alone for a
// manual one that parses.
func TestUpdateProxyClient(t *testing.T) {
	client, err := updateProxyClient(updateProxySystem, "")
	if err != nil || client == nil {
		t.Fatalf("updateProxyClient(system) = (%v, %v), want a client", client, err)
	}
	if client.Timeout != updateRequestTimeout {
		t.Errorf("system client timeout = %v, want %v", client.Timeout, updateRequestTimeout)
	}
	manual, err := updateProxyClient(updateProxyManual, "http://127.0.0.1:7890")
	if err != nil {
		t.Fatalf("updateProxyClient(manual) = %v", err)
	}
	transport, ok := manual.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("client transport = %T, want *http.Transport", manual.Transport)
	}
	if transport.ResponseHeaderTimeout != updateHeaderTimeout {
		t.Errorf("response header timeout = %v, want %v", transport.ResponseHeaderTimeout, updateHeaderTimeout)
	}
	got, err := transport.Proxy(&http.Request{URL: mustURL(t, "https://api.github.com/")})
	if err != nil || got == nil || got.Host != "127.0.0.1:7890" {
		t.Errorf("manual proxy = (%v, %v), want 127.0.0.1:7890", got, err)
	}
	if _, err := updateProxyClient(updateProxyManual, "not a proxy"); err == nil {
		t.Error("updateProxyClient took an address that does not parse")
	}
}

// clientWithTimeout derives a client with a different overall timeout while
// keeping the active client's transport, so checks and downloads use the same
// proxy settings with different stalls limits.
func TestClientWithTimeout(t *testing.T) {
	previous := updateClient.Load()
	defer updateClient.Store(previous)
	base, err := updateProxyClient(updateProxyManual, "http://127.0.0.1:7890")
	if err != nil {
		t.Fatal(err)
	}
	updateClient.Store(base)
	check := clientWithTimeout(updateRequestTimeout)
	download := clientWithTimeout(updateDownloadTimeout)
	if check.Transport != base.Transport || download.Transport != base.Transport {
		t.Error("derived clients did not keep the active transport")
	}
	if check.Timeout != updateRequestTimeout || download.Timeout != updateDownloadTimeout {
		t.Errorf("derived timeouts = (%v, %v), want (%v, %v)", check.Timeout, download.Timeout, updateRequestTimeout, updateDownloadTimeout)
	}
	base.Timeout = 0
	if clientWithTimeout(updateRequestTimeout).Timeout != updateRequestTimeout {
		t.Error("clientWithTimeout did not set the timeout on a client without one")
	}
}

// mustURL parses raw for a test.
func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// updateCheckWait is soon after the launch for the startup strategy, and
// for the scheduled one the day after the last check, or soon while that
// day is past or none was kept.
func TestUpdateCheckWait(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		strategy int
		last     time.Time
		want     time.Duration
	}{
		{"startup without a last check", updateCheckStartup, time.Time{}, updateFirstWait},
		{"startup with a last check", updateCheckStartup, now.Add(-time.Hour), updateFirstWait},
		{"daily without a last check", updateCheckDaily, time.Time{}, updateFirstWait},
		{"daily while the day is past", updateCheckDaily, now.Add(-updateDay), updateFirstWait},
		{"daily within the hour", updateCheckDaily, now.Add(-updateDay + time.Hour), time.Hour},
		{"daily just checked", updateCheckDaily, now, updateDay},
	}
	for _, c := range cases {
		if got := updateCheckWait(c.strategy, c.last, now); got != c.want {
			t.Errorf("%s: updateCheckWait() = %v, want %v", c.name, got, c.want)
		}
	}
}

// updateRecheckWait stops the schedule for the startup strategy, retries a
// failed scheduled check within the hour and otherwise waits for the
// scheduled day.
func TestUpdateRecheckWait(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		strategy int
		err      error
		last     time.Time
		wantWait time.Duration
		wantMore bool
	}{
		{"startup after a success", updateCheckStartup, nil, now, 0, false},
		{"startup after a failure", updateCheckStartup, errors.New("offline"), now, 0, false},
		{"daily after a success", updateCheckDaily, nil, now, updateDay, true},
		{"daily after a failure", updateCheckDaily, errors.New("offline"), now.Add(-time.Minute), updateRetryWait, true},
	}
	for _, c := range cases {
		wait, more := updateRecheckWait(c.strategy, c.err, c.last, now)
		if wait != c.wantWait || more != c.wantMore {
			t.Errorf("%s: updateRecheckWait() = (%v, %v), want (%v, %v)", c.name, wait, more, c.wantWait, c.wantMore)
		}
	}
}

// A stored setting whose name is not one of the choices reads as its
// default: the startup strategy and the system's proxy.
func TestUpdateStoredNamesFallBackToDefaults(t *testing.T) {
	if got := updateCheckIndex("daily"); got != updateCheckDaily {
		t.Errorf("updateCheckIndex(daily) = %d, want %d", got, updateCheckDaily)
	}
	if got := updateCheckIndex("nightly"); got != updateCheckStartup {
		t.Errorf("updateCheckIndex(nightly) = %d, want the startup default", got)
	}
	if got := updateProxyIndex("manual"); got != updateProxyManual {
		t.Errorf("updateProxyIndex(manual) = %d, want %d", got, updateProxyManual)
	}
	if got := updateProxyIndex("corporate"); got != updateProxySystem {
		t.Errorf("updateProxyIndex(corporate) = %d, want the system default", got)
	}
}

// decodeRelease reads the release the GitHub API answers with, taking the
// version out of the tag and the files out of the assets.
func TestDecodeRelease(t *testing.T) {
	rel, err := decodeRelease(strings.NewReader(`{
		"tag_name": "v0.2.0",
		"body": "- Fixes\n- Features",
		"html_url": "https://github.com/RungePei/GoGoPDF/releases/tag/v0.2.0",
		"assets": [
			{"name": "gogopdf-setup-0.2.0-amd64.exe", "browser_download_url": "https://example.com/setup.exe", "size": 100}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != "0.2.0" || rel.Notes != "- Fixes\n- Features" {
		t.Errorf("release = %+v, want 0.2.0 with its notes", rel)
	}
	if len(rel.Assets) != 1 || rel.Assets[0].Name != "gogopdf-setup-0.2.0-amd64.exe" || rel.Assets[0].Size != 100 {
		t.Errorf("release assets = %+v, want the install package", rel.Assets)
	}
	if _, err := decodeRelease(strings.NewReader(`{"body": "no tag"}`)); err == nil {
		t.Error("a release without a tag is no release")
	}
}

// installerAsset takes the install package of the platform, architecture
// and Linux package family a check runs for, and the zero asset where the
// release carries none of them.
func TestInstallerAsset(t *testing.T) {
	previous := installerTarget
	defer func() { installerTarget = previous }()
	rel := &releaseInfo{Version: "0.2.0", Assets: []releaseAsset{
		{Name: "gogopdf-setup-0.2.0-amd64.exe", URL: "win-amd64"},
		{Name: "gogopdf-setup-0.2.0-arm64.exe", URL: "win-arm64"},
		{Name: "gogopdf-0.2.0.dmg", URL: "mac-universal"},
		{Name: "gogopdf_0.2.0_amd64.deb", URL: "deb-amd64"},
		{Name: "gogopdf_0.2.0_arm64.deb", URL: "deb-arm64"},
		{Name: "gogopdf-0.2.0-1.x86_64.rpm", URL: "rpm-amd64"},
		{Name: "gogopdf-0.2.0-1.aarch64.rpm", URL: "rpm-arm64"},
		{Name: "gogopdf-0.2.0-linux-amd64.tar.gz", URL: "tar-amd64"},
		{Name: "gogopdf-0.2.0-linux-arm64.tar.gz", URL: "tar-arm64"},
		{Name: "PKGBUILD", URL: "pkgbuild"},
		{Name: "install.sh", URL: "script"},
		{Name: "SHA256SUMS", URL: "sums"},
	}}
	for _, tc := range []struct {
		name, goos, goarch, family, want string
	}{
		{"Windows amd64", "windows", "amd64", "", "gogopdf-setup-0.2.0-amd64.exe"},
		{"Windows arm64", "windows", "arm64", "", "gogopdf-setup-0.2.0-arm64.exe"},
		{"macOS universal", "darwin", "arm64", "", "gogopdf-0.2.0.dmg"},
		{"macOS Intel", "darwin", "amd64", "", "gogopdf-0.2.0.dmg"},
		{"Debian amd64", "linux", "amd64", "deb", "gogopdf_0.2.0_amd64.deb"},
		{"Ubuntu arm64", "linux", "arm64", "deb", "gogopdf_0.2.0_arm64.deb"},
		{"Fedora amd64", "linux", "amd64", "rpm", "gogopdf-0.2.0-1.x86_64.rpm"},
		{"Fedora arm64", "linux", "arm64", "rpm", "gogopdf-0.2.0-1.aarch64.rpm"},
		{"Arch amd64", "linux", "amd64", "", "gogopdf-0.2.0-linux-amd64.tar.gz"},
		{"Arch arm64", "linux", "arm64", "", "gogopdf-0.2.0-linux-arm64.tar.gz"},
	} {
		installerTarget = func() (string, string, string) { return tc.goos, tc.goarch, tc.family }
		if got := installerAsset(rel).Name; got != tc.want {
			t.Errorf("%s: installerAsset() = %q, want %q", tc.name, got, tc.want)
		}
	}

	// A package of another architecture never stands in for this one, even
	// when it is the only one the release carries.
	installerTarget = func() (string, string, string) { return "darwin", "amd64", "" }
	armOnly := &releaseInfo{Assets: []releaseAsset{{Name: "gogopdf-0.2.0-arm64.dmg", URL: "mac-arm"}}}
	if got := installerAsset(armOnly).Name; got != "" {
		t.Errorf("installerAsset() with only an arm64 dmg = %q, want none on amd64", got)
	}
	perArch := &releaseInfo{Assets: []releaseAsset{
		{Name: "gogopdf-0.2.0-arm64.dmg", URL: "mac-arm"},
		{Name: "gogopdf-0.2.0-amd64.dmg", URL: "mac-intel"},
	}}
	if got := installerAsset(perArch).Name; got != "gogopdf-0.2.0-amd64.dmg" {
		t.Errorf("installerAsset() with per-architecture dmgs = %q, want the amd64 one", got)
	}

	// A distribution family takes its own package first and falls back to the
	// archive that install.sh installs, never to another family's package.
	archiveOnly := &releaseInfo{Assets: []releaseAsset{{Name: "gogopdf-0.2.0-linux-amd64.tar.gz", URL: "tar"}}}
	for _, family := range []string{"deb", "rpm", ""} {
		installerTarget = func() (string, string, string) { return "linux", "amd64", family }
		if got := installerAsset(archiveOnly).Name; got != "gogopdf-0.2.0-linux-amd64.tar.gz" {
			t.Errorf("%s family: installerAsset() = %q, want the archive", family, got)
		}
	}
	rpmOnly := &releaseInfo{Assets: []releaseAsset{
		{Name: "gogopdf-0.2.0-1.x86_64.rpm", URL: "rpm"},
		{Name: "gogopdf-0.2.0-linux-amd64.tar.gz", URL: "tar"},
	}}
	installerTarget = func() (string, string, string) { return "linux", "amd64", "deb" }
	if got := installerAsset(rpmOnly).Name; got != "gogopdf-0.2.0-linux-amd64.tar.gz" {
		t.Errorf("Debian family: installerAsset() = %q, want the archive before the RPM package", got)
	}
	if got := installerAsset(&releaseInfo{Assets: []releaseAsset{{Name: "SHA256SUMS"}}}); got.Name != "" {
		t.Errorf("installerAsset() with no package = %q, want none", got.Name)
	}
	if got := installerAsset(nil); got.Name != "" {
		t.Errorf("installerAsset(nil) = %q, want none", got.Name)
	}
}

// linuxPackageFamily maps the ID and ID_LIKE of /etc/os-release to the
// package family the distribution installs.
func TestLinuxPackageFamily(t *testing.T) {
	for _, tc := range []struct{ name, osRelease, want string }{
		{"Debian", "ID=debian\n", "deb"},
		{"Ubuntu", "NAME=\"Ubuntu\"\nID=ubuntu\nID_LIKE=debian\n", "deb"},
		{"Linux Mint", "ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n", "deb"},
		{"Pop!_OS", "ID=\"pop\"\nID_LIKE=\"ubuntu debian\"\n", "deb"},
		{"Fedora", "ID=fedora\n", "rpm"},
		{"Rocky Linux", "ID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\n", "rpm"},
		{"openSUSE", "ID=\"opensuse-tumbleweed\"\nID_LIKE=\"opensuse suse\"\n", "rpm"},
		{"Arch", "ID=arch\nID_LIKE=arch\n", ""},
		{"comments and blanks", "# ID=debian\n\nID=alpine\n", ""},
		{"empty", "", ""},
	} {
		if got := linuxPackageFamily(tc.osRelease); got != tc.want {
			t.Errorf("%s: linuxPackageFamily() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The release's install.sh is what installs its Linux archive, and the
// downloaded copy next to the archive is ready only when it is complete.
func TestUpdateInstallScript(t *testing.T) {
	rel := &releaseInfo{Assets: []releaseAsset{
		{Name: "gogopdf-0.2.0-linux-amd64.tar.gz", URL: "tar", Size: 5},
		{Name: "install.sh", URL: "script", Size: 12},
	}}
	script := installScriptAsset(rel)
	if script.URL != "script" || script.Size != 12 {
		t.Fatalf("installScriptAsset() = %+v, want the install.sh asset", script)
	}
	if got := installScriptAsset(&releaseInfo{Assets: []releaseAsset{rel.Assets[0]}}); got.Name != "" {
		t.Errorf("installScriptAsset() without install.sh = %q, want none", got.Name)
	}
	if got := installScriptAsset(nil); got.Name != "" {
		t.Errorf("installScriptAsset(nil) = %q, want none", got.Name)
	}

	dir := t.TempDir()
	archive := filepath.Join(dir, "gogopdf-0.2.0-linux-amd64.tar.gz")
	if err := os.WriteFile(archive, []byte("tar!!"), 0o644); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(dir, "install.sh")
	if _, ok := archiveScriptPath(archive, script); ok {
		t.Error("archiveScriptPath() found install.sh before it was downloaded")
	}
	if err := os.WriteFile(scriptPath, []byte("short"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := archiveScriptPath(archive, script); ok {
		t.Error("archiveScriptPath() accepted an install.sh of another size")
	}
	if err := os.WriteFile(scriptPath, []byte("0123456789ab"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := archiveScriptPath(archive, script); !ok || got != scriptPath {
		t.Errorf("archiveScriptPath() = (%q, %v), want (%q, true)", got, ok, scriptPath)
	}
	unverified := script
	unverified.Size = 0
	if got, ok := archiveScriptPath(archive, unverified); !ok || got != scriptPath {
		t.Errorf("archiveScriptPath() without a size = (%q, %v), want the downloaded script", got, ok)
	}
	if _, ok := archiveScriptPath(archive, releaseAsset{}); ok {
		t.Error("archiveScriptPath() without a script asset is never ready")
	}
}

// installerLaunch chooses how each platform starts the downloaded package:
// Windows and a Linux archive quit the app for the installer, a Linux
// package opens in the system's installer and a disk image opens as a file.
func TestInstallerLaunch(t *testing.T) {
	tar := filepath.Join(t.TempDir(), "gogopdf-0.2.0-linux-amd64.tar.gz")
	script := filepath.Join(t.TempDir(), "install.sh")
	deb := filepath.Join(t.TempDir(), "gogopdf_0.2.0_amd64.deb")
	rpm := filepath.Join(t.TempDir(), "gogopdf-0.2.0-1.x86_64.rpm")
	dmg := filepath.Join(t.TempDir(), "gogopdf-0.2.0.dmg")
	for _, tc := range []struct {
		name, goos, path, script, wantName string
		wantArgs                           []string
		wantQuit                           bool
	}{
		{"Windows setup", "windows", "C:\\Users\\me\\setup.exe", "", "C:\\Users\\me\\setup.exe", nil, true},
		{"Debian package", "linux", deb, "", "xdg-open", []string{deb}, false},
		{"RPM package", "linux", rpm, "", "xdg-open", []string{rpm}, false},
		{"Linux archive", "linux", tar, script, "sh", []string{script, tar}, true},
		{"macOS disk image", "darwin", dmg, "", "open", []string{dmg}, false},
	} {
		name, args, quit, err := installerLaunch(tc.goos, tc.path, tc.script)
		if err != nil {
			t.Errorf("%s: installerLaunch() error = %v", tc.name, err)
			continue
		}
		if name != tc.wantName || strings.Join(args, "\x00") != strings.Join(tc.wantArgs, "\x00") || quit != tc.wantQuit {
			t.Errorf("%s: installerLaunch() = (%q, %q, %v), want (%q, %q, %v)",
				tc.name, name, args, quit, tc.wantName, tc.wantArgs, tc.wantQuit)
		}
	}
	if _, _, quit, err := installerLaunch("linux", tar, ""); err == nil || quit {
		t.Errorf("installerLaunch() for an archive without install.sh = (quit %v, err %v), want a failure that keeps the app", quit, err)
	}
	if _, _, _, err := installerLaunch("plan9", "package", ""); err == nil {
		t.Error("installerLaunch() on an unsupported system = nil error, want a failure")
	}
}

// testDigest returns the hex SHA-256 digest of content for test assets.
func testDigest(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// testKeyPair makes an Ed25519 key pair for signed update fixtures.
func testKeyPair(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

// testChecksumsSignature signs a checksums file for a test release.
func testChecksumsSignature(key ed25519.PrivateKey, version string, sums []byte) string {
	digest := sha256.Sum256(sums)
	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, checksumsStatement(version, digest[:])))
}

// withPlainUpdateClient isolates test HTTP requests from the system proxy.
func withPlainUpdateClient(t *testing.T) {
	t.Helper()
	previous := updateClient.Load()
	updateClient.Store(&http.Client{})
	t.Cleanup(func() { updateClient.Store(previous) })
}

// fetchInstaller downloads the package to the updates folder, reports its
// progress, verifies its signed checksum and returns the file it wrote.
func TestFetchInstaller(t *testing.T) {
	withPlainUpdateClient(t)
	content := strings.Repeat("installer", 1000)
	asset := releaseAsset{
		Name: "gogopdf-setup-test.exe", URL: "", Size: int64(len(content)), SHA256: testDigest(content),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(content))
	}))
	defer server.Close()
	asset.URL = server.URL

	var lastDone, lastTotal int64
	path, err := fetchInstaller(context.Background(), asset,
		func(done, total int64) { lastDone, lastTotal = done, total })
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	if filepath.Base(path) != asset.Name {
		t.Errorf("downloaded file = %q, want the asset's name", filepath.Base(path))
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != content {
		t.Errorf("downloaded %d bytes, want the package's own", len(written))
	}
	if lastDone != int64(len(content)) || lastTotal != int64(len(content)) {
		t.Errorf("progress = %d of %d, want the whole package", lastDone, lastTotal)
	}
	// A second download takes the file that is already there.
	if again, err := fetchInstaller(context.Background(), asset, nil); err != nil || again != path {
		t.Errorf("second fetch = (%q, %v), want the file already there", again, err)
	}
	// A corrupted cached file of the right size is replaced, not reused.
	if err := os.WriteFile(path, []byte(strings.Repeat("corrupted", 1000)), 0o644); err != nil {
		t.Fatal(err)
	}
	if again, err := fetchInstaller(context.Background(), asset, nil); err != nil || again != path {
		t.Errorf("fetch after a corrupted cache = (%q, %v), want a fresh download", again, err)
	}
	// A download whose bytes do not match the signed digest is refused and
	// the partial file is removed.
	bad := asset
	bad.SHA256 = testDigest("something else")
	if _, err := fetchInstaller(context.Background(), bad, nil); err == nil {
		t.Error("fetchInstaller accepted a package that does not match its signed checksum")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a rejected download left %q behind", path)
	}
	// An asset without a signed checksum is never accepted.
	unsigned := asset
	unsigned.SHA256 = ""
	if _, err := fetchInstaller(context.Background(), unsigned, nil); err == nil {
		t.Error("fetchInstaller accepted a package without a signed checksum")
	}
}

// verifySignedChecksums accepts only the checksums file signed for the exact
// release version with the app's key.
func TestVerifySignedChecksums(t *testing.T) {
	key, priv := testKeyPair(t)
	other, _ := testKeyPair(t)
	sums := []byte(strings.Repeat("a", 64) + "  gogopdf-setup-0.2.0-amd64.exe\n")
	sig := testChecksumsSignature(priv, "0.2.0", sums)
	got, err := verifySignedChecksums("0.2.0", sums, []byte(sig), key)
	if err != nil {
		t.Fatal(err)
	}
	if got["gogopdf-setup-0.2.0-amd64.exe"] != strings.Repeat("a", 64) {
		t.Errorf("parsed checksums = %v, want the installer's digest", got)
	}
	if _, err := verifySignedChecksums("0.3.0", sums, []byte(sig), key); err == nil {
		t.Error("verifySignedChecksums accepted a signature from another version")
	}
	if _, err := verifySignedChecksums("0.2.0", append(sums, ' '), []byte(sig), key); err == nil {
		t.Error("verifySignedChecksums accepted modified checksums")
	}
	if _, err := verifySignedChecksums("0.2.0", sums, []byte(sig), other); err == nil {
		t.Error("verifySignedChecksums accepted another key's signature")
	}
	if _, err := verifySignedChecksums("0.2.0", sums, []byte("not base64!"), key); err == nil {
		t.Error("verifySignedChecksums accepted a malformed signature")
	}
	for _, bad := range []string{
		"no digest here\n",
		"short  file.exe\n",
		strings.Repeat("z", 64) + "  file.exe\n",
	} {
		badSig := testChecksumsSignature(priv, "0.2.0", []byte(bad))
		if _, err := verifySignedChecksums("0.2.0", []byte(bad), []byte(badSig), key); err == nil {
			t.Errorf("verifySignedChecksums accepted malformed checksums %q", bad)
		}
	}
}

// The CI signing helper must produce a signature that the app accepts, so
// the statement format of the two cannot drift apart.
func TestSignChecksumsScript(t *testing.T) {
	pub, priv := testKeyPair(t)
	dir := t.TempDir()
	sumsPath := filepath.Join(dir, "SHA256SUMS")
	sigPath := filepath.Join(dir, "SHA256SUMS.sig")
	sums := []byte(strings.Repeat("a", 64) + "  gogopdf-setup-0.2.0-amd64.exe\n")
	if err := os.WriteFile(sumsPath, sums, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "run", filepath.Join("..", "scripts", "sign-checksums.go"), "v0.2.0", sumsPath, sigPath)
	cmd.Env = append(os.Environ(), "MYGO_UPDATER_PRIVATE_KEY="+base64.StdEncoding.EncodeToString(priv))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sign-checksums.go: %v: %s", err, out)
	}
	sig, err := os.ReadFile(sigPath)
	if err != nil {
		t.Fatal(err)
	}
	got, err := verifySignedChecksums("0.2.0", sums, sig, pub)
	if err != nil {
		t.Fatalf("verifySignedChecksums(script output) = %v", err)
	}
	if got["gogopdf-setup-0.2.0-amd64.exe"] != strings.Repeat("a", 64) {
		t.Errorf("parsed checksums = %v, want the installer's digest", got)
	}
}

// updatePublicKey and the source repository must match mygo.json, so the key
// compiled into the app signs the same releases CI publishes.
func TestUpdatePublicKeyMatchesConfig(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Identifier string `json:"identifier"`
		Updates    struct {
			PublicKey string `json:"publicKey"`
			Github    string `json:"github"`
		} `json:"updates"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(config.Updates.PublicKey) != updatePublicKey {
		t.Error("updatePublicKey does not match updates.publicKey in mygo.json")
	}
	if config.Identifier != updateManifestApp {
		t.Errorf("updateManifestApp = %q, want %q from mygo.json", updateManifestApp, config.Identifier)
	}
	if config.Updates.Github != updateSourceRepo {
		t.Errorf("updateSourceRepo = %q, want %q", updateSourceRepo, config.Updates.Github)
	}
	if _, err := updatePublicKeyBytes(); err != nil {
		t.Errorf("updatePublicKeyBytes() = %v", err)
	}
}

// verifyReleaseAssets authenticates the checksums and prefers the signed
// platform manifest's notes over GitHub's generated release body.
func TestVerifyReleaseAssets(t *testing.T) {
	withPlainUpdateClient(t)
	previousTarget := installerTarget
	installerTarget = func() (string, string, string) { return "windows", "amd64", "" }
	defer func() { installerTarget = previousTarget }()

	_, priv := testKeyPair(t)
	content := "installer-payload"
	archive := "gogopdf-0.2.0-windows-amd64.tar.gz"
	setup := "gogopdf-setup-0.2.0-amd64.exe"
	sums := fmt.Sprintf("%s  %s\n%s  %s\n", testDigest(content), archive, testDigest(content), setup)
	signature := testChecksumsSignature(priv, "0.2.0", []byte(sums))
	manifest := struct {
		Version    string `json:"version"`
		Notes      string `json:"notes"`
		URL        string `json:"url"`
		Signature2 string `json:"signature2"`
	}{
		Version: "0.2.0",
		Notes:   "### Added\n\n- Signed updates",
		URL:     "https://example.com/" + archive,
	}
	archiveDigest, _ := hex.DecodeString(testDigest(content))
	statement := fileStatement(updateManifestApp, "archive", "windows-amd64", "0.2.0", "", archiveDigest)
	manifest.Signature2 = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, statement))
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	responses := map[string]string{
		"/" + updateChecksumsAsset:   sums,
		"/" + updateSignatureAsset:   signature,
		"/update-windows-amd64.json": string(manifestJSON),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := responses[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	rel := &releaseInfo{
		Version: "0.2.0",
		Notes:   "**Full Changelog**: generated by GitHub",
		Assets: []releaseAsset{
			{Name: setup, URL: server.URL + "/setup.exe"},
			{Name: updateChecksumsAsset, URL: server.URL + "/" + updateChecksumsAsset},
			{Name: updateSignatureAsset, URL: server.URL + "/" + updateSignatureAsset},
			{Name: "update-windows-amd64.json", URL: server.URL + "/update-windows-amd64.json"},
		},
	}
	// The app's public key is fixed; use a test server signature made with
	// the matching private key by replacing the verification key hook.
	previousKey := updatePublicKey
	updatePublicKey = base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))
	defer func() { updatePublicKey = previousKey }()

	if err := verifyReleaseAssets(context.Background(), rel); err != nil {
		t.Fatal(err)
	}
	if rel.Assets[0].SHA256 != testDigest(content) {
		t.Errorf("installer digest = %q, want %q", rel.Assets[0].SHA256, testDigest(content))
	}
	if rel.Notes != manifest.Notes {
		t.Errorf("notes = %q, want the signed manifest's notes", rel.Notes)
	}

	// A manifest with a bad signature falls back to the release body without
	// invalidating the signed checksums.
	responses["/update-windows-amd64.json"] = strings.Replace(string(manifestJSON), manifest.Signature2, base64.StdEncoding.EncodeToString(make([]byte, 64)), 1)
	rel.Notes = "**Full Changelog**: generated by GitHub"
	if err := verifyReleaseAssets(context.Background(), rel); err != nil {
		t.Fatal(err)
	}
	if rel.Notes != "**Full Changelog**: generated by GitHub" {
		t.Errorf("notes = %q, want the release body after an unsigned manifest", rel.Notes)
	}

	// Without a valid signature over SHA256SUMS, the release is refused.
	responses["/"+updateSignatureAsset] = base64.StdEncoding.EncodeToString(make([]byte, 64))
	if err := verifyReleaseAssets(context.Background(), rel); err == nil {
		t.Error("verifyReleaseAssets accepted an unsigned checksums file")
	}
	delete(responses, "/"+updateSignatureAsset)
	if err := verifyReleaseAssets(context.Background(), rel); err == nil {
		t.Error("verifyReleaseAssets accepted a release without SHA256SUMS.sig")
	}
}

// applyCheck shows what a check found: the newer version with its notes and
// its install package, the up-to-date line where there is none, and the note
// of a check that failed.
func TestApplyCheck(t *testing.T) {
	d := newDemo()
	previousVersion, previousRemember := currentVersion, rememberUpdateLastCheck
	currentVersion = func() string { return "0.1.0" }
	rememberUpdateLastCheck = func(time.Time) {}
	defer func() {
		currentVersion, rememberUpdateLastCheck = previousVersion, previousRemember
	}()

	d.applyCheck(&releaseInfo{
		Version: "0.2.0",
		Notes:   "- Fixes",
		URL:     "https://github.com/RungePei/GoGoPDF/releases/tag/v0.2.0",
		Assets: []releaseAsset{
			{Name: "gogopdf-setup-0.2.0-amd64.exe", URL: "https://example.com/setup.exe"},
			{Name: "gogopdf-0.2.0.dmg", URL: "https://example.com/gogopdf.dmg"},
			{Name: "gogopdf_0.2.0_amd64.deb", URL: "https://example.com/gogopdf.deb"},
			{Name: "gogopdf-0.2.0-1.x86_64.rpm", URL: "https://example.com/gogopdf.rpm"},
			{Name: "gogopdf-0.2.0-linux-amd64.tar.gz", URL: "https://example.com/gogopdf.tar.gz"},
		},
	}, nil)
	if got := d.updateLatest.Peek(); got != "0.2.0" {
		t.Errorf("updateLatest = %q, want 0.2.0", got)
	}
	if got := d.updateNotes.Peek(); got != "- Fixes" {
		t.Errorf("updateNotes = %q, want the release's notes", got)
	}
	if got := d.updateAsset.Peek().Name; got == "" {
		t.Error("updateAsset is empty, want the install package of this system")
	}
	if got := d.updatePhase.Peek(); got != updatePhaseIdle {
		t.Errorf("updatePhase = %d, want the idle one", got)
	}

	// A version that is no newer is no update.
	d.applyCheck(&releaseInfo{Version: "0.1.0"}, nil)
	if got := d.updateLatest.Peek(); got != "" {
		t.Errorf("updateLatest = %q after a check that found no newer version", got)
	}
	if got := d.updateNote.Peek(); got != locales.UpdateUpToDate() {
		t.Errorf("updateNote = %q, want the up-to-date line", got)
	}

	// A failed check says so and keeps what an earlier one found.
	d.updateLatest.Set("0.2.0")
	d.applyCheck(nil, errors.New("offline"))
	if got := d.updateNote.Peek(); got != locales.UpdateCheckFailed() {
		t.Errorf("updateNote = %q, want the failure note", got)
	}
	if got := d.updateLatest.Peek(); got != "0.2.0" {
		t.Errorf("updateLatest = %q after a failed check, want the version kept", got)
	}
}

// finishUpdateDownload records the downloaded package or the failure of the
// download.
func TestFinishUpdateDownload(t *testing.T) {
	d := newDemo()
	var remembered [2]string
	previous := rememberUpdateDownload
	rememberUpdateDownload = func(version, path string) { remembered = [2]string{version, path} }
	defer func() { rememberUpdateDownload = previous }()
	d.updateLatest.Set("0.2.0")

	d.finishUpdateDownload(filepath.Join(t.TempDir(), "setup.exe"), nil)
	if got := d.updatePhase.Peek(); got != updatePhaseDownloaded {
		t.Errorf("updatePhase = %d after a download, want the downloaded one", got)
	}
	if remembered != [2]string{"0.2.0", d.updateFile} {
		t.Errorf("remembered download = %v, want %q of 0.2.0", remembered, d.updateFile)
	}

	d.finishUpdateDownload("", errors.New("offline"))
	if got := d.updatePhase.Peek(); got != updatePhaseFailed {
		t.Errorf("updatePhase = %d after a failure, want the failed one", got)
	}
	if got := d.updateNote.Peek(); got != locales.UpdateDownloadFailed() {
		t.Errorf("updateNote = %q, want the download failure note", got)
	}
}

// The settings dialog offers the update rows: the check strategy, the proxy
// choice, and the button that checks for a newer version now.
func TestSettingsDialogShowsUpdateRows(t *testing.T) {
	d := newDemo()
	tt := settingsTester(d)
	defer tt.Close()
	openSettingsSection(t, tt, locales.SettingsUpdates())
	for _, text := range []string{
		locales.UpdateCheck(),
		locales.UpdateCheckStartup(),
		locales.UpdateCheckDaily(),
		locales.CheckForUpdates(),
		locales.UpdateCheckNow(),
	} {
		if !tt.HasExactText(text) {
			t.Errorf("settings dialog texts %q, want %q", tt.Texts(), text)
		}
	}
	openSettingsSection(t, tt, locales.SettingsNetwork())
	for _, text := range []string{
		locales.UpdateProxy(),
		locales.UpdateProxySystem(),
		locales.UpdateProxyManual(),
	} {
		if !tt.HasExactText(text) {
			t.Errorf("settings dialog texts %q, want %q", tt.Texts(), text)
		}
	}
	if tt.HasText(locales.UpdateProxyAddress()) {
		t.Error("the proxy address field shows while the proxy choice follows the system")
	}
}

// Choosing a check strategy keeps it and re-arms the schedule. The window
// the dialog is open in is a tester's, so no check is armed from it.
func TestSettingsCheckStrategyChoosesOne(t *testing.T) {
	d := newDemo()
	var remembered []int
	previous := rememberUpdateCheck
	rememberUpdateCheck = func(choice int) { remembered = append(remembered, choice) }
	defer func() { rememberUpdateCheck = previous }()

	tt := settingsTester(d)
	defer tt.Close()
	openSettingsSection(t, tt, locales.SettingsUpdates())
	if err := tt.Click(locales.UpdateCheckDaily()); err != nil {
		t.Fatal(err)
	}
	if got := d.updateCheck.Peek(); got != updateCheckDaily {
		t.Errorf("updateCheck = %d after choosing daily, want %d", got, updateCheckDaily)
	}
	if len(remembered) != 1 || remembered[0] != updateCheckDaily {
		t.Errorf("remembered check strategies = %v, want [%d]", remembered, updateCheckDaily)
	}
	if err := tt.Click(locales.UpdateCheckStartup()); err != nil {
		t.Fatal(err)
	}
	if got := d.updateCheck.Peek(); got != updateCheckStartup {
		t.Errorf("updateCheck = %d after choosing startup, want %d", got, updateCheckStartup)
	}
}

// The manual proxy choice shows the address field. The typed address is
// applied while it parses and leaves the note under the field while it does
// not.
func TestSettingsProxyAddressValidates(t *testing.T) {
	d := newDemo()
	var applied int
	previousRemember, previousApply := rememberUpdateProxy, applyUpdateClient
	rememberUpdateProxy = func(mode int, raw string) {}
	applyUpdateClient = func(client *http.Client) { applied++ }
	defer func() {
		rememberUpdateProxy, applyUpdateClient = previousRemember, previousApply
	}()

	tt := settingsTester(d)
	defer tt.Close()
	openSettingsSection(t, tt, locales.SettingsNetwork())
	if err := tt.Click(locales.UpdateProxyManual()); err != nil {
		t.Fatal(err)
	}
	if got := d.updateProxy.Peek(); got != updateProxyManual {
		t.Fatalf("updateProxy = %d after choosing manual, want %d", got, updateProxyManual)
	}
	if !tt.HasExactText(locales.UpdateProxyAddress()) {
		t.Fatalf("no proxy address field in %q", tt.Texts())
	}
	if !tt.HasExactText(locales.UpdateProxyHint()) {
		t.Fatalf("no proxy address hint in %q", tt.Texts())
	}
	// The manual choice with nothing typed falls back to the system's proxy.
	if applied != 1 {
		t.Fatalf("applied clients = %d, want the fallback applied once", applied)
	}

	// The address field is labeled with its row's title. Clicking the name
	// reaches the field itself, which takes the press and the focus, so the
	// typing lands in it.
	if err := tt.Click(locales.UpdateProxyAddress()); err != nil {
		t.Fatal(err)
	}
	tt.Type("proxy.example.com:7890")
	tt.Frame()
	if !tt.HasExactText(locales.UpdateProxyInvalid()) {
		t.Errorf("no note under a typed address without a scheme: %q", tt.Texts())
	}
	if tt.HasExactText(locales.UpdateProxyHint()) {
		t.Errorf("the accepted formats hint stays while the address is invalid: %q", tt.Texts())
	}
	if applied != 1 {
		t.Errorf("applied clients = %d, want the last one kept while the address does not parse", applied)
	}

	// A typed address that parses clears the note and reaches the checks at
	// once, the way the field's change handler applies it.
	d.updateProxyURL.Set("socks5://127.0.0.1:1080")
	d.setUpdateProxyURL()
	tt.Frame()
	if tt.HasExactText(locales.UpdateProxyInvalid()) {
		t.Errorf("the note stays under a valid address: %q", tt.Texts())
	}
	if !tt.HasExactText(locales.UpdateProxyHint()) {
		t.Errorf("the accepted formats hint does not return under a valid address: %q", tt.Texts())
	}
	if applied != 2 {
		t.Errorf("applied clients = %d, want the address applied", applied)
	}

	// The proxy row's "Follow system" segment shares its name with the
	// appearance row's, so it is the last radio of that name in the dialog.
	var systemSegment ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleRadio && a.Name == locales.UpdateProxySystem() {
			systemSegment = a.Bounds
		}
	}
	if systemSegment.W == 0 {
		t.Fatalf("no %q segment in %q", locales.UpdateProxySystem(), tt.Texts())
	}
	tt.ClickAt(systemSegment.Center())
	tt.Frame()
	if got := d.updateProxy.Peek(); got != updateProxySystem {
		t.Fatalf("updateProxy = %d after choosing the system's proxy, want %d", got, updateProxySystem)
	}
	if applied != 3 {
		t.Errorf("applied clients = %d, want the system's proxy back", applied)
	}
	if tt.HasText(locales.UpdateProxyAddress()) {
		t.Error("the proxy address field stays after the choice returns to the system")
	}
}

// applyCheck restores a previously downloaded install package only while
// its signed checksum still matches; a tampered file is removed and the
// install button is not shown.
func TestApplyCheckRestoresVerifiedDownload(t *testing.T) {
	d := newDemo()
	// The cached package is a Windows setup; pin the target so the test also
	// exercises the restore on non-Windows hosts.
	previousVersion, previousLast, previousDownload, previousTarget := currentVersion, rememberUpdateLastCheck, savedUpdateDownload, installerTarget
	currentVersion = func() string { return "0.1.0" }
	rememberUpdateLastCheck = func(time.Time) {}
	installerTarget = func() (string, string, string) { return "windows", "amd64", "" }
	defer func() {
		currentVersion, rememberUpdateLastCheck, savedUpdateDownload, installerTarget = previousVersion, previousLast, previousDownload, previousTarget
	}()

	content := "signed-installer"
	path := filepath.Join(t.TempDir(), "gogopdf-setup-0.2.0-amd64.exe")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	savedUpdateDownload = func() (string, string) { return "0.2.0", path }
	rel := &releaseInfo{
		Version: "0.2.0",
		Assets: []releaseAsset{{
			Name:   "gogopdf-setup-0.2.0-amd64.exe",
			URL:    "https://example.com/setup.exe",
			Size:   int64(len(content)),
			SHA256: testDigest(content),
		}},
	}
	d.applyCheck(rel, nil)
	if got := d.updatePhase.Peek(); got != updatePhaseDownloaded || d.updateFile != path {
		t.Fatalf("verified download = (phase %d, %q), want downloaded %q", got, d.updateFile, path)
	}

	d.updatePhase.Set(updatePhaseIdle)
	d.updateFile = ""
	if err := os.WriteFile(path, []byte("tampered-installer"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.applyCheck(rel, nil)
	if got := d.updatePhase.Peek(); got != updatePhaseIdle || d.updateFile != "" {
		t.Errorf("tampered download = (phase %d, %q), want idle with no file", got, d.updateFile)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a tampered cached download was left at %q", path)
	}
}

// checkLatestRelease verifies signed checksums only when the release can be
// offered as an update, so the same version on an unsigned older release
// still reads as up to date.
func TestCheckLatestReleaseVerifiesOnlyNewer(t *testing.T) {
	withPlainUpdateClient(t)
	previousFind, previousVersion := findLatestRelease, currentVersion
	previousTarget, previousKey := installerTarget, updatePublicKey
	_, priv := testKeyPair(t)
	updatePublicKey = base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))
	installerTarget = func() (string, string, string) { return "windows", "amd64", "" }
	currentVersion = func() string { return "0.1.0" }
	defer func() {
		findLatestRelease, currentVersion, installerTarget, updatePublicKey = previousFind, previousVersion, previousTarget, previousKey
	}()

	sums := []byte(strings.Repeat("a", 64) + "  gogopdf-setup-0.2.0-amd64.exe\n")
	signature := testChecksumsSignature(priv, "0.2.0", sums)
	responses := map[string]string{
		"/" + updateChecksumsAsset: string(sums),
		"/" + updateSignatureAsset: signature,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := responses[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	findLatestRelease = func(context.Context) (*releaseInfo, error) {
		return &releaseInfo{
			Version: "0.1.0",
			Assets: []releaseAsset{
				{Name: updateChecksumsAsset, URL: server.URL + "/" + updateChecksumsAsset},
				{Name: updateSignatureAsset, URL: server.URL + "/" + updateSignatureAsset},
			},
		}, nil
	}
	delete(responses, "/"+updateSignatureAsset)
	if rel, err := checkLatestRelease(context.Background()); err != nil || rel.Version != "0.1.0" {
		t.Errorf("same-version check = (%+v, %v), want up to date without verification", rel, err)
	}

	findLatestRelease = func(context.Context) (*releaseInfo, error) {
		return &releaseInfo{
			Version: "0.2.0",
			Assets: []releaseAsset{
				{Name: "gogopdf-setup-0.2.0-amd64.exe", URL: server.URL + "/setup.exe"},
				{Name: updateChecksumsAsset, URL: server.URL + "/" + updateChecksumsAsset},
				{Name: updateSignatureAsset, URL: server.URL + "/" + updateSignatureAsset},
			},
		}, nil
	}
	if _, err := checkLatestRelease(context.Background()); err == nil {
		t.Error("checkLatestRelease offered a newer release without SHA256SUMS.sig")
	}
	responses["/"+updateSignatureAsset] = signature
	rel, err := checkLatestRelease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rel.Assets[0].SHA256 != strings.Repeat("a", 64) {
		t.Errorf("installer digest = %q, want the signed checksum", rel.Assets[0].SHA256)
	}
}
