package archive

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// readArchive returns the entries of a tar.gz file: regular files map to
// their content, symlinks to "->target".
func readArchive(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path) // #nosec G304 - test path
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer func() { _ = f.Close() }()

	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	tr := tar.NewReader(gz)

	entries := map[string]string{}
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("tar next: %v", err)
		}
		switch hdr.Typeflag {
		case tar.TypeSymlink:
			entries[hdr.Name] = "->" + hdr.Linkname
		case tar.TypeDir:
			entries[hdr.Name] = "dir"
		case tar.TypeReg:
			data, err := io.ReadAll(tr)
			if err != nil {
				t.Fatalf("read %s: %v", hdr.Name, err)
			}
			entries[hdr.Name] = string(data)
		default:
			t.Errorf("unexpected entry type %v for %s", hdr.Typeflag, hdr.Name)
		}
	}
	return entries
}

func TestNewTarArchive(t *testing.T) {
	ta := NewTarArchive("out.tar.gz")
	if ta.OutputFile != "out.tar.gz" {
		t.Errorf("OutputFile = %q", ta.OutputFile)
	}
	if ta.Links == nil {
		t.Fatal("Links map not initialised")
	}
	ta.AddFile("a")
	ta.AddSymlink("l", "a")
	if len(ta.Targets) != 1 || ta.Targets[0] != "a" {
		t.Errorf("Targets = %v", ta.Targets)
	}
	if ta.Links["l"] != "a" {
		t.Errorf("Links = %v", ta.Links)
	}
}

func TestCreateArchive_RoundTrip(t *testing.T) {
	src := t.TempDir()
	file1 := filepath.Join(src, "one.txt")
	file2 := filepath.Join(src, "sub", "two.txt")
	if err := os.MkdirAll(filepath.Dir(file2), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file1, []byte("first"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file2, []byte("second"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(src, "link.txt")
	if err := os.Symlink(file1, link); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "out.tar.gz")
	ta := NewTarArchive(out)
	if err := ta.AddFiles([]string{src}); err != nil {
		t.Fatalf("AddFiles: %v", err)
	}
	if err := ta.CreateArchive(); err != nil {
		t.Fatalf("CreateArchive: %v", err)
	}

	got := readArchive(t, out)
	want := map[string]string{
		entryName(file1): "first",
		entryName(file2): "second",
		entryName(link):  "->" + file1,
	}
	if len(got) != len(want) {
		t.Errorf("archive has %d entries, want %d: %v", len(got), len(want), got)
	}
	for name, content := range want {
		if got[name] != content {
			t.Errorf("entry %q = %q, want %q", name, got[name], content)
		}
	}
	for name := range got {
		if filepath.IsAbs(name) {
			t.Errorf("entry %q is absolute", name)
		}
	}
}

// A git repository without its empty directories, such as refs after a
// git gc, is not recognised as a repository.
func TestCreateArchive_EmptyDirectories(t *testing.T) {
	src := t.TempDir()
	empty := filepath.Join(src, ".git", "refs", "heads")
	if err := os.MkdirAll(empty, 0o750); err != nil {
		t.Fatal(err)
	}
	head := filepath.Join(src, ".git", "HEAD")
	if err := os.WriteFile(head, []byte("ref"), 0o600); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "out.tar.gz")
	ta := NewTarArchive(out)
	if err := ta.AddFiles([]string{src}); err != nil {
		t.Fatalf("AddFiles: %v", err)
	}
	if err := ta.CreateArchive(); err != nil {
		t.Fatalf("CreateArchive: %v", err)
	}

	got := readArchive(t, out)
	want := map[string]string{entryName(empty) + "/": "dir", entryName(head): "ref"}
	if !maps.Equal(got, want) {
		t.Errorf("archive = %v, want %v", got, want)
	}
}

func TestCreateArchive_MissingFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.tar.gz")
	ta := NewTarArchive(out)
	ta.AddFile(filepath.Join(t.TempDir(), "does-not-exist"))
	if err := ta.CreateArchive(); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestAddFiles_Missing(t *testing.T) {
	ta := NewTarArchive("unused.tar.gz")
	if err := ta.AddFiles([]string{filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatal("expected error for a missing path")
	}
}

func TestCreateArchive_BadOutput(t *testing.T) {
	ta := NewTarArchive(filepath.Join(t.TempDir(), "no", "such", "dir", "out.tar.gz"))
	if err := ta.CreateArchive(); err == nil {
		t.Fatal("expected error for unwritable output path")
	}
}

// fullDisk fails once more than free bytes are written
type fullDisk struct{ free int }

func (d *fullDisk) Write(p []byte) (int, error) {
	if len(p) > d.free {
		return 0, syscall.ENOSPC
	}
	d.free -= len(p)
	return len(p), nil
}

// The content is small enough to stay buffered until the writers are closed:
// only the gzip header is written before that.
func TestWrite_FailsOnClose(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	ta := NewTarArchive("unused.tar.gz")
	ta.AddFile(file)

	gzipHeader := 10
	tarWriter := tar.NewWriter(gzip.NewWriter(&fullDisk{free: gzipHeader}))
	if err := ta.addEntries(tarWriter); err != nil {
		t.Fatalf("addEntries = %v, should only fail on close", err)
	}
	if err := ta.write(&fullDisk{free: gzipHeader}); !errors.Is(err, syscall.ENOSPC) {
		t.Errorf("write = %v, want %v", err, syscall.ENOSPC)
	}
}
