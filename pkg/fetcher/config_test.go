package fetcher

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bakito/toolbox/pkg/github"
	"github.com/bakito/toolbox/pkg/types"
)

func TestReadToolbox_GithubAPIToken(t *testing.T) {
	content := `
githubApiToken: my-secret-token
tools:
  gh:
    github: cli/cli
`
	tmpDir := t.TempDir()
	cfgFile := filepath.Join(tmpDir, ".toolbox.yaml")
	err := os.WriteFile(cfgFile, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	tb, _, err := ReadToolbox(cfgFile)
	if err != nil {
		t.Fatalf("ReadToolbox() error = %v", err)
	}

	if tb.GithubAPIToken != "my-secret-token" {
		t.Errorf("expected GithubAPIToken to be 'my-secret-token', got %q", tb.GithubAPIToken)
	}
}

func TestResolveGithubToken(t *testing.T) {
	for name, tc := range map[string]struct {
		file, config, want string
		warn               bool
	}{
		"none":        {},
		"file only":   {file: "from-file\n", want: "from-file"},
		"config only": {config: "from-config", want: "from-config", warn: true},
		"file wins":   {file: "from-file", config: "from-config", want: "from-file", warn: true},
		"blank file":  {file: "\n", config: "from-config", want: "from-config", warn: true},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			if tc.file != "" {
				path := filepath.Join(home, github.TokenFile)
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var buf bytes.Buffer
			out := log.Writer()
			log.SetOutput(&buf)
			t.Cleanup(func() { log.SetOutput(out) })

			got, err := resolveGithubToken(&types.Toolbox{GithubAPIToken: tc.config})
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			if warned := strings.Contains(buf.String(), "deprecated"); warned != tc.warn {
				t.Errorf("deprecation warning = %v, want %v", warned, tc.warn)
			}
		})
	}

	t.Run("without home dir", func(t *testing.T) {
		t.Setenv("HOME", "")
		t.Setenv("USERPROFILE", "")
		got, err := resolveGithubToken(&types.Toolbox{GithubAPIToken: "from-config"})
		if err != nil || got != "from-config" {
			t.Errorf("got %q, %v", got, err)
		}
	})
}
