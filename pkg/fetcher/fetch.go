// Package fetcher implements artifact fetch functions
package fetcher

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	neturl "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"text/template"
	"time"

	"github.com/cavaliergopher/grab/v3"
	"github.com/go-resty/resty/v2"
	"golang.org/x/mod/semver"
	"gopkg.in/yaml.v3"

	"github.com/bakito/toolbox/pkg/arch"
	"github.com/bakito/toolbox/pkg/extract"
	"github.com/bakito/toolbox/pkg/github"
	"github.com/bakito/toolbox/pkg/http"
	"github.com/bakito/toolbox/pkg/quietly"
	"github.com/bakito/toolbox/pkg/types"
	"github.com/bakito/toolbox/version"
)

const (
	toolboxConfFile      = ".toolbox.yaml"
	toolboxDocConfigFile = ".config/toolbox.yaml"
	toolboxVersionsFile  = ".toolbox-versions.yaml"
	oldExecutablePrefix  = ".toolbox-old."
)

var (
	aliases = map[string][]string{
		"amd64":   {"x86_64", "64", "64bit"},
		"arm64":   {"aarch64", "arm64", "arm64bit"},
		"windows": {"win", "win64"},
		"linux":   {"linux64"},
	}
	stopAliases = map[string][]string{
		"amd64":   {"arm", "aarch64", "mips", "ppc", "risc", "s390", "loongarch"},
		"arm64":   {"loongarch", "mips", "ppc", "risc", "s390"},
		"windows": {"darwin"},
	}

	excludedSuffixes = []string{"sum", "sha256", "sha512", "sbom", "pem", "sig", "rpm", "txt", "deb", "json", "asc", "apk"}
)

func New() Fetcher {
	return &fetcher{
		grabClient: grab.NewClient(),
	}
}

type Fetcher interface {
	Fetch(cfgFile string, selectedTools ...string) error
}
type fetcher struct {
	executablePath string
	upx            bool
	githubToken    string
	grabClient     *grab.Client
}

func (f *fetcher) Fetch(cfgFile string, selectedTools ...string) error {
	var err error
	f.executablePath, err = os.Executable()
	if err != nil {
		return err
	}

	log.Printf("🧰 toolbox %s", version.Version)
	tb, _, err := ReadToolbox(cfgFile)
	if err != nil {
		return err
	}

	f.githubToken, err = resolveGithubToken(tb)
	if err != nil {
		return err
	}

	client := resty.New()

	// the self update check must not prevent fetching the tools (e.g. when rate limited)
	if tbRel, err := github.LatestRelease(client, "bakito/toolbox", f.githubToken, true, ""); err != nil {
		log.Printf("⚠️ could not check for a new toolbox version: %v", err)
	} else if tbRel.TagName != "" && tbRel.TagName != version.Version {
		log.Printf("🌟 A new toolbox version is available %s (current: %s)\n", tbRel.TagName, version.Version)
	}

	if tb.HasGithubTools() && !github.TokenSet(f.githubToken) {
		log.Print(
			"⚠️ when using github tools, defining a github token in '~/" + github.TokenFile +
				"' or env variable '" + github.EnvGithubToken + "' is recommended",
		)
	}
	if err := sanitizeTargetDir(tb); err != nil {
		return err
	}

	if tb.Upx {
		f.checkUpxAvailable()
	}

	if err := f.assureTargetDirAvailable(tb); err != nil {
		return err
	}

	if err := f.deleteOldBinary(tb); err != nil {
		return err
	}

	if tb.Aliases != nil {
		aliases = *tb.Aliases
	}

	ver, err := readVersions(tb.Target)
	if err != nil {
		return err
	}

	tmp, err := os.MkdirTemp("", "toolbox")
	if err != nil {
		return err
	}

	defer func() { _ = os.RemoveAll(tmp) }()

	tools := tb.GetTools()
	fmt.Println()
	for _, tool := range tools {
		if contains(selectedTools, tool.Name) {
			if err := f.handleTool(client, ver, tmp, tb, tool); err != nil {
				if _, ok := errors.AsType[*validationError](err); !ok {
					return err
				}
				tool.Invalid = true
			}
		} else {
			// keep current version
			tool.Version = ver[tool.Name]
		}
	}

	// save versions
	return SaveYamlFile(filepath.Join(tb.Target, toolboxVersionsFile), tb.Versions())
}

