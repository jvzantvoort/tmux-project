package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jvzantvoort/tmux-project/version"
)

// release returns an archive as the release workflow builds it
func release(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for _, name := range []string{"tmux-project", "resume", "proj_info"} {
		if err := tw.WriteHeader(&tar.Header{Name: "./" + name, Mode: 0o755, Size: 3, Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte("new")); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestUpdater checks that the updater understands the tags and asset names
// of the tmux-project releases.
func TestUpdater(t *testing.T) {
	archive := release(t)
	asset := fmt.Sprintf("tmux-project.1.2.3.%s.%s.tar.gz", runtime.GOOS, runtime.GOARCH)

	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"tag_name": "tmux-project-1.2.3", "assets": [
			{"name": %[1]q, "browser_download_url": "%[2]s/archive"},
			{"name": "%[1]s.sha256", "browser_download_url": "%[2]s/sum"}]}`, asset, srv.URL)
	})
	mux.HandleFunc("/archive", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive) })
	mux.HandleFunc("/sum", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(archive), asset)
	})

	orig := version.Version
	t.Cleanup(func() { version.Version = orig })

	tests := []struct {
		current string
		force   bool
		want    string
		wantErr bool
	}{
		{current: "tmux-project-1.2.2", want: "new"},
		{current: "tmux-project-1.2.3", want: "old"},
		{current: "tmux-project-2.0.0", want: "old"},
		{current: "", want: "old", wantErr: true}, // development build
		{current: "", force: true, want: "new"},
	}
	for _, tt := range tests {
		version.Version = tt.current
		updater := newUpdater()
		updater.ReleaseURL = srv.URL + "/latest"
		updater.InstallDir = t.TempDir()
		binary := filepath.Join(updater.InstallDir, "tmux-project")
		if err := os.WriteFile(binary, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := updater.Execute(tt.force); (err != nil) != tt.wantErr {
			t.Errorf("%q: Execute(%v) = %v", tt.current, tt.force, err)
		}
		if got, _ := os.ReadFile(binary); string(got) != tt.want {
			t.Errorf("%q: installed %q, want %q", tt.current, got, tt.want)
		}
	}
}
