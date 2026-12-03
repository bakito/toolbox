package extract

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestSanitizeArchivePath(t *testing.T) {
	target := filepath.Join(t.TempDir(), "tool")
	tests := []struct {
		name    string
		entry   string
		want    string
		wantErr bool
	}{
		{name: "plain file", entry: "tool", want: filepath.Join(target, "tool")},
		{name: "nested file", entry: "bin/tool", want: filepath.Join(target, "bin", "tool")},
		{name: "dot segments inside target", entry: "bin/../tool", want: filepath.Join(target, "tool")},
		{name: "absolute entry is placed below target", entry: "/etc/passwd", want: filepath.Join(target, "etc", "passwd")},
		{name: "parent dir", entry: "../evil", wantErr: true},
		{name: "sibling dir sharing the target prefix", entry: "../tool2/evil", wantErr: true},
		{name: "deep traversal", entry: "a/../../../evil", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := sanitizeArchivePath(target, tt.entry)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("sanitizeArchivePath(%q) = %q, want error", tt.entry, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("sanitizeArchivePath(%q) unexpected error: %v", tt.entry, err)
			}
			if got != tt.want {
				t.Errorf("sanitizeArchivePath(%q) = %q, want %q", tt.entry, got, tt.want)
			}
		})
	}
}

func TestFile_RejectsTraversal(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "tool")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("tar.gz", func(t *testing.T) {
		archive := filepath.Join(base, "evil.tar.gz")
		writeTarGz(t, archive, "../tool2/evil")
		if _, err := File(archive, target); err == nil {
			t.Fatal("expected error for traversing tar.gz entry")
		}
		assertNotExists(t, filepath.Join(base, "tool2", "evil"))
	})

	t.Run("zip", func(t *testing.T) {
		archive := filepath.Join(base, "evil.zip")
		writeZip(t, archive, "../tool2/evil")
		if _, err := File(archive, target); err == nil {
			t.Fatal("expected error for traversing zip entry")
		}
		assertNotExists(t, filepath.Join(base, "tool2", "evil"))
	})
}

func TestFile_SkipsNonRegularTarEntries(t *testing.T) {
	base := t.TempDir()
	archive := filepath.Join(base, "link.tar.gz")

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	if err := tw.WriteHeader(&tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}); err != nil {
		t.Fatal(err)
	}
	closeAll(t, tw, gw)
	if err := os.WriteFile(archive, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	ok, err := File(archive, base)
	if err != nil || !ok {
		t.Fatalf("File() = %v, %v", ok, err)
	}
	assertNotExists(t, filepath.Join(base, "link"))
}

func TestFile_InvalidArchives(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"broken.tar.gz", "broken.zip", "broken.tar.xz"} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(base, name)
			if err := os.WriteFile(p, []byte("not an archive"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := File(p, base); err == nil {
				t.Errorf("expected error for %s", name)
			}
		})
	}
	t.Run("missing file", func(t *testing.T) {
		if _, err := File(filepath.Join(base, "missing.tgz"), base); err == nil {
			t.Error("expected error for missing file")
		}
	})
}

func writeTarGz(t *testing.T, path, entry string) {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	content := []byte("evil")
	hdr := &tar.Header{Name: entry, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	closeAll(t, tw, gw)
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeZip(t *testing.T, path, entry string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(entry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("evil")); err != nil {
		t.Fatal(err)
	}
	closeAll(t, zw)
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func closeAll(t *testing.T, closers ...interface{ Close() error }) {
	t.Helper()
	for _, c := range closers {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func assertNotExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err == nil {
		t.Fatalf("%s must not have been written", path)
	}
}