// resolveGithubToken returns the token of the token file or the deprecated config field.
// If empty, the github client falls back to the env variable.
// The token of the file must not be stored in the toolbox struct, as it would be exposed when the config is saved.
func resolveGithubToken(tb *types.Toolbox) (string, error) {
	configToken := strings.TrimSpace(tb.GithubAPIToken)
	if configToken != "" {
		log.Printf("⚠️ 'githubApiToken' in the config is deprecated, move the token to '~/%s'", github.TokenFile)
	}

	path, err := github.TokenFilePath()
	if err != nil {
		// the token file is optional, fetching must also work without a home dir
		log.Printf("⚠️ %v", err)
	} else {
		token, err := github.ReadTokenFile(path)
		if err != nil {
			return "", err
		}
		if token != "" {
			return token, nil
		}
	}
	return configToken, nil
}

func sanitizeTargetDir(tb *types.Toolbox) error {
	if tb.Target == "" {
		tb.Target = "./tools"
	} else if strings.HasPrefix(tb.Target, "~/") {
		dir, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("could not resolve home dir for target %q: %w", tb.Target, err)
		}
		tb.Target = filepath.Join(dir, tb.Target[2:])
	}
	return nil
}

func (*fetcher) assureTargetDirAvailable(tb *types.Toolbox) error {
	if _, err := os.Stat(tb.Target); err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		if tb.CreateTarget != nil && !*tb.CreateTarget {
			return fmt.Errorf("target dir %q does not exist and may not be created", tb.Target)
		}

		log.Printf("Creating target dir %q\n", tb.Target)
		if err := os.MkdirAll(tb.Target, 0o700); err != nil {
			return fmt.Errorf("could not create target dir %q: %w", tb.Target, err)
		}
	}
	return nil
}

// deleteOldBinary removes executables that were renamed during a previous self update (only in the target dir itself).
func (*fetcher) deleteOldBinary(tb *types.Toolbox) error {
	entries, err := os.ReadDir(tb.Target)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), oldExecutablePrefix) {
			continue
		}
		toolPath := filepath.Join(tb.Target, e.Name())
		if err := os.Remove(toolPath); err != nil {
			return err
		}
		log.Printf("🗑️  Delete old tool %s\n", toolPath)
	}
	return nil
}

func (f *fetcher) checkUpxAvailable() {
	cmd := exec.CommandContext(context.TODO(), "upx", "--version")
	_, err := cmd.Output()
	if err == nil {
		log.Print("🗜️ upx is available")
		f.upx = true
	}
}

func SaveYamlFile(path string, obj any) error {
	var b bytes.Buffer
	env := yaml.NewEncoder(&b)
	env.SetIndent(2)

	if err := env.Encode(obj); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o600)
}

func (f *fetcher) handleTool(
	client *resty.Client,
	ver map[string]string,
	tmp string,
	tb *types.Toolbox,
	tool *types.Tool,
) error {
	log.Printf("🛠  Processing %s\n", tool.Name)
	defer fmt.Println()
	var ghr *types.GithubRelease
	var err error
	configVersion := tool.Version
	currentVersion := ver[tool.Name]
	if tool.Github != "" {
		if configVersion == "" {
			ghr, err = github.LatestRelease(client, tool.Github, f.githubToken, false, tool.ReleasePattern)
		} else {
			ghr, err = github.Release(client, tool.Github, configVersion, f.githubToken, false)
		}
		if err != nil {
			return err
		}

		if tool.Version == "" {
			tool.Version = ghr.TagName
			if currentVersion != "" && tool.Version != currentVersion {
				log.Printf("Latest Version: %s (current: %s)", tool.Version, currentVersion)
			} else {
				log.Printf("Latest Version: %s", tool.Version)
			}
		}
	}

	if isNewer(currentVersion, tool.Version) {
		log.Print("✅ Skipping since newer version is installed\n")
		return nil
	}

	if tool.Version == currentVersion {
		if configVersion != "" {
			log.Printf("✅ Skipping since already configured version %s\n", configVersion)
		} else {
			log.Print("✅ Skipping since already latest version\n")
		}
		return nil
	}

	if tool.DownloadURL != "" {
		return f.downloadFromURL(client, tb, ver, tmp, tool)
	} else if ghr != nil {
		return f.downloadViaGithub(tb, tool, ghr, tmp)
	}
	return nil
}

