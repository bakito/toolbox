package fetcher

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cavaliergopher/grab/v3"
	"github.com/go-resty/resty/v2"

	"github.com/bakito/toolbox/pkg/types"
)

// testBinary returns the running test binary, which is a valid executable for the current OS/arch.
func testBinary(t *testing.T) []byte {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Skipf("arch validation not supported on %s", runtime.GOOS)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func tarGz(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for name, content := range files {
		hdr := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type testServer struct {
	*httptest.Server

	files    map[string][]byte
	requests []string
}

func newTestServer(t *testing.T, files map[string][]byte) *testServer {
	t.Helper()
	ts := &testServer{files: files}
	ts.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts.requests = append(ts.requests, r.URL.Path)
		if b, ok := ts.files[r.URL.Path]; ok {
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(ts.Close)
	return ts
}

func newTestFetcher() *fetcher {
	return &fetcher{grabClient: grab.NewClient()}
}

func TestFetchTool(t *testing.T) {
	bin := testBinary(t)
	ts := newTestServer(t, map[string][]byte{
		"/plain/mytool": bin,
		"/archive/mytool_linux.tar.gz": tarGz(
			t,
			map[string][]byte{"dist/" + binaryName("mytool"): bin, "README.md": []byte("readme")},
		),
		"/additional/bundle.tar.gz":    tarGz(t, map[string][]byte{binaryName("mytool"): bin, binaryName("helper"): bin}),
		"/missing-binary/other.tar.gz": tarGz(t, map[string][]byte{"other": bin}),
		"/not-a-binary/mytool":         []byte("#!/bin/sh\necho hello\n"),
	})

	tests := []struct {
		name        string
		path        string
		tool        *types.Tool
		wantFiles   []string
		wantErr     bool
		wantInvalid bool
	}{
		{name: "plain binary", path: "/plain/mytool", tool: &types.Tool{Name: "mytool"}, wantFiles: []string{"mytool"}},
		{
			name:      "plain binary with query",
			path:      "/plain/mytool?token=secret",
			tool:      &types.Tool{Name: "mytool"},
			wantFiles: []string{"mytool"},
		},
		{
			name:      "binary in nested archive dir",
			path:      "/archive/mytool_linux.tar.gz",
			tool:      &types.Tool{Name: "mytool"},
			wantFiles: []string{"mytool"},
		},
		{
			name: "archive with additional tool", path: "/additional/bundle.tar.gz",
			tool:      &types.Tool{Name: "mytool", Additional: []string{"helper"}},
			wantFiles: []string{"mytool", "helper"},
		},
		{name: "binary not in archive", path: "/missing-binary/other.tar.gz", tool: &types.Tool{Name: "mytool"}, wantErr: true},
		{name: "download fails", path: "/does/not/exist", tool: &types.Tool{Name: "mytool"}, wantErr: true},
		{
			name:        "not a binary",
			path:        "/not-a-binary/mytool",
			tool:        &types.Tool{Name: "mytool"},
			wantErr:     true,
			wantInvalid: true,
		},
		{
			name:      "successful check",
			path:      "/plain/mytool",
			tool:      &types.Tool{Name: "mytool", Check: "-test.run=^$"},
			wantFiles: []string{"mytool"},
		},
		{
			name: "failing check", path: "/plain/mytool",
			tool:    &types.Tool{Name: "mytool", Check: "-test.run=^$ -no-such-flag"},
			wantErr: true, wantInvalid: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := t.TempDir()
			err := newTestFetcher().fetchTool(tt.tool, tt.tool.Name, ts.URL+tt.path, t.TempDir(), target)
			if (err != nil) != tt.wantErr {
				t.Fatalf("fetchTool() error = %v, wantErr %v", err, tt.wantErr)
			}
			if _, isValidation := errors.AsType[*validationError](err); isValidation != tt.wantInvalid {
				t.Errorf("validation error = %v, want %v (%v)", isValidation, tt.wantInvalid, err)
			}
			for _, f := range tt.wantFiles {
				got, err := os.ReadFile(filepath.Join(target, binaryName(f)))
				if err != nil {
					t.Fatalf("expected %s in target: %v", f, err)
				}
				if !bytes.Equal(got, bin) {
					t.Errorf("%s content differs from the served binary", f)
				}
				if runtime.GOOS != "windows" {
					fi, _ := os.Stat(filepath.Join(target, f))
					if fi.Mode().Perm()&0o100 == 0 {
						t.Errorf("%s must be executable, mode %v", f, fi.Mode())
					}
				}
			}
		})
	}
}

func TestDownloadFromURL(t *testing.T) {
	bin := testBinary(t)
	ts := newTestServer(t, map[string][]byte{
		"/version.txt":        []byte("v1.2.3\n"),
		"/empty.txt":          []byte("  \n"),
		"/v1.2.3/mytool":      bin,
		"/1.2.3/mytool-plain": bin,
	})
	client := resty.New()

	t.Run("version from url is trimmed", func(t *testing.T) {
		target := t.TempDir()
		tool := &types.Tool{Name: "mytool", Version: ts.URL + "/version.txt", DownloadURL: ts.URL + "/{{ .Version }}/mytool"}
		if err := newTestFetcher().downloadFromURL(client, &types.Toolbox{Target: target}, map[string]string{}, t.TempDir(), tool); err != nil {
			t.Fatal(err)
		}
		if tool.Version != "v1.2.3" {
			t.Errorf("version = %q, want %q", tool.Version, "v1.2.3")
		}
		if _, err := os.Stat(filepath.Join(target, binaryName("mytool"))); err != nil {
			t.Errorf("tool not downloaded: %v", err)
		}
	})

	t.Run("VersionNum template", func(t *testing.T) {
		target := t.TempDir()
		tool := &types.Tool{Name: "mytool-plain", Version: "v1.2.3", DownloadURL: ts.URL + "/{{ .VersionNum }}/mytool-plain"}
		if err := newTestFetcher().downloadFromURL(client, &types.Toolbox{Target: target}, map[string]string{}, t.TempDir(), tool); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("already latest version", func(t *testing.T) {
		before := len(ts.requests)
		tool := &types.Tool{Name: "mytool", Version: ts.URL + "/version.txt", DownloadURL: ts.URL + "/{{ .Version }}/mytool"}
		ver := map[string]string{"mytool": "v1.2.3"}
		if err := newTestFetcher().downloadFromURL(client, &types.Toolbox{Target: t.TempDir()}, ver, t.TempDir(), tool); err != nil {
			t.Fatal(err)
		}
		if got := ts.requests[before:]; len(got) != 1 || got[0] != "/version.txt" {
			t.Errorf("expected only the version to be requested, got %v", got)
		}
	})

	t.Run("version url not found", func(t *testing.T) {
		tool := &types.Tool{Name: "mytool", Version: ts.URL + "/missing.txt", DownloadURL: ts.URL + "/{{ .Version }}/mytool"}
		err := newTestFetcher().downloadFromURL(client, &types.Toolbox{Target: t.TempDir()}, map[string]string{}, t.TempDir(), tool)
		if err == nil || !strings.Contains(err.Error(), "404") {
			t.Fatalf("expected 404 error, got %v", err)
		}
	})

	t.Run("empty version", func(t *testing.T) {
		tool := &types.Tool{Name: "mytool", Version: ts.URL + "/empty.txt", DownloadURL: ts.URL + "/{{ .Version }}/mytool"}
		if err := newTestFetcher().downloadFromURL(client, &types.Toolbox{Target: t.TempDir()}, map[string]string{}, t.TempDir(), tool); err == nil {
			t.Fatal("expected error for empty version")
		}
	})

	t.Run("invalid template", func(t *testing.T) {
		tool := &types.Tool{Name: "mytool", Version: "v1.2.3", DownloadURL: ts.URL + "/{{ .Nope }}/mytool"}
		if err := newTestFetcher().downloadFromURL(client, &types.Toolbox{Target: t.TempDir()}, map[string]string{}, t.TempDir(), tool); err == nil {
			t.Fatal("expected error for invalid template")
		}
	})
}

func TestHandleTool_DownloadURL(t *testing.T) {
	bin := testBinary(t)
	ts := newTestServer(t, map[string][]byte{"/v2.0.0/mytool": bin, "/v1.0.0/mytool": bin})
	client := resty.New()

	tests := []struct {
		name         string
		version      string
		current      string
		wantDownload bool
	}{
		{name: "new version", version: "v2.0.0", current: "v1.0.0", wantDownload: true},
		{name: "not installed", version: "v1.0.0", current: "", wantDownload: true},
		{name: "same version", version: "v1.0.0", current: "v1.0.0", wantDownload: false},
		{name: "newer version installed", version: "v1.0.0", current: "v2.0.0", wantDownload: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := len(ts.requests)
			target := t.TempDir()
			tool := &types.Tool{Name: "mytool", Version: tt.version, DownloadURL: ts.URL + "/{{ .Version }}/mytool"}
			ver := map[string]string{"mytool": tt.current}
			if err := newTestFetcher().handleTool(client, ver, t.TempDir(), &types.Toolbox{Target: target}, tool); err != nil {
				t.Fatal(err)
			}
			downloaded := len(ts.requests) > before
			if downloaded != tt.wantDownload {
				t.Errorf("downloaded = %v, want %v", downloaded, tt.wantDownload)
			}
		})
	}
}

func TestMoveToTarget_RenamesRunningExecutable(t *testing.T) {
	bin := testBinary(t)
	target := t.TempDir()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, binaryName("toolbox")), bin, 0o600); err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(target, binaryName("toolbox"))
	if err := os.WriteFile(current, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(current)
	if err != nil {
		t.Fatal(err)
	}

	f := newTestFetcher()
	f.executablePath = abs
	if err := f.moveToTarget(&types.Tool{Name: "toolbox"}, "toolbox", target, dir, "toolbox", false); err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(filepath.Join(target, oldExecutablePrefix+binaryName("toolbox")))
	if err != nil || string(old) != "old" {
		t.Errorf("running executable must be renamed: %q, %v", old, err)
	}
	if got, _ := os.ReadFile(current); !bytes.Equal(got, bin) {
		t.Error("new executable must be in place")
	}
}
