package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
	"github.com/egoist/mygo/plugins/preferences"
)

// The update check strategies the settings dialog offers. One is chosen at a
// time: the startup strategy checks once per launch, and the scheduled one
// checks a day after the last check while the app runs.
const (
	updateCheckStartup = iota
	updateCheckDaily
)

// The proxy choices the settings dialog offers: the proxy of the system's
// settings, or one the user types in.
const (
	updateProxySystem = iota
	updateProxyManual
)

// The phases of the update's download: nothing yet, downloading the install
// package, the package on disk ready to install, and a download that failed.
const (
	updatePhaseIdle = iota
	updatePhaseDownloading
	updatePhaseDownloaded
	updatePhaseFailed
)

// updateSourceRepo is the GitHub repository whose releases carry the newer
// versions. It is the repository the `updates.github` field of mygo.json
// names; `mygo build -upload` publishes the install packages there.
const updateSourceRepo = "RungePei/GoGoPDF"

// updateSourceURL is where the check reads the newest release from, and
// updateSourcePage the release it opens where no package fits the platform.
const (
	updateSourceURL  = "https://api.github.com/repos/" + updateSourceRepo + "/releases/latest"
	updateSourcePage = "https://github.com/" + updateSourceRepo + "/releases/latest"
)

// The stored names of the check strategies and proxy choices. The names, not
// the indexes, are what the preferences keep, so a later reorder of the
// choices reads the stored ones right.
var (
	updateCheckNames = [...]string{"startup", "daily"}
	updateProxyNames = [...]string{"system", "manual"}
)

// The preferences keys the update settings and the check schedule are kept
// under.
const (
	updateCheckPreference     = "updateCheck"
	updateProxyPreference     = "updateProxy"
	updateProxyURLPreference  = "updateProxyURL"
	updateLastCheckPreference = "updateLastCheck"
	updateDownloadPreference  = "updateDownload"
)

// The waits of the automatic check: soon after the window opens, the day
// between scheduled checks, and the hour before a failed one tries again.
const (
	updateFirstWait = 10 * time.Second
	updateDay       = 24 * time.Hour
	updateRetryWait = time.Hour
)

// currentVersion is the version the checks compare against, the app's own.
// Tests replace it to check without the application's metadata.
var currentVersion = mygo.App.Version

// releaseAsset is one file a release carries: the install package the
// download takes.
type releaseAsset struct {
	Name string
	URL  string
	Size int64
}

// releaseInfo is what a check reads from the update source: the newest
// release's version, its release notes and the files it carries.
type releaseInfo struct {
	Version string
	Notes   string
	URL     string
	Assets  []releaseAsset
}

// findLatestRelease reads the newest release of the update source. Tests
// replace it with a controlled result.
var findLatestRelease = fetchLatestRelease

// downloadInstaller downloads asset to a file and reports how far it got.
// It returns the file's path. Tests replace it with a controlled result.
var downloadInstaller = fetchInstaller

// downloadInstallScript downloads the release's install.sh, which installs
// its Linux archive. Tests replace it.
var downloadInstallScript = fetchInstaller

// startInstaller starts the downloaded install package and reports whether
// the application should quit in its way. Tests replace it.
var startInstaller = runInstaller

// applyUpdateClient hands the checks and downloads their HTTP client. Tests
// replace it to observe the proxy choice without the network.
var applyUpdateClient = func(client *http.Client) {
	updateClient.Store(client)
}

// updateClient carries the HTTP client of the proxy settings, replaced as
// the settings change. A request takes the client that is current when it
// starts; one under way keeps the client it began with.
var updateClient atomic.Pointer[http.Client]

// httpClient is the client the next request uses: the one the proxy
// settings ask for, or a plain one while none was applied yet.
func httpClient() *http.Client {
	if client := updateClient.Load(); client != nil {
		return client
	}
	return &http.Client{Transport: netproxy.Transport()}
}