// isNewer returns true if v is a newer semver version than other.
func isNewer(v, other string) bool {
	if !semver.IsValid(v) || !semver.IsValid(other) {
		return false
	}
	return semver.Compare(v, other) > 0
}

func (f *fetcher) downloadViaGithub(tb *types.Toolbox, tool *types.Tool, ghr *types.GithubRelease, tmp string) error {
	matching := findMatching(tb, tool.Name, ghr.Assets)
	tool.CouldNotBeFound = true
	if matching != nil {
		tool.CouldNotBeFound = false
		if err := f.fetchTool(tool, tool.Name, matching.BrowserDownloadURL, tmp, tb.Target); err != nil {
			return err
		}
	}
	for _, add := range tool.Additional {
		matching := findMatching(tb, add, ghr.Assets)
		if matching != nil {
			tool.CouldNotBeFound = false
			if err := f.fetchTool(tool, add, matching.BrowserDownloadURL, tmp, tb.Target); err != nil {
				return err
			}
		}
	}
	if tool.CouldNotBeFound {
		log.Print("❌ Couldn't find a file here!\n")
	}
	return nil
}

func (f *fetcher) downloadFromURL(
	client *resty.Client,
	tb *types.Toolbox,
	ver map[string]string,
	tmp string,
	tool *types.Tool,
) error {
	currentVersion := ver[tool.Name]
	if strings.HasPrefix(tool.Version, "http") {
		versionURL := tool.Version
		resp, err := client.R().
			EnableTrace().
			Get(versionURL)
		if err != nil {
			return http.CheckError(err)
		}
		if resp.IsError() {
			return fmt.Errorf("could not read version from %s: %s", versionURL, resp.Status())
		}
		// version files usually end with a newline
		tool.Version = strings.TrimSpace(string(resp.Body()))
		if tool.Version == "" {
			return fmt.Errorf("could not read version from %s: empty response", versionURL)
		}

		if currentVersion != "" && tool.Version != currentVersion {
			log.Printf("Latest Version: %s (current: %s)", tool.Version, currentVersion)
		} else {
			log.Printf("Latest Version: %s", tool.Version)
		}
	}

	if tool.Version == currentVersion {
		log.Print("✅ Skipping since already latest version\n")
		return nil
	}
	url, err := parseTemplate(tool.DownloadURL, tool.Version)
	if err != nil {
		return err
	}
	return f.fetchTool(tool, tool.Name, url, tmp, tb.Target)
}

func findMatching(tb *types.Toolbox, toolName string, assets []types.Asset) *types.Asset {
	var matching []*types.Asset
	for i := range assets {
		a := assets[i]
		if strings.Contains(a.Name, toolName) &&
			matches(runtime.GOOS, a.Name) &&
			!hasForbiddenSuffix(tb, a) {
			matching = append(matching, &a)
		}
	}

	slices.SortFunc(matching, func(a, b *types.Asset) int {
		mi := strings.HasPrefix(a.Name, toolName+"-")
		mj := strings.HasPrefix(b.Name, toolName+"-")

		if mi == mj {
			mi = isExactMatch(runtime.GOARCH, a.Name)
			mj = isExactMatch(runtime.GOARCH, b.Name)
		}
		if mi == mj {
			mi = matches(runtime.GOARCH, a.Name)
			mj = matches(runtime.GOARCH, b.Name)
		}
		if mi == mj {
			mi = strings.Contains(a.Name, runtime.GOARCH)
			mj = strings.Contains(b.Name, runtime.GOARCH)
		}
		if mi == mj {
			// prefer non archive files
			mi = !strings.Contains(a.Name, ".")
			mj = !strings.Contains(b.Name, ".")
		}
		if mi == mj {
			// prefer non archive files
			mi = strings.HasSuffix(a.Name, defaultFileExtension())
			mj = strings.HasSuffix(b.Name, defaultFileExtension())
		}
		if mi == mj {
			return extensionWeight(b.Name) - extensionWeight(a.Name)
		}
		if mi == mj {
			return 0
		}

		if mi {
			return -1
		}
		return 1
	})
	if len(matching) == 0 {
		return nil
	}
	return matching[0]
}

