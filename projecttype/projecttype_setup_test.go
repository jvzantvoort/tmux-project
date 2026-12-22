package projecttype

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvzantvoort/tmux-project/config"
)

// setupType creates a project type from the embedded templates below the
// (isolated) config directory and returns it.
func setupType(t *testing.T, name string) ProjectTypeConfig {
	t.Helper()
	ptc := ProjectTypeConfig{
		ProjectType:    name,
		ProjectTypeDir: filepath.Join(config.ConfigDir(), name),
	}
	if err := ptc.Setup(); err != nil {
		t.Fatalf("Setup(%s): %v", name, err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(ptc.ProjectTypeDir) })
	return ptc
}

func TestSetup_WritesTemplates(t *testing.T) {
	ptc := setupType(t, "setuptype")

	for _, name := range []string{"config.yml", "default.rc", "default.env", "default.chapters.yml"} {
		data, err := os.ReadFile(filepath.Join(ptc.ProjectTypeDir, name)) // #nosec G304 - test path
		if err != nil {
			t.Errorf("%s not written: %v", name, err)
			continue
		}
		if strings.Contains(string(data), "PROJECTTYPE") {
			t.Errorf("%s still contains the PROJECTTYPE placeholder", name)
		}
	}

	data, err := os.ReadFile(filepath.Join(ptc.ProjectTypeDir, "config.yml")) // #nosec G304 - test path
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "type: setuptype") {
		t.Errorf("config.yml does not name the project type:\n%s", data)
	}
}

func TestNew_AfterSetup(t *testing.T) {
	setupType(t, "newtype")

	ptc, err := New("newtype")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if ptc.ProjectType != "newtype" {
		t.Errorf("ProjectType = %q, want newtype", ptc.ProjectType)
	}
	if ptc.Root != "directory" {
		t.Errorf("Root = %q, want directory", ptc.Root)
	}
	if want := filepath.Join(config.ConfigDir(), "newtype", "config.yml"); ptc.ConfigFile != want {
		t.Errorf("ConfigFile = %q, want %q", ptc.ConfigFile, want)
	}
	if len(ptc.Targets) != 3 {
		t.Errorf("got %d targets, want 3: %+v", len(ptc.Targets), ptc.Targets)
	}
	if len(ptc.SetupActions) != 1 {
		t.Errorf("got %d setup actions, want 1", len(ptc.SetupActions))
	}

	content, err := ptc.Content("default.env")
	if err != nil {
		t.Errorf("Content(default.env): %v", err)
	}
	if len(content) == 0 {
		t.Error("default.env is empty")
	}
}

func TestNew_Errors(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr error
	}{
		{name: "empty name", input: "", wantErr: ErrProjectNameEmpty},
		{name: "unknown type", input: "no-such-type", wantErr: ErrProjectNotExists},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("New(%q) error = %v, want %v", tt.input, err, tt.wantErr)
			}
		})
	}

	if _, err := New("../escape"); err == nil {
		t.Error("New(../escape) should reject a path-like name")
	}
}

func TestSaveOpen_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	orig := ProjectTypeConfig{
		ProjectType:  "roundtrip",
		Description:  "a round trip",
		Directory:    "/srv/{{.Name}}",
		Pattern:      "^[a-z]+$",
		Root:         "https://example.invalid/repo.git",
		SetupActions: []string{"make"},
		Repos:        []Repo{{Url: "u", Destination: "d", Branch: "b"}},
		Targets:      []Target{{Name: "n", Destination: "d", Mode: "644"}},
		ConfigFile:   filepath.Join(dir, "config.yml"),
	}
	if err := orig.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got := ProjectTypeConfig{ConfigFile: orig.ConfigFile}
	if err := got.Open(); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got.ProjectType != orig.ProjectType || got.Description != orig.Description ||
		got.Directory != orig.Directory || got.Pattern != orig.Pattern || got.Root != orig.Root {
		t.Errorf("round trip mismatch:\n got  %+v\n want %+v", got, orig)
	}
	if len(got.Repos) != 1 || got.Repos[0] != orig.Repos[0] {
		t.Errorf("Repos = %+v", got.Repos)
	}
	if len(got.Targets) != 1 || got.Targets[0] != orig.Targets[0] {
		t.Errorf("Targets = %+v", got.Targets)
	}
	if len(got.SetupActions) != 1 || got.SetupActions[0] != "make" {
		t.Errorf("SetupActions = %v", got.SetupActions)
	}
}

func TestOpen_Missing(t *testing.T) {
	ptc := ProjectTypeConfig{ConfigFile: filepath.Join(t.TempDir(), "missing.yml")}
	if err := ptc.Open(); err == nil {
		t.Error("Open on a missing file should fail")
	}
}

func TestCopy_UnknownTemplate(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out")
	if err := (ProjectTypeConfig{}).Copy("no-such-template", dest); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	data, err := os.ReadFile(dest) // #nosec G304 - test path
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "undefined" {
		t.Errorf("content = %q, want %q", data, "undefined")
	}
}

func TestUpdateConfigFile_NoPlaceholder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(path, []byte("nothing to replace"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (ProjectTypeConfig{ProjectType: "x"}).UpdateConfigFile(path); err != nil {
		t.Fatalf("UpdateConfigFile: %v", err)
	}
	data, _ := os.ReadFile(path) // #nosec G304 - test path
	if string(data) != "nothing to replace" {
		t.Errorf("content changed: %q", data)
	}
}

func TestUpdateConfigFile_Missing(t *testing.T) {
	err := (ProjectTypeConfig{}).UpdateConfigFile(filepath.Join(t.TempDir(), "missing"))
	if err == nil {
		t.Error("expected error for missing file")
	}
}