// fetchLatestRelease reads the newest release of the update source from the
// GitHub API. A draft or a prerelease is never the API's "latest" release,
// so it is never offered.
func fetchLatestRelease(ctx context.Context) (*releaseInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, updateSourceURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "GoGoPDF")
	// A token of the environment reads a private update source and raises
	// the API's rate limit: `GH_TOKEN` or `GITHUB_TOKEN`, as the GitHub CLI
	// and `mygo build -upload` take it. Releases the app checks when it is
	// installed carry no token, so the repository of a shipped update source
	// is public.
	if token := githubToken(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", updateSourceURL, resp.Status)
	}
	return decodeRelease(resp.Body)
}

// decodeRelease reads the release the GitHub API answers with: its tag,
// notes, page and files.
func decodeRelease(r io.Reader) (*releaseInfo, error) {
	var payload struct {
		TagName string `json:"tag_name"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Size               int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(r).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.TagName == "" {
		return nil, errors.New("the release has no tag")
	}
	rel := &releaseInfo{
		Version: strings.TrimPrefix(payload.TagName, "v"),
		Notes:   payload.Body,
		URL:     payload.HTMLURL,
	}
	if rel.URL == "" {
		rel.URL = updateSourcePage
	}
	for _, a := range payload.Assets {
		rel.Assets = append(rel.Assets, releaseAsset{Name: a.Name, URL: a.BrowserDownloadURL, Size: a.Size})
	}
	return rel, nil
}

// githubToken is the token the check reads the update source with, from the
// environment where there is one: `GH_TOKEN`, then `GITHUB_TOKEN`.
func githubToken() string {
	if token := os.Getenv("GH_TOKEN"); token != "" {
		return token
	}
	return os.Getenv("GITHUB_TOKEN")
}

// installerTarget is the platform whose install package a check picks: the
// running system and architecture and, on Linux, the package family of its
// distribution ("deb" or "rpm"). Tests replace it to choose for another
// platform.
var installerTarget = func() (goos, goarch, linuxFamily string) {
	if runtime.GOOS == "linux" {
		linuxFamily = osReleaseFamily("/etc/os-release")
	}
	return runtime.GOOS, runtime.GOARCH, linuxFamily
}

// osReleaseFamily returns the Linux package family the os-release file at
// path describes, or "" when its distribution has neither package format.
func osReleaseFamily(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return linuxPackageFamily(string(data))
}

// linuxPackageFamily maps an os-release file's ID and ID_LIKE to the package
// family the distribution installs: "deb" for Debian and what is built on
// it, "rpm" for Fedora, RHEL, openSUSE and what is built on them, and ""
// for Arch, Gentoo, Alpine and other distributions with none of the two.
func linuxPackageFamily(osRelease string) string {
	fields := map[string]string{}
	for _, line := range strings.Split(osRelease, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		fields[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	names := append([]string{strings.ToLower(fields["ID"])}, strings.Fields(strings.ToLower(fields["ID_LIKE"]))...)
	for _, name := range names {
		switch name {
		case "debian", "ubuntu", "linuxmint", "pop", "elementary", "zorin", "kali", "raspbian", "devuan", "mx":
			return "deb"
		}
	}
	for _, name := range names {
		switch name {
		case "rhel", "fedora", "centos", "rocky", "almalinux", "ol", "opensuse", "opensuse-leap", "opensuse-tumbleweed", "suse", "sles", "amzn", "oracle", "mageia", "pclinuxos":
			return "rpm"
		}
	}
	return ""
}

// assetArch returns the architecture an asset's file name names: amd64 for
// amd64, x86_64 and x64, arm64 for arm64 and aarch64, and "" where it names
// none, as the universal macOS disk image does.
func assetArch(name string) string {
	// x86_64 is one architecture name with an underscore in it, not the x86
	// and 64 of two tokens.
	lower := strings.ReplaceAll(strings.ToLower(name), "x86_64", "amd64")
	tokens := strings.FieldsFunc(lower, func(r rune) bool {
		return r == '-' || r == '_' || r == '.' || r == ' '
	})
	for _, token := range tokens {
		switch token {
		case "amd64", "x64":
			return "amd64"
		case "arm64", "aarch64":
			return "arm64"
		case "386", "x86", "i386", "i686":
			return "386"
		}
	}
	return ""
}

// installerAsset is the install package of rel that fits this system and
// architecture: the setup executable on Windows, the disk image on macOS
// and, on Linux, the .deb or .rpm package of the distribution's family or
// else the archive that install.sh installs. Packages named for another
// architecture are left for the machines they were built for. The zero
// asset is a release with none of them, whose release page the update
// window opens instead.
func installerAsset(rel *releaseInfo) releaseAsset {
	if rel == nil {
		return releaseAsset{}
	}
	goos, goarch, linuxFamily := installerTarget()
	first := func(match func(name string) bool) releaseAsset {
		for _, a := range rel.Assets {
			if arch := assetArch(a.Name); arch != "" && arch != goarch {
				continue
			}
			if match(strings.ToLower(a.Name)) {
				return a
			}
		}
		return releaseAsset{}
	}
	firstWithSuffix := func(suffixes ...string) releaseAsset {
		for _, suffix := range suffixes {
			if a := first(func(name string) bool { return strings.HasSuffix(name, suffix) }); a.Name != "" {
				return a
			}
		}
		return releaseAsset{}
	}
	switch goos {
	case "windows":
		// The setup executable is `gogopdf-setup-<version>-<arch>.exe`; any
		// other executable is a fallback for installers named differently.
		if a := first(func(name string) bool {
			return strings.Contains(name, "setup") && strings.HasSuffix(name, ".exe")
		}); a.Name != "" {
			return a
		}
		return firstWithSuffix(".exe")
	case "darwin":
		return firstWithSuffix(".dmg", ".pkg", ".tar.gz")
	case "linux":
		switch linuxFamily {
		case "deb":
			return firstWithSuffix(".deb", ".tar.gz")
		case "rpm":
			return firstWithSuffix(".rpm", ".tar.gz")
		default:
			return firstWithSuffix(".tar.gz")
		}
	}
	return releaseAsset{}
}

// installScriptAsset returns the install.sh of rel, the script that installs
// its Linux archive for the current user, or the zero asset without one.
func installScriptAsset(rel *releaseInfo) releaseAsset {
	if rel == nil {
		return releaseAsset{}
	}
	for _, a := range rel.Assets {
		if strings.EqualFold(a.Name, "install.sh") {
			return a
		}
	}
	return releaseAsset{}
}

// needsInstallScript reports whether installing the downloaded file at path
// runs install.sh: the Linux archive has no installer of its own, while the
// .deb and .rpm packages open in the system's installer and the .dmg and
// .exe are installers themselves.
func needsInstallScript(path string) bool {
	return strings.HasSuffix(strings.ToLower(path), ".tar.gz")
}

// fetchInstaller downloads asset to the updates folder of the user's data,
// reporting its progress in bytes, and returns the file's path. A file of
// the same size that is already there stands for the download.
func fetchInstaller(ctx context.Context, asset releaseAsset, progress func(done, total int64)) (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "updates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, asset.Name)
	if info, err := os.Stat(path); err == nil && info.Size() == asset.Size && asset.Size > 0 {
		if progress != nil {
			progress(asset.Size, asset.Size)
		}
		return path, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "GoGoPDF")
	resp, err := httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %s", asset.URL, resp.Status)
	}
	file, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	total := resp.ContentLength
	if asset.Size > 0 {
		total = asset.Size
	}
	var done int64
	buf := make([]byte, 64*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := file.Write(buf[:n]); writeErr != nil {
				return "", writeErr
			}
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return "", readErr
		}
	}
	return path, nil
}

// installerLaunch returns the command that starts the downloaded install
// package at path on goos, and whether the application quits for it. The
// Windows installer replaces the application's files, so the application
// quits in its way. On Linux a .deb or .rpm package opens in the system's
// installer and leaves the app running, while the archive is installed by
// the release's install.sh, which replaces the app in the user's home and
// lets the application quit. A disk image on macOS or a package the system
// opens leaves the app running.
func installerLaunch(goos, path, script string) (name string, args []string, quit bool, err error) {
	switch {
	case goos == "windows":
		return path, nil, true, nil
	case goos == "linux" && needsInstallScript(path):
		if script == "" {
			return "", nil, false, fmt.Errorf("no install.sh to install %s", filepath.Base(path))
		}
		return "sh", []string{script, path}, true, nil
	case goos == "darwin":
		return "open", []string{path}, false, nil
	case goos == "linux":
		return "xdg-open", []string{path}, false, nil
	}
	return "", nil, false, fmt.Errorf("no installer launcher for %s", goos)
}

// runInstaller starts the downloaded install package, with script when it
// is the Linux archive that install.sh must install.
func runInstaller(path, script string) (quit bool, err error) {
	name, args, quit, err := installerLaunch(runtime.GOOS, path, script)
	if err != nil {
		return quit, err
	}
	return quit, exec.Command(name, args...).Start()
}

// savedUpdateCheck is the check strategy the last run kept, the startup one
// while none was kept or the stored name names no strategy.
func savedUpdateCheck() int {
	var stored string
	if !preferences.Get(updateCheckPreference, &stored) {
		return updateCheckStartup
	}
	return updateCheckIndex(stored)
}

// savedUpdateProxy is the proxy choice the last run kept, the system's while
// none was kept or the stored name names no choice.
func savedUpdateProxy() int {
	var stored string
	if !preferences.Get(updateProxyPreference, &stored) {
		return updateProxySystem
	}
	return updateProxyIndex(stored)
}

// savedUpdateProxyURL is the proxy address the last run kept, empty while
// none was kept.
func savedUpdateProxyURL() string {
	var stored string
	preferences.Get(updateProxyURLPreference, &stored)
	return stored
}

// savedUpdateLastCheck is when the app last checked for updates, the zero
// time while it never has.
func savedUpdateLastCheck() time.Time {
	var stored time.Time
	preferences.Get(updateLastCheckPreference, &stored)
	return stored
}

// savedUpdateDownload is the install package an earlier run downloaded: the
// release's version and the file's path, empty while none is kept.
func savedUpdateDownload() (version, path string) {
	var stored struct {
		Version string
		Path    string
	}
	preferences.Get(updateDownloadPreference, &stored)
	return stored.Version, stored.Path
}

// updateCheckIndex names a stored check strategy, the startup one while the
// name is not one of them.
func updateCheckIndex(name string) int {
	for i, n := range updateCheckNames {
		if n == name {
			return i
		}
	}
	return updateCheckStartup
}

// updateProxyIndex names a stored proxy choice, the system's while the name
// is not one of them.
func updateProxyIndex(name string) int {
	for i, n := range updateProxyNames {
		if n == name {
			return i
		}
	}
	return updateProxySystem
}

// rememberUpdateCheck keeps the check strategy for the next launches. Tests
// replace it to observe the choice without writing the user's preferences.
var rememberUpdateCheck = func(choice int) {
	_ = preferences.Set(updateCheckPreference, updateCheckNames[choice])
}

// rememberUpdateProxy keeps the proxy choice and the typed address for the
// next launches. The address is kept however it parses, so the field shows
// the user's own text again. Tests replace it to observe the choices without
// writing the user's preferences.
var rememberUpdateProxy = func(mode int, raw string) {
	_ = preferences.Set(updateProxyPreference, updateProxyNames[mode])
	_ = preferences.Set(updateProxyURLPreference, raw)
}

// rememberUpdateLastCheck keeps when the app last checked for updates, so a
// scheduled check waits its day across launches. Tests replace it to observe
// the choice without writing the user's preferences.
var rememberUpdateLastCheck = func(t time.Time) {
	_ = preferences.Set(updateLastCheckPreference, t)
}

// rememberUpdateDownload keeps the downloaded install package, so the
// install button returns with the version it belongs to. Tests replace it to
// observe the choice without writing the user's preferences.
var rememberUpdateDownload = func(version, path string) {
	_ = preferences.Set(updateDownloadPreference, struct {
		Version string
		Path    string
	}{version, path})
}

// setUpdateCheck keeps the check strategy the settings chose and arms the
// schedule again from it.
func (d *demo) setUpdateCheck(choice int) {
	if choice != updateCheckStartup && choice != updateCheckDaily {
		choice = updateCheckStartup
	}
	d.updateCheck.Set(choice)
	rememberUpdateCheck(choice)
	d.scheduleUpdateCheck()
}

// setUpdateProxy keeps the proxy choice the settings chose and applies the
// proxy settings again: the typed address only counts while the choice is
// manual.
func (d *demo) setUpdateProxy(mode int) {
	if mode != updateProxySystem && mode != updateProxyManual {
		mode = updateProxySystem
	}
	d.updateProxy.Set(mode)
	rememberUpdateProxy(mode, d.updateProxyURL.Peek())
	d.applyUpdateProxy()
}

// setUpdateProxyURL keeps the typed proxy address and applies the proxy
// settings again. A valid address reaches the updater at once, and an
// invalid one shows the note under the field and leaves the client as it
// was.
func (d *demo) setUpdateProxyURL() {
	rememberUpdateProxy(d.updateProxy.Peek(), d.updateProxyURL.Peek())
	d.applyUpdateProxy()
}

// applyUpdateProxy hands the checks and downloads the client the proxy
// settings ask for: the system's own while the choice follows it, and the
// typed proxy while it parses. An empty address under the manual choice
// falls back to the system's, so the settings dialog does not scold a field
// the user has not filled in yet.
func (d *demo) applyUpdateProxy() {
	client, err := updateProxyClient(d.updateProxy.Peek(), d.updateProxyURL.Peek())
	if err != nil {
		d.updateProxyErr.Set(locales.UpdateProxyInvalid())
		return
	}
	d.updateProxyErr.Set("")
	applyUpdateClient(client)
}

// updateProxyClient is the HTTP client for the proxy settings. The system's
// choice takes the transport that follows the system's proxy; the manual one
// takes that transport and points it at the typed address alone, so the
// typed address wins over the environment's and the system's answer alike.
func updateProxyClient(mode int, raw string) (*http.Client, error) {
	if mode != updateProxyManual {
		return &http.Client{Transport: netproxy.Transport()}, nil
	}
	if strings.TrimSpace(raw) == "" {
		return &http.Client{Transport: netproxy.Transport()}, nil
	}
	proxy, err := parseProxyURL(raw)
	if err != nil {
		return nil, err
	}
	transport := netproxy.Transport().Clone()
	transport.Proxy = http.ProxyURL(proxy)
	return &http.Client{Transport: transport}, nil
}

// parseProxyURL checks that raw is a proxy address: a scheme Go's transport
// speaks (http, https or SOCKS5), a host, and nothing a proxy address does
// not carry. It returns the parsed URL, whose optional user information is
// the proxy's own credentials.
func parseProxyURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("the proxy address is empty")
	}
	proxy, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("the proxy address: %w", err)
	}
	switch strings.ToLower(proxy.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, fmt.Errorf("the proxy scheme %q is not http, https or SOCKS5", proxy.Scheme)
	}
	if proxy.Host == "" {
		return nil, errors.New("the proxy address has no host")
	}
	if proxy.RawQuery != "" || proxy.Fragment != "" {
		return nil, errors.New("the proxy address has a query or a fragment")
	}
	if proxy.Path != "" && proxy.Path != "/" {
		return nil, errors.New("the proxy address has a path")
	}
	return proxy, nil
}

// updateCheckWait is how long the schedule waits for the next check. The
// startup strategy checks soon after the launch that armed it, and the
// scheduled one waits for the day after the last check, or checks soon while
// that day is past and none was kept yet.
func updateCheckWait(strategy int, last, now time.Time) time.Duration {
	if strategy != updateCheckDaily {
		return updateFirstWait
	}
	if last.IsZero() {
		return updateFirstWait
	}
	if due := last.Add(updateDay).Sub(now); due > updateFirstWait {
		return due
	}
	return updateFirstWait
}

// updateRecheckWait is how long the schedule waits after a check, and
// whether it checks again at all this run. The startup strategy checks once
// per launch; the scheduled one retries a failed check sooner and otherwise
// waits for its day.
func updateRecheckWait(strategy int, err error, last, now time.Time) (time.Duration, bool) {
	if strategy != updateCheckDaily {
		return 0, false
	}
	if err != nil {
		return updateRetryWait, true
	}
	return updateCheckWait(updateCheckDaily, last, now), true
}

// scheduleUpdateCheck arms the next automatic check of the chosen strategy.
func (d *demo) scheduleUpdateCheck() {
	if d.window == nil {
		return
	}
	d.armUpdateCheck(updateCheckWait(d.updateCheck.Peek(), d.updateLast, time.Now()))
}

// armUpdateCheck arms the timer of the next automatic check, replacing the
// timer before it. A wait of zero or a closed window leaves no timer.
func (d *demo) armUpdateCheck(wait time.Duration) {
	d.stopUpdateCheck()
	if wait <= 0 || d.ctx == nil || d.ctx.Err() != nil {
		return
	}
	d.updateTimer = time.AfterFunc(wait, func() { d.runUpdateCheck(true) })
}

// stopUpdateCheck drops the timer of the next automatic check, as the
// window closes or before the schedule arms another one.
func (d *demo) stopUpdateCheck() {
	if d.updateTimer != nil {
		d.updateTimer.Stop()
		d.updateTimer = nil
	}
}

// runUpdateCheck runs one check off the window thread and applies its
// outcome on the window thread. A scheduled check arms the next one from
// what it found; the check the user asked for leaves the schedule alone.
func (d *demo) runUpdateCheck(reschedule bool) {
	ctx, window := d.ctx, d.window
	if window == nil {
		return
	}
	window.Update(func() { d.updateChecking.Set(true) })
	go func() {
		rel, err := findLatestRelease(ctx)
		window.Update(func() {
			if ctx.Err() != nil {
				return
			}
			d.applyCheck(rel, err)
			if reschedule {
				now := time.Now()
				if wait, again := updateRecheckWait(d.updateCheck.Peek(), err, d.updateLast, now); again {
					d.armUpdateCheck(wait)
				}
			}
		})
	}()
}

// applyCheck shows what a check found: the newer version with its notes, or
// the up-to-date line, and the error of a check that failed.
func (d *demo) applyCheck(rel *releaseInfo, err error) {
	d.updateChecking.Set(false)
	if err != nil {
		d.updateNote.Set(locales.UpdateCheckFailed())
		return
	}
	now := time.Now()
	d.updateLast = now
	rememberUpdateLastCheck(now)
	if rel == nil || mygo.CompareUpdateVersions(currentVersion(), rel.Version) >= 0 {
		d.updateLatest.Set("")
		d.updateNotes.Set("")
		d.updateNote.Set(locales.UpdateUpToDate())
		return
	}
	d.updateLatest.Set(rel.Version)
	d.updateNotes.Set(rel.Notes)
	d.updateURL.Set(rel.URL)
	d.updateAsset.Set(installerAsset(rel))
	d.updateScript = installScriptAsset(rel)
	d.updateNote.Set("")
	if d.updateAsset.Peek().Name == "" {
		// A release with no package for this system is read in the browser.
		d.updateNote.Set(locales.UpdateNoPackage())
	}
	// A download under way keeps its phase; one that failed starts over.
	if phase := d.updatePhase.Peek(); phase != updatePhaseDownloaded && phase != updatePhaseDownloading {
		d.updatePhase.Set(updatePhaseIdle)
	}
	// An install package an earlier run downloaded stands for this version,
	// while its file is still where it was; a Linux archive also needs the
	// install.sh downloaded beside it.
	version, path := savedUpdateDownload()
	if version == rel.Version {
		if info, statErr := os.Stat(path); statErr == nil && info.Size() > 0 {
			scriptPath := ""
			ready := true
			if runtime.GOOS == "linux" && needsInstallScript(path) {
				scriptPath, ready = archiveScriptPath(path, d.updateScript)
			}
			if ready {
				d.updateFile = path
				d.updateScriptFile = scriptPath
				d.updatePhase.Set(updatePhaseDownloaded)
			}
		}
	}
}

// archiveScriptPath returns the downloaded install.sh beside archive that
// installs it, when it is there: a regular non-empty file, of the asset's
// size when the release names one.
func archiveScriptPath(archive string, script releaseAsset) (string, bool) {
	if script.Name == "" {
		return "", false
	}
	path := filepath.Join(filepath.Dir(archive), script.Name)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return "", false
	}
	if script.Size > 0 && info.Size() != script.Size {
		return "", false
	}
	return path, true
}

// checkUpdateNow opens the update window and checks for a newer version at
// once, the check the settings dialog offers.
func (d *demo) checkUpdateNow() {
	d.updateOpen.Set(true)
	d.runUpdateCheck(false)
}

// startUpdateDownload downloads the install package: with the window open on
// its progress, or behind it for the user to carry on reading.
func (d *demo) startUpdateDownload(background bool) {
	if d.updatePhase.Peek() == updatePhaseDownloading {
		return
	}
	asset := d.updateAsset.Peek()
	if asset.Name == "" {
		// A release with no package for this system is read in the browser.
		_ = mygo.Shell.OpenExternal(d.updateURL.Peek())
		return
	}
	d.updatePhase.Set(updatePhaseDownloading)
	d.updateProgress.Set(0)
	d.updateNote.Set("")
	if background {
		d.updateOpen.Set(false)
	}
	ctx, window := d.ctx, d.window
	if window == nil {
		return
	}
	scriptAsset := d.updateScript
	go func() {
		path, err := downloadInstaller(ctx, asset, func(done, total int64) {
			if total > 0 {
				window.Update(func() { d.updateProgress.Set(float64(done) / float64(total)) })
			}
		})
		script := ""
		// The Linux archive has no installer of its own: the release's
		// install.sh installs it for the user, so download it too.
		if err == nil && runtime.GOOS == "linux" && needsInstallScript(path) {
			if scriptAsset.Name == "" {
				err = errors.New("release has no install.sh for its Linux archive")
			} else {
				script, err = downloadInstallScript(ctx, scriptAsset, nil)
			}
		}
		window.Update(func() {
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				d.updateScriptFile = script
			}
			d.finishUpdateDownload(path, err)
		})
	}()
}

// finishUpdateDownload records the downloaded package or the failure of the
// download: the tab strip's button becomes the install one on success, and
// the window offers to download again on failure.
func (d *demo) finishUpdateDownload(path string, err error) {
	if err != nil {
		d.updateScriptFile = ""
		d.updatePhase.Set(updatePhaseFailed)
		d.updateNote.Set(locales.UpdateDownloadFailed())
		return
	}
	d.updateFile = path
	d.updatePhase.Set(updatePhaseDownloaded)
	d.updateNote.Set(locales.UpdateDownloaded())
	rememberUpdateDownload(d.updateLatest.Peek(), path)
}

// installUpdate runs the downloaded install package. The Windows installer
// replaces the application's files, so the application quits in its way.
func (d *demo) installUpdate() {
	if d.updateFile == "" {
		return
	}
	quit, err := startInstaller(d.updateFile, d.updateScriptFile)
	if err != nil {
		d.updatePhase.Set(updatePhaseFailed)
		d.updateNote.Set(locales.UpdateDownloadFailed())
		return
	}
	if quit {
		mygo.App.Quit()
	}
}
