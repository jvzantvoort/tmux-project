package gui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jvzantvoort/tmux-project/config"
	"github.com/jvzantvoort/tmux-project/internal/testenv"
	"github.com/jvzantvoort/tmux-project/project"
	"github.com/jvzantvoort/tmux-project/projecttype"
)

func TestMain(m *testing.M) { os.Exit(testenv.IsolateHome(m)) }

// setupType creates project type name from the embedded templates.
func setupType(t *testing.T, name string) {
	t.Helper()
	ptc := projecttype.ProjectTypeConfig{
		ProjectType:    name,
		ProjectTypeDir: filepath.Join(config.ConfigDir(), name),
	}
	if err := ptc.Setup(); err != nil {
		t.Fatalf("setting up project type %s: %v", name, err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(ptc.ProjectTypeDir) })
}

// createProject creates project name of type projtype and removes it
// when the test ends.
func createProject(t *testing.T, name, projtype, description string) {
	t.Helper()
	if err := CreateProject(name, projtype, description); err != nil {
		t.Fatalf("CreateProject(%s): %v", name, err)
	}
	t.Cleanup(func() {
		proj := project.NewProject(name)
		if err := proj.Open(); err == nil {
			_ = proj.Remove()
		}
	})
}

func TestProjectTypes(t *testing.T) {
	setupType(t, "guitype")
	types, err := ProjectTypes()
	if err != nil {
		t.Fatalf("ProjectTypes: %v", err)
	}
	if !slices.Contains(types, "guitype") {
		t.Errorf("ProjectTypes = %v, want guitype in it", types)
	}
}

func TestCreateProject(t *testing.T) {
	setupType(t, "createtype")
	createProject(t, "guicreate", "createtype", "  made in the gui  ")

	proj := project.NewProject("guicreate")
	if err := proj.Open(); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if proj.Description != "made in the gui" {
		t.Errorf("Description = %q", proj.Description)
	}
	if proj.ProjectType != "createtype" {
		t.Errorf("ProjectType = %q", proj.ProjectType)
	}
	if info, err := os.Stat(proj.Directory); err != nil || !info.IsDir() {
		t.Errorf("project directory %s not created: %v", proj.Directory, err)
	}
}

func TestCreateProject_Invalid(t *testing.T) {
	setupType(t, "invalidtype")
	tests := map[string]struct{ name, projtype string }{
		"empty name":   {"", "invalidtype"},
		"session name": {"bad:name", "invalidtype"},
		"no type":      {"guinotype", ""},
		"unknown type": {"guiunknown", "no-such-type"},
	}
	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			if err := CreateProject(tt.name, tt.projtype, ""); err == nil {
				t.Errorf("CreateProject(%q, %q) succeeded", tt.name, tt.projtype)
			}
		})
	}
}

func TestLoadProjectsAndUpdate(t *testing.T) {
	setupType(t, "updatetype")
	createProject(t, "guiupdate-b", "updatetype", "")
	createProject(t, "guiupdate-a", "updatetype", "")

	var names []string
	projects, err := LoadProjects()
	if err != nil {
		t.Fatalf("LoadProjects: %v", err)
	}
	for _, proj := range projects {
		names = append(names, proj.Name)
	}
	ia, ib := slices.Index(names, "guiupdate-a"), slices.Index(names, "guiupdate-b")
	if ia < 0 || ib < 0 || ia > ib {
		t.Errorf("LoadProjects names = %v, want both projects sorted", names)
	}

	if err := UpdateProject("guiupdate-a", " new text ", "in review"); err != nil {
		t.Fatalf("UpdateProject: %v", err)
	}
	proj := project.NewProject("guiupdate-a")
	if err := proj.Open(); err != nil {
		t.Fatal(err)
	}
	if proj.Description != "new text" || proj.Status != "in review" {
		t.Errorf("stored description %q status %q", proj.Description, proj.Status)
	}

	if err := UpdateProject("no-such-project", "", ""); err == nil {
		t.Error("UpdateProject of a missing project succeeded")
	}
}

