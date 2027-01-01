package update

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvzantvoort/tmux-project/version"
)

// serveRelease points releasesURL at a test server answering with status
// and body for the duration of the test.
func serveRelease(t *testing.T, status int, body string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept"); got != "application/vnd.github+json" {
			t.Errorf("Accept header = %q", got)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	orig := releasesURL
	releasesURL = srv.URL
	t.Cleanup(func() { releasesURL = orig })
}

func setVersion(t *testing.T, v string) {
	t.Helper()
	orig := version.Version
	version.Version = v
	t.Cleanup(func() { version.Version = orig })
}

const releaseJSON = `[{
  "tag_name": "tmux-project-1.2.3",
  "name": "1.2.3",
  "assets": [
    {"name": "tmux-project.linux.amd64.tar.gz", "browser_download_url": "https://example.invalid/a"},
    {"name": "tmux-project.linux.amd64.tar.gz.sha256", "browser_download_url": "https://example.invalid/a.sha256"}
  ]
}]`

func TestGetLatestRelease(t *testing.T) {
	serveRelease(t, http.StatusOK, releaseJSON)

	release, err := getLatestRelease()
	if err != nil {
		t.Fatalf("getLatestRelease: %v", err)
	}
	if release.TagName != "tmux-project-1.2.3" {
		t.Errorf("TagName = %q", release.TagName)
	}
	if len(release.Assets) != 2 || release.Assets[0].BrowserDownloadURL != "https://example.invalid/a" {
		t.Errorf("Assets = %+v", release.Assets)
	}
}

func TestGetLatestRelease_Errors(t *testing.T) {
	t.Run("http status", func(t *testing.T) {
		serveRelease(t, http.StatusForbidden, `{"message":"rate limited"}`)
		_, err := getLatestRelease()
		if err == nil || !strings.Contains(err.Error(), "403") {
			t.Errorf("error = %v, want status 403", err)
		}
	})
	t.Run("bad json", func(t *testing.T) {
		serveRelease(t, http.StatusOK, `{not json`)
		if _, err := getLatestRelease(); err == nil {
			t.Error("expected parse error")
		}
	})
	t.Run("unreachable", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		url := srv.URL
		srv.Close()
		orig := releasesURL
		releasesURL = url
		t.Cleanup(func() { releasesURL = orig })
		if _, err := getLatestRelease(); err == nil {
			t.Error("expected connection error")
		}
	})
}

func TestExecute_NoInstall(t *testing.T) {
	serveRelease(t, http.StatusOK, releaseJSON)

	t.Run("already latest", func(t *testing.T) {
		setVersion(t, "1.2.3")
		if err := Execute(false); err != nil {
			t.Errorf("Execute = %v, want nil", err)
		}
	})
	t.Run("newer than release", func(t *testing.T) {
		setVersion(t, "v2.0.0")
		if err := Execute(false); err != nil {
			t.Errorf("Execute = %v, want nil", err)
		}
	})
	t.Run("development build", func(t *testing.T) {
		setVersion(t, "dev")
		err := Execute(false)
		if err == nil || !strings.Contains(err.Error(), "--force") {
			t.Errorf("Execute = %v, want hint to use --force", err)
		}
	})
}

func TestExecute_FetchError(t *testing.T) {
	serveRelease(t, http.StatusInternalServerError, "")
	if err := Execute(false); err == nil {
		t.Error("expected error when the release cannot be fetched")
	}
}

func TestExecute_NoRelease(t *testing.T) {
	serveRelease(t, http.StatusOK, `[{"tag_name": "nightly"}, {"tag_name": "tmux-project-2.0.0"}]`)
	setVersion(t, "1.0.0")
	if err := Execute(false); err == nil || !strings.Contains(err.Error(), "no 1.x release") {
		t.Errorf("Execute = %v, want no 1.x release", err)
	}
}

func TestGetLatestRelease_StaysOnMajor(t *testing.T) {
	serveRelease(t, http.StatusOK, `[
		{"tag_name": "tmux-project-2.1.0"},
		{"tag_name": "tmux-project-1.4.0", "draft": true},
		{"tag_name": "tmux-project-1.3.0", "prerelease": true},
		{"tag_name": "tmux-project-1.0.2"},
		{"tag_name": "tmux-project-10.0.0"},
		{"tag_name": "tmux-project-1.0.10"},
		{"tag_name": "tmux-project-1.0.9"},
		{"tag_name": "tmux-project-0.21.0"}]`)
	release, err := getLatestRelease()
	if err != nil {
		t.Fatal(err)
	}
	if release.TagName != "tmux-project-1.0.10" {
		t.Errorf("TagName = %q, want the highest 1.x", release.TagName)
	}
}

// the 1.x releases can be preceded by many newer ones
func TestGetLatestRelease_Pages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "1" {
			page := strings.Repeat(`{"tag_name": "tmux-project-2.0.0"},`, releasesPerPage)
			_, _ = w.Write([]byte("[" + strings.TrimSuffix(page, ",") + "]"))
			return
		}
		_, _ = w.Write([]byte(`[{"tag_name": "tmux-project-1.0.1"}]`))
	}))
	t.Cleanup(srv.Close)
	orig := releasesURL
	releasesURL = srv.URL
	t.Cleanup(func() { releasesURL = orig })

	release, err := getLatestRelease()
	if err != nil {
		t.Fatal(err)
	}
	if release.TagName != "tmux-project-1.0.1" {
		t.Errorf("TagName = %q", release.TagName)
	}
}

func TestResolvePath(t *testing.T) {
	got, err := ResolvePath("some/rel/path")
	if err != nil {
		t.Fatalf("ResolvePath: %v", err)
	}
	if !filepath.IsAbs(got) || !strings.HasSuffix(got, filepath.Join("some", "rel", "path")) {
		t.Errorf("ResolvePath = %q", got)
	}
}

func TestThisExecutablePath(t *testing.T) {
	got, err := ThisExecutablePath()
	if err != nil {
		t.Fatalf("ThisExecutablePath: %v", err)
	}
	if !filepath.IsAbs(got) {
		t.Errorf("path %q is not absolute", got)
	}
}
