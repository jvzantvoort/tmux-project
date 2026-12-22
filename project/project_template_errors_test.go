package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvzantvoort/tmux-project/config"
)

// The tests below would end the test binary if a bad template still
// reached utils.ErrorExit.

func TestParseTemplate(t *testing.T) {
	proj := Project{Name: "demo"}
	if got, err := proj.ParseTemplate("x-{{.Name}}"); err != nil || got != "x-demo" {
		t.Errorf("ParseTemplate = %q, %v", got, err)
	}
	for _, bad := range []string{"{{", "{{.NoSuchField}}", "{{x}}"} {
		if _, err := proj.ParseTemplate(bad); err == nil {
			t.Errorf("ParseTemplate(%q) succeeded", bad)
		}
	}
}

func TestArchivePath(t *testing.T) {
	proj := Project{Name: "demo"}

	got, err := proj.ArchivePath("/srv/{{.Name}}.tar.gz")
	if err != nil || got != "/srv/demo.tar.gz" {
		t.Errorf("ArchivePath = %q, %v", got, err)
	}
	got, err = proj.ArchivePath("~/{{.Name}}.tar.gz")
	if err != nil || got != filepath.Join(config.Home(), "demo.tar.gz") {
		t.Errorf("ArchivePath with ~ = %q, %v", got, err)
	}
	for _, bad := range []string{"", "  ", ".tar.gz", "/srv/{{x}}.tar.gz", "/srv/{{.Name"} {
		if _, err := proj.ArchivePath(bad); err == nil {
			t.Errorf("ArchivePath(%q) succeeded", bad)
		}
	}
}

func TestArchive_BadNameReturnsError(t *testing.T) {
	proj := Project{Name: "demo", Directory: t.TempDir()}
	if err := proj.Archive(filepath.Join(t.TempDir(), "{{x}}.tar.gz")); err == nil {
		t.Error("Archive with a bad template name succeeded")
	}
}

func TestRefreshStruct_BadDirectoryTemplate(t *testing.T) {
	saved := Project{Name: "badtemplate", Directory: "/srv/{{.Nope}}"}
	if err := saved.Save(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(saved.ProjectConfigFile()) })

	err := NewProject("badtemplate").RefreshStruct()
	if err == nil || !strings.Contains(err.Error(), "directory") {
		t.Errorf("RefreshStruct error = %v, want a directory template error", err)
	}
}

func TestProcessTarget_BadTemplates(t *testing.T) {
	proj := Project{Name: "demo"}
	dir := t.TempDir()
	tests := map[string]Target{
		"name":        {Name: "{{", Destination: filepath.Join(dir, "a"), Mode: "644"},
		"destination": {Name: "n", Destination: filepath.Join(dir, "{{.Nope}}"), Mode: "644"},
		"content":     {Name: "n", Destination: filepath.Join(dir, "b"), Mode: "644", Content: "{{"},
	}
	for label, target := range tests {
		t.Run(label, func(t *testing.T) {
			if err := proj.ProcessTarget(&target); err == nil {
				t.Errorf("ProcessTarget with a bad %s template succeeded", label)
			}
		})
	}
}

func TestProjectNames_Unreadable(t *testing.T) {
	// a file where the session directory should be
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(home, ".tmux.d"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ProjectNames(); err == nil {
		t.Error("ProjectNames succeeded on an unreadable session directory")
	}
}

func TestProjectNames_CreatesDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	names, err := ProjectNames()
	if err != nil || len(names) != 0 {
		t.Errorf("ProjectNames = %v, %v", names, err)
	}
	if info, err := os.Stat(filepath.Join(home, ".tmux.d")); err != nil || !info.IsDir() {
		t.Errorf("session directory not created: %v", err)
	}
}

func TestRunSetupActions_BadTemplate(t *testing.T) {
	dir := t.TempDir()
	proj := Project{
		Name:         "demo",
		Directory:    dir,
		SetupActions: []string{"{{.Nope}}", "touch {{.Name}}.done"},
	}
	err := proj.runSetupActions()
	if err == nil || !strings.Contains(err.Error(), "setup action") {
		t.Errorf("runSetupActions error = %v, want a setup action error", err)
	}
	// the good action still runs
	if _, err := os.Stat(filepath.Join(dir, "demo.done")); err != nil {
		t.Errorf("valid setup action did not run: %v", err)
	}
}
