package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"github.com/bakito/toolbox/pkg/fetcher"
	"github.com/bakito/toolbox/pkg/github"
	"github.com/bakito/toolbox/pkg/types"
)

func runAdd(t *testing.T, args ...string) error {
	t.Helper()
	// flags of the global command keep their values between executions
	addCmd.Flags().VisitAll(func(f *pflag.Flag) {
		if sv, ok := f.Value.(pflag.SliceValue); ok {
			_ = sv.Replace(nil)
		} else {
			_ = f.Value.Set(f.DefValue)
		}
		f.Changed = false
	})
	rootCmd.SetArgs(append([]string{"add"}, args...))
	return rootCmd.Execute()
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), ".toolbox.yaml")
	if err := os.WriteFile(cfg, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func readConfig(t *testing.T, cfg string) *types.Toolbox {
	t.Helper()
	tb, _, err := fetcher.ReadToolbox(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func TestAdd(t *testing.T) {
	t.Run("add github tool to empty config", func(t *testing.T) {
		cfg := writeConfig(t, "target: ./bin\n")
		args := []string{
			"gh",
			"-c",
			cfg,
			"--github",
			"cli/cli",
			"--version",
			"v2.0.0",
			"--additional",
			"x",
			"--additional",
			"y",
		}
		if err := runAdd(t, args...); err != nil {
			t.Fatal(err)
		}
		tool := readConfig(t, cfg).Tools["gh"]
		if tool == nil || tool.Github != "cli/cli" || tool.Version != "v2.0.0" || len(tool.Additional) != 2 {
			t.Errorf("unexpected tool %+v", tool)
		}
	})

	t.Run("add google tool", func(t *testing.T) {
		cfg := writeConfig(t, "tools: {}\n")
		if err := runAdd(t, "gtool", "-c", cfg, "--google", "https://example.com/gtool"); err != nil {
			t.Fatal(err)
		}
		tool := readConfig(t, cfg).Tools["gtool"]
		if tool == nil || tool.Google != "https://example.com/gtool" {
			t.Errorf("google url must be saved, got %+v", tool)
		}
	})

	t.Run("update existing tool switches source", func(t *testing.T) {
		cfg := writeConfig(t, `tools:
  kubectl:
    github: kubernetes/kubernetes
    version: v1.0.0
    additional: [kubeadm]
`)
		if err := runAdd(t, "kubectl", "-c", cfg, "--downloadURL", "https://dl.k8s.io/{{ .Version }}/kubectl"); err != nil {
			t.Fatal(err)
		}
		tool := readConfig(t, cfg).Tools["kubectl"]
		if tool.Github != "" || tool.DownloadURL == "" {
			t.Errorf("source must be switched to downloadURL, got %+v", tool)
		}
		if tool.Version != "v1.0.0" || len(tool.Additional) != 1 {
			t.Errorf("version and additional must be kept when not defined, got %+v", tool)
		}
	})

	t.Run("token file is not written to the config", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		path := filepath.Join(home, github.TokenFile)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("from-file"), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg := writeConfig(t, "tools: {}\n")
		if err := runAdd(t, "gh", "-c", cfg, "--github", "cli/cli"); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "from-file") || strings.Contains(string(b), "githubApiToken") {
			t.Errorf("token must not be saved in the config:\n%s", b)
		}
	})

	t.Run("source is required", func(t *testing.T) {
		cfg := writeConfig(t, "tools: {}\n")
		if err := runAdd(t, "x", "-c", cfg); err == nil {
			t.Fatal("expected error without source")
		}
	})

	t.Run("missing config", func(t *testing.T) {
		if err := runAdd(t, "x", "-c", filepath.Join(t.TempDir(), "missing.yaml"), "--github", "o/r"); err == nil {
			t.Fatal("expected error for missing config")
		}
	})
}