func hasForbiddenSuffix(tb *types.Toolbox, a types.Asset) bool {
	excl := excludedSuffixes
	if tb != nil && len(tb.ExcludedSuffixes) != 0 {
		excl = tb.ExcludedSuffixes
	}
	ln := strings.ToLower(a.Name)
	for _, suffix := range excl {
		if strings.HasSuffix(ln, strings.ToLower(suffix)) ||
			strings.Contains(ln, "."+strings.ToLower(suffix)+".") {
			return true
		}
	}
	return false
}

func parseTemplate(templ, v string) (string, error) {
	ut, err := template.New("url").Option("missingkey=error").Parse(templ)
	if err != nil {
		return "", fmt.Errorf("invalid downloadURL template %q: %w", templ, err)
	}

	var b bytes.Buffer
	if err := ut.Execute(&b, templateData(v)); err != nil {
		return "", fmt.Errorf("invalid downloadURL template %q: %w", templ, err)
	}
	return b.String(), nil
}

func templateData(v string) map[string]string {
	return map[string]string{
		"Version":    v,
		"VersionNum": strings.TrimPrefix(v, "v"),
		"OS":         runtime.GOOS,
		"Arch":       runtime.GOARCH,
		"ArchBIT":    strconv.Itoa(strconv.IntSize),
		"FileExt":    defaultFileExtension(),
	}
}