func TestArchiveProject(t *testing.T) {
	setupType(t, "archivetype")
	createProject(t, "guiarchive", "archivetype", "")

	def, err := DefaultArchiveName("guiarchive")
	if err != nil {
		t.Fatalf("DefaultArchiveName: %v", err)
	}
	if want := filepath.Join(config.Home(), "archivetype", "guiarchive.tar.gz"); def != want {
		t.Errorf("DefaultArchiveName = %q, want %q", def, want)
	}

	t.Run("explicit name keeps status", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "explicit.tar.gz")
		got, err := ArchiveProject("guiarchive", out, false, false)
		if err != nil {
			t.Fatalf("ArchiveProject: %v", err)
		}
		if got != out {
			t.Errorf("archive = %q, want %q", got, out)
		}
		if info, err := os.Stat(out); err != nil || info.Size() == 0 {
			t.Errorf("archive not written: %v", err)
		}
		proj := project.NewProject("guiarchive")
		if err := proj.Open(); err != nil {
			t.Fatal(err)
		}
		if proj.Status == project.StatusArchived {
			t.Error("status changed without markArchived")
		}
	})

	t.Run("default name and mark archived", func(t *testing.T) {
		got, err := ArchiveProject("guiarchive", "", true, false)
		if err != nil {
			t.Fatalf("ArchiveProject: %v", err)
		}
		t.Cleanup(func() { _ = os.Remove(got) })
		if got != def {
			t.Errorf("archive = %q, want %q", got, def)
		}
		if _, err := os.Stat(got); err != nil {
			t.Errorf("archive not written: %v", err)
		}
		proj := project.NewProject("guiarchive")
		if err := proj.Open(); err != nil {
			t.Fatal(err)
		}
		if proj.Status != project.StatusArchived {
			t.Errorf("Status = %q, want archived", proj.Status)
		}
	})

	t.Run("missing project", func(t *testing.T) {
		if _, err := ArchiveProject("no-such-project", "", false, false); err == nil {
			t.Error("ArchiveProject of a missing project succeeded")
		}
	})
}

func TestArchiveProject_Existing(t *testing.T) {
	setupType(t, "existtype")
	createProject(t, "guiexist", "existtype", "")

	out := filepath.Join(t.TempDir(), "guiexist.tar.gz")
	if err := os.WriteFile(out, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := ArchiveProject("guiexist", out, true, false)
	if !errors.Is(err, ErrArchiveExists) || got != out {
		t.Fatalf("ArchiveProject = %q, %v; want %q, ErrArchiveExists", got, err, out)
	}
	if data, _ := os.ReadFile(out); string(data) != "keep me" {
		t.Error("existing file was changed without overwrite")
	}
	proj := project.NewProject("guiexist")
	if err := proj.Open(); err != nil {
		t.Fatal(err)
	}
	if proj.Status == project.StatusArchived {
		t.Error("status set although nothing was archived")
	}

	if _, err := ArchiveProject("guiexist", out, false, true); err != nil {
		t.Fatalf("ArchiveProject with overwrite: %v", err)
	}
	if data, _ := os.ReadFile(out); string(data) == "keep me" {
		t.Error("overwrite did not replace the file")
	}
}

func TestArchiveProject_Template(t *testing.T) {
	setupType(t, "templtype")
	createProject(t, "guitempl", "templtype", "")
	dir := t.TempDir()

	got, err := ArchiveProject("guitempl", filepath.Join(dir, "{{.Name}}-backup.tar.gz"), false, false)
	if err != nil {
		t.Fatalf("ArchiveProject: %v", err)
	}
	if want := filepath.Join(dir, "guitempl-backup.tar.gz"); got != want {
		t.Errorf("archive = %q, want %q", got, want)
	}

	// a bad template is an error, not the end of the program
	for _, bad := range []string{"{{x}}.tar.gz", "{{", "{{.NoSuchField}}.tar.gz"} {
		if _, err := ArchiveProject("guitempl", filepath.Join(dir, bad), false, false); err == nil {
			t.Errorf("ArchiveProject(%q) succeeded", bad)
		}
	}
}

func TestLoadProjects_Unreadable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(home, ".tmux.d"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	projects, err := LoadProjects()
	if err == nil {
		t.Error("LoadProjects succeeded on an unreadable session directory")
	}
	if projects == nil {
		t.Error("LoadProjects returned a nil list")
	}
}
