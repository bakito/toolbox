package fetcher

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bakito/toolbox/pkg/types"
)

func TestIsNewer(t *testing.T) {
	tests := []struct {
		version, other string
		want           bool
	}{
		{"v1.2.0", "v1.1.0", true},
		{"v1.1.0", "v1.2.0", false},
		{"v1.1.0", "v1.1.0", false},
		{"v1.10.0", "v1.9.0", true},
		{"1.2.0", "v1.1.0", false}, // not a valid semver (missing v)
		{"v1.2.0", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		if got := isNewer(tt.version, tt.other); got != tt.want {
			t.Errorf("isNewer(%q, %q) = %v, want %v", tt.version, tt.other, got, tt.want)
		}
	}
}

func TestParseTemplate(t *testing.T) {
	got, err := parseTemplate("https://x/{{ .Version }}/{{ .VersionNum }}/{{ .OS }}/{{ .Arch }}/tool{{ .FileExt }}", "v1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	want := "https://x/v1.2.3/1.2.3/" + runtime.GOOS + "/" + runtime.GOARCH + "/tool" + defaultFileExtension()
	if got != want {
		t.Errorf("parseTemplate() = %q, want %q", got, want)
	}

	if _, err := parseTemplate("https://x/{{ .Version ", "v1"); err == nil {
		t.Error("expected error for invalid template syntax")
	}
	if _, err := parseTemplate("https://x/{{ .Unknown }}", "v1"); err == nil {
		t.Error("expected error for unknown template key")
	}
}

func TestFileNameFromURL(t *testing.T) {
	tests := map[string]string{
		"https://example.com/download/tool.tar.gz":               "tool.tar.gz",
		"https://example.com/download/tool.tar.gz?token=abc&x=y": "tool.tar.gz",
		"https://example.com/download/tool#fragment":             "tool",
		"https://example.com/a/b/c/tool-linux-amd64":             "tool-linux-amd64",
	}
	for url, want := range tests {
		if got := fileNameFromURL(url); got != want {
			t.Errorf("fileNameFromURL(%q) = %q, want %q", url, got, want)
		}
	}
}

func TestFormatBytes(t *testing.T) {
	tests := map[int64]string{
		0:                      "0 B",
		1023:                   "1023 B",
		1024:                   "1.0 KiB",
		1536:                   "1.5 KiB",
		1024 * 1024:            "1.0 MiB",
		5 * 1024 * 1024 * 1024: "5.0 GiB",
	}
	for b, want := range tests {
		if got := formatBytes(b); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", b, got, want)
		}
	}
}

func TestContains(t *testing.T) {
	if !contains(nil, "a") {
		t.Error("an empty selection must select all tools")
	}
	if !contains([]string{"a", "b"}, "b") {
		t.Error("selected tool must be contained")
	}
	if contains([]string{"a", "b"}, "c") {
		t.Error("not selected tool must not be contained")
	}
}

func TestMatches(t *testing.T) {
	tests := []struct {
		info, name string
		want       bool
	}{
		{"amd64", "tool-linux-amd64", true},
		{"amd64", "tool-linux-x86_64", true},
		{"amd64", "tool_Linux_X86_64.tar.gz", true},
		{"amd64", "tool-linux-64bit", true},
		{"amd64", "tool-linux-arm64", false}, // "64" alias stopped by "arm"
		{"amd64", "tool-linux-ppc64le", false},
		{"arm64", "tool-linux-aarch64", true},
		{"arm64", "tool-linux-amd64", false},
		{"windows", "tool-win64.zip", true},
		{"windows", "tool-darwin-universal", false},
		{"linux", "tool-linux64", true},
		{"linux", "tool-darwin-amd64", false},
	}
	for _, tt := range tests {
		if got := matches(tt.info, tt.name); got != tt.want {
			t.Errorf("matches(%q, %q) = %v, want %v", tt.info, tt.name, got, tt.want)
		}
	}
}

func TestHasForbiddenSuffix(t *testing.T) {
	tests := []struct {
		name string
		tb   *types.Toolbox
		want bool
	}{
		{name: "tool-linux-amd64", want: false},
		{name: "tool-linux-amd64.tar.gz", want: false},
		{name: "tool-linux-amd64.tar.gz.sha256", want: true},
		{name: "tool-linux-amd64.SHA256", want: true},
		{name: "tool_checksums.txt", want: true},
		{name: "tool.sig.tar.gz", want: true},
		{name: "tool-linux-amd64.deb", want: true},
		{name: "tool-linux-amd64.deb", tb: &types.Toolbox{ExcludedSuffixes: []string{"rpm"}}, want: false},
		{name: "tool-linux-amd64.rpm", tb: &types.Toolbox{ExcludedSuffixes: []string{"rpm"}}, want: true},
	}
	for _, tt := range tests {
		if got := hasForbiddenSuffix(tt.tb, types.Asset{Name: tt.name}); got != tt.want {
			t.Errorf("hasForbiddenSuffix(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestExtensionWeight(t *testing.T) {
	if extensionWeight("a.tar.gz") <= extensionWeight("a.tar.xz") ||
		extensionWeight("a.tar.xz") <= extensionWeight("a.zip") ||
		extensionWeight("a.zip") <= extensionWeight("a") {
		t.Error("expected weight order tar.gz > tar.xz > zip > other")
	}
	if extensionWeight("A.TGZ") != extensionWeight("a.tar.gz") || extensionWeight("a.txz") != extensionWeight("a.tar.xz") {
		t.Error("short and long extensions must have the same weight")
	}
}

func TestSanitizeTargetDir(t *testing.T) {
	tb := &types.Toolbox{}
	if err := sanitizeTargetDir(tb); err != nil || tb.Target != "./tools" {
		t.Errorf("empty target: got %q, %v", tb.Target, err)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tb = &types.Toolbox{Target: "~/bin"}
	if err := sanitizeTargetDir(tb); err != nil || tb.Target != filepath.Join(home, "bin") {
		t.Errorf("home target: got %q, %v", tb.Target, err)
	}

	tb = &types.Toolbox{Target: "/opt/bin"}
	if err := sanitizeTargetDir(tb); err != nil || tb.Target != "/opt/bin" {
		t.Errorf("absolute target: got %q, %v", tb.Target, err)
	}
}

func TestAssureTargetDirAvailable(t *testing.T) {
	f := &fetcher{}
	base := t.TempDir()

	t.Run("existing dir", func(t *testing.T) {
		if err := f.assureTargetDirAvailable(&types.Toolbox{Target: base}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("create missing dir", func(t *testing.T) {
		target := filepath.Join(base, "a", "b")
		if err := f.assureTargetDirAvailable(&types.Toolbox{Target: target}); err != nil {
			t.Fatal(err)
		}
		if fi, err := os.Stat(target); err != nil || !fi.IsDir() {
			t.Fatalf("target dir not created: %v", err)
		}
	})
	t.Run("creation not allowed", func(t *testing.T) {
		createTarget := false
		target := filepath.Join(base, "not-allowed")
		if err := f.assureTargetDirAvailable(&types.Toolbox{Target: target, CreateTarget: &createTarget}); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("creation fails", func(t *testing.T) {
		file := filepath.Join(base, "file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := f.assureTargetDirAvailable(&types.Toolbox{Target: filepath.Join(file, "sub")}); err == nil {
			t.Fatal("expected error when target can not be created")
		}
	})
}

func TestDeleteOldBinary(t *testing.T) {
	target := t.TempDir()
	old := filepath.Join(target, oldExecutablePrefix+"toolbox")
	keep := filepath.Join(target, "toolbox")
	nestedOld := filepath.Join(target, "sub", oldExecutablePrefix+"other")
	for _, p := range []string{old, keep, nestedOld} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := (&fetcher{}).deleteOldBinary(&types.Toolbox{Target: target}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("old binary must be deleted")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("current binary must be kept")
	}
	if _, err := os.Stat(nestedOld); err != nil {
		t.Error("files in sub directories must not be touched")
	}

	if err := (&fetcher{}).deleteOldBinary(&types.Toolbox{Target: filepath.Join(target, "missing")}); err == nil {
		t.Error("expected error for missing target dir")
	}
}

func TestVersionsFile(t *testing.T) {
	target := t.TempDir()

	ver, err := readVersions(target)
	if err != nil || len(ver) != 0 {
		t.Fatalf("missing versions file: got %v, %v", ver, err)
	}

	in := &types.Versions{Versions: map[string]string{"a": "v1.0.0", "b": "1.2"}}
	if err := SaveYamlFile(filepath.Join(target, toolboxVersionsFile), in); err != nil {
		t.Fatal(err)
	}
	ver, err = readVersions(target)
	if err != nil {
		t.Fatal(err)
	}
	if len(ver) != 2 || ver["a"] != "v1.0.0" || ver["b"] != "1.2" {
		t.Errorf("unexpected versions %v", ver)
	}

	if err := os.WriteFile(filepath.Join(target, toolboxVersionsFile), []byte("versions: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readVersions(target); err == nil {
		t.Error("expected error for invalid versions file")
	}
}

func TestReadToolbox(t *testing.T) {
	t.Run("explicit config must exist", func(t *testing.T) {
		_, _, err := ReadToolbox(filepath.Join(t.TempDir(), "missing.yaml"))
		if err == nil || !strings.Contains(err.Error(), "missing.yaml") {
			t.Fatalf("expected error naming the missing config, got %v", err)
		}
	})

	t.Run("invalid yaml", func(t *testing.T) {
		cfg := filepath.Join(t.TempDir(), "tb.yaml")
		if err := os.WriteFile(cfg, []byte("tools: ["), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ReadToolbox(cfg); err == nil {
			t.Fatal("expected error for invalid yaml")
		}
	})

	t.Run("fallback to home config", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Chdir(t.TempDir())
		cfg := filepath.Join(home, toolboxDocConfigFile)
		if err := os.MkdirAll(filepath.Dir(cfg), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(cfg, []byte("target: /from/home\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		tb, file, err := ReadToolbox("")
		if err != nil {
			t.Fatal(err)
		}
		if file != cfg || tb.Target != "/from/home" {
			t.Errorf("got %q / %q", file, tb.Target)
		}
	})

	t.Run("current dir config wins", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		wd := t.TempDir()
		t.Chdir(wd)
		if err := os.WriteFile(filepath.Join(home, toolboxConfFile), []byte("target: /from/home\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(wd, toolboxConfFile), []byte("target: /from/wd\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		tb, _, err := ReadToolbox("")
		if err != nil {
			t.Fatal(err)
		}
		if tb.Target != "/from/wd" {
			t.Errorf("got %q", tb.Target)
		}
	})
}