func (f *fetcher) fetchTool(tool *types.Tool, toolName, url, tmpDir, targetDir string) error {
	dir := filepath.Join(tmpDir, toolName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fileName := fileNameFromURL(url)
	path := filepath.Join(dir, fileName)
	log.Printf("📥 Downloading %s", url)
	if err := f.downloadFile(path, url); err != nil {
		return err
	}
	extracted, err := extract.File(path, dir)
	if err != nil {
		return err
	}
	downloadedName := toolName
	if !extracted {
		downloadedName = fileName
	}
	if err := f.moveToTarget(tool, toolName, targetDir, dir, downloadedName, false); err != nil {
		return err
	}

	for _, add := range tool.Additional {
		if toolName != add {
			if err := f.moveToTarget(tool, add, targetDir, dir, add, true); err != nil {
				return err
			}
		}
	}

	return nil
}

// fileNameFromURL returns the last path segment of the url, ignoring query and fragment.
func fileNameFromURL(rawURL string) string {
	p := rawURL
	if u, err := neturl.Parse(rawURL); err == nil && u.Path != "" {
		p = u.Path
	}
	return p[strings.LastIndex(p, "/")+1:]
}

func (*fetcher) validate(targetPath, check string) error {
	match, err := arch.DoesBinaryMatchCurrentOSArch(targetPath)
	if err != nil {
		log.Printf("📐🚫 Arch check failed: %v", err)
		return ValidationError("arch check failed %v", err)
	}
	if !match {
		log.Print("📐🚫 Arch doesn't match system")
		return ValidationError("arch doesn't match system")
	}
	log.Print("📐 Arch matches")

	if check != "" {
		// #nosec G204:
		cmd := exec.CommandContext(context.TODO(), targetPath, strings.Fields(check)...)
		if _, err := cmd.Output(); err != nil {
			log.Printf("🚫 Check failed ('%s %s'): %v", targetPath, check, err)
			return ValidationError("check failed %v", err)
		}
		log.Printf("👍 Check successful ('%s %s')", targetPath, check)
	}
	return nil
}

func (f *fetcher) moveToTarget(
	tool *types.Tool,
	trueToolName string,
	targetDir string,
	dir string,
	downloadedName string,
	isAdditional bool,
) error {
	trueBinaryName := binaryName(trueToolName)
	targetFilePath, err := filepath.Abs(filepath.Join(targetDir, trueBinaryName))
	if err != nil {
		return err
	}
	if f.executablePath == targetFilePath {
		renameTo := filepath.Join(targetDir, oldExecutablePrefix+trueBinaryName)
		err = os.Rename(targetFilePath, renameTo)
		if err != nil {
			return err
		}
		log.Printf("🔀 Rename current executable to %s", renameTo)
	}
	ok, err := f.copyTool(tool, dir, downloadedName, targetDir, trueToolName)
	if err != nil {
		if errors.Is(err, syscall.ETXTBSY) {
			renameTo := filepath.Join(targetDir, oldExecutablePrefix+trueBinaryName)
			if renameErr := os.Rename(targetFilePath, renameTo); renameErr != nil {
				return err
			}
			log.Printf("🔀 Rename busy executable to %s", renameTo)
			ok, err = f.copyTool(tool, dir, downloadedName, targetDir, trueToolName)
		}
		if err != nil {
			return err
		}
	}
	if !ok && !isAdditional {
		return fmt.Errorf("could not find: %s", downloadedName)
	}
	return nil
}

func (f *fetcher) copyTool(
	tool *types.Tool,
	dir string,
	fileName string,
	targetDir string,
	targetName string,
) (bool, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	var dirs []os.DirEntry
	for _, file := range files {
		if file.IsDir() {
			dirs = append(dirs, file)
		} else if fileMatches(file, fileName) {
			sourcePath := filepath.Join(dir, file.Name())
			targetPath := filepath.Join(targetDir, binaryName(targetName))

			if err := copyFile(sourcePath, targetPath); err != nil {
				return false, err
			}
			if err := f.validate(targetPath, tool.Check); err != nil {
				return true, err
			}

			if f.upx {
				if tool.SkipUpx {
					log.Print("⏭️️ Skipping upx compression")
				} else {
					f.upxCompress(targetPath)
				}
			}

			return true, nil
		}
	}
	for _, d := range dirs {
		ok, err := f.copyTool(tool, filepath.Join(dir, d.Name()), fileName, targetDir, targetName)
		if ok || err != nil {
			return ok, err
		}
	}
	return false, nil
}

func (*fetcher) upxCompress(targetPath string) {
	log.Print("🗜️ Compressing with upx")
	cmd := exec.CommandContext(context.TODO(), "upx", "-q", "-q", targetPath)
	stdout, err := cmd.Output()
	if err == nil {
		// expected output: "<original size> -> <compressed size> <ratio> <format> <file>"
		parts := strings.Fields(string(stdout))
		if len(parts) > 3 {
			size, _ := strconv.Atoi(parts[2])
			log.Printf("\tCompressed to %s (%s)", parts[3], formatBytes(int64(size)))
		} else {
			log.Print("\tCompressed")
		}
	} else {
		if ee, ok := errors.AsType[*exec.ExitError](err); ok && ee.ExitCode() == 2 {
			log.Print("\tAlready Compressed")
		} else {
			log.Printf("\tCompression error: %v", err)
		}
	}
}

func fileMatches(file os.DirEntry, fileName string) bool {
	return file.Name() == binaryName(fileName) ||
		file.Name() == fileName ||
		file.Name() == binaryName(fmt.Sprintf("%s_%s_%s", fileName, runtime.GOOS, runtime.GOARCH)) ||
		file.Name() == binaryName(fmt.Sprintf("%s-%s_%s", fileName, runtime.GOOS, runtime.GOARCH))
}

func copyFile(sourcePath, targetPath string) error {
	from, err := os.Open(sourcePath)
	if err != nil {
		return err
	}

	fromStat, err := from.Stat()
	if err != nil {
		return err
	}
	defer quietly.Close(from)

	to, err := os.OpenFile(targetPath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer quietly.Close(to)
	log.Printf("Copy %s to %s (%v)", from.Name(), to.Name(), formatBytes(fromStat.Size()))
	_, err = to.ReadFrom(from)
	return err
}

func ReadToolbox(cfgFile string) (*types.Toolbox, string, error) {
	var tbFile string
	if cfgFile != "" {
		// an explicitly defined config must exist, do not silently fall back to another config
		if _, err := os.Stat(cfgFile); err != nil {
			return nil, "", fmt.Errorf("could not read config %q: %w", cfgFile, err)
		}
		tbFile = cfgFile
	}

	if tbFile == "" {
		tbFile = filepath.Join(".", toolboxConfFile)
		if _, err := os.Stat(tbFile); errors.Is(err, os.ErrNotExist) {
			userHomeDir, err := os.UserHomeDir()
			if err != nil {
				return nil, "", err
			}

			homePath := filepath.Join(userHomeDir, toolboxDocConfigFile)
			if _, err := os.Stat(homePath); err == nil {
				tbFile = homePath
			} else {
				homePath = filepath.Join(userHomeDir, toolboxConfFile)
				if _, err := os.Stat(homePath); err == nil {
					tbFile = homePath
				}
			}
		}
	}
	log.Printf("📒 Reading config %s\n", tbFile)
	b, err := os.ReadFile(tbFile)
	if err != nil {
		return nil, "", err
	}
	tb := &types.Toolbox{}
	err = yaml.Unmarshal(b, tb)
	if err != nil {
		return nil, "", err
	}

	return tb, tbFile, nil
}

func readVersions(target string) (map[string]string, error) {
	ver := make(map[string]string)
	path := filepath.Join(target, toolboxVersionsFile)
	if _, err := os.Stat(path); err == nil {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		v := &types.Versions{}
		err = yaml.Unmarshal(b, v)
		if err != nil {
			return nil, err
		}
		ver = v.Versions
	}
	return ver, nil
}

func matches(info, name string) bool {
	ln := strings.ToLower(name)
	if strings.Contains(ln, strings.ToLower(info)) {
		return true
	}

	for _, a := range aliases[info] {
		if strings.Contains(ln, a) {
			matches := true
			for _, sa := range stopAliases[info] {
				if strings.Contains(ln, sa) {
					matches = false
					break
				}
			}
			if matches {
				return true
			}
		}
	}

	return false
}

func isExactMatch(info, name string) bool {
	ln := strings.ToLower(name)
	return strings.Contains(ln, strings.ToLower(info))
}

func extensionWeight(name string) int {
	ln := strings.ToLower(name)
	if strings.HasSuffix(ln, ".tar.gz") || strings.HasSuffix(ln, ".tgz") {
		return 10
	}
	if strings.HasSuffix(ln, ".tar.xz") || strings.HasSuffix(ln, ".txz") {
		return 9
	}
	if strings.HasSuffix(ln, ".zip") {
		return 8
	}
	return 0
}

func (f *fetcher) downloadFile(path, url string) (err error) {
	req, err := grab.NewRequest(path, url)
	if err != nil {
		return err
	}
	req.HTTPRequest.Header.Set("User-Agent", "toolbox/"+version.Version)

	resp := f.grabClient.Do(req)

	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()

Loop:
	for {
		select {
		case <-t.C:
			fmt.Printf("\r  %s / %s (%.2f%%) %s/s            ",
				formatBytes(resp.BytesComplete()),
				formatBytes(resp.Size()),
				100*resp.Progress(),
				formatBytes(int64(resp.BytesPerSecond())))

		case <-resp.Done:
			fmt.Printf("\r  %s / %s (%.2f%%) %s/s            ",
				formatBytes(resp.BytesComplete()),
				formatBytes(resp.Size()),
				100*resp.Progress(),
				formatBytes(int64(resp.BytesPerSecond())))
			fmt.Println()
			break Loop
		}
	}

	if resp.Err() != nil {
		return http.CheckError(resp.Err())
	}

	log.Printf("Download saved to %s", resp.Filename)
	return nil
}

func contains(list []string, v string) bool {
	if slices.Contains(list, v) {
		return true
	}
	return len(list) == 0
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}
