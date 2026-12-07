package github

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTokenFilePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path, err := TokenFilePath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".config", "toolbox", "github-token"); path != want {
		t.Errorf("got %q, want %q", path, want)
	}
}

func TestReadTokenFile(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		if got, err := ReadTokenFile(filepath.Join(t.TempDir(), "missing")); err != nil || got != "" {
			t.Errorf("got %q, %v", got, err)
		}
	})

	for name, tc := range map[string]struct{ content, want string }{
		"blank":   {" \n", ""},
		"trimmed": {" from-file\r\n", "from-file"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "github-token")
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if got, err := ReadTokenFile(path); err != nil || got != tc.want {
				t.Errorf("got %q, %v, want %q", got, err, tc.want)
			}
		})
	}

	t.Run("unreadable", func(t *testing.T) {
		if _, err := ReadTokenFile(t.TempDir()); err == nil || !strings.Contains(err.Error(), "github token file") {
			t.Errorf("expected token file error, got %v", err)
		}
	})
}

func TestReadTokenFile_Permissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no unix file permissions on windows")
	}
	path := filepath.Join(t.TempDir(), "github-token")
	if err := os.WriteFile(path, []byte("from-file"), 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	out := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(out) })

	for mode, warn := range map[os.FileMode]bool{0o600: false, 0o400: false, 0o640: true, 0o604: true} {
		buf.Reset()
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadTokenFile(path); err != nil || got != "from-file" {
			t.Errorf("mode %o: got %q, %v", mode, got, err)
		}
		if got := strings.Contains(buf.String(), "chmod 600"); got != warn {
			t.Errorf("mode %o: warning = %v, want %v", mode, got, warn)
		}
		if strings.Contains(buf.String(), "from-file") {
			t.Errorf("mode %o: token must not be logged", mode)
		}
	}
}
