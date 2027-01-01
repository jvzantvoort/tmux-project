package project

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jvzantvoort/workspace"
)

func TestConvert(t *testing.T) {
	setupProjectType(t, "convtype")
	proj := NewProject("convproj")
	proj.Description = "text"
	if err := proj.InitializeProject("convtype", true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proj.Remove() })
	for _, args := range [][]string{{"init", "-q", "work/a"}, {"-C", "work/a", "remote", "add", "origin", "url-a"}, {"init", "-q", "local"}} {
		cmd := exec.Command("git", args...) // #nosec G204 - test arguments
		cmd.Dir = proj.Directory
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	// one that is there, and one that has not been cloned
	proj.Repos = []Repo{{Url: "other", Destination: "work/a"}, {Url: "url-b", Destination: "b", Branch: "dev"}}
	if err := proj.Save(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(proj.ProjectConfigFile())
	if err != nil {
		t.Fatal(err)
	}

	plan, err := PlanConversion(t.Context(), "convproj")
	if err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(proj.Directory, workspace.MetaDirName)) {
		t.Fatal("planning changed the project")
	}
	want := []workspace.Repo{{Path: "work/a", URL: "url-a"}, {Path: "b", URL: "url-b", Branch: "dev"}}
	if len(plan.Repos) != 2 || plan.Repos[0] != want[0] || plan.Repos[1] != want[1] {
		t.Errorf("Repos = %v, want %v", plan.Repos, want)
	}
	if len(plan.WithoutOrigin) != 1 || plan.WithoutOrigin[0] != "local" {
		t.Errorf("WithoutOrigin = %v", plan.WithoutOrigin)
	}
	if err := plan.Run(t.Context()); err != nil {
		t.Fatal(err)
	}

	manager, err := newManager()
	if err != nil {
		t.Fatal(err)
	}
	ws, found, err := proj.findWorkspace(manager)
	if err != nil || !found {
		t.Fatalf("not a workspace: %v", err)
	}
	if cfg, err := ws.Config(); err != nil || cfg.Description != "text" {
		t.Errorf("Config = %+v, %v", cfg, err)
	}
	if after, _ := os.ReadFile(proj.ProjectConfigFile()); string(after) != string(before) {
		t.Error("project definition changed")
	}
	if _, err := PlanConversion(t.Context(), "convproj"); !errors.Is(err, ErrIsWorkspace) {
		t.Errorf("second conversion = %v", err)
	}
	if err := proj.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Get("convproj"); err == nil || exists(proj.Directory) {
		t.Error("converted project not removed completely")
	}
}

func TestPlanConversion_Errors(t *testing.T) {
	if _, err := PlanConversion(t.Context(), "no-such-project"); err == nil {
		t.Error("no error for an unknown project")
	}

	gone := Project{Name: "convgone", Directory: filepath.Join(t.TempDir(), "gone")}
	if err := gone.Save(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(gone.ProjectConfigFile()) })
	if _, err := PlanConversion(t.Context(), "convgone"); err == nil {
		t.Error("no error for a missing directory")
	}

	// the name is used by a workspace elsewhere
	manager, err := newManager()
	if err != nil {
		t.Fatal(err)
	}
	other, err := manager.Adopt(t.Context(), workspace.AdoptOptions{Name: "convused", Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(filepath.Join(manager.RegistryDir, other.Name)) })
	used := Project{Name: "convused", Directory: t.TempDir()}
	if err := used.Save(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(used.ProjectConfigFile()) })
	if _, err := PlanConversion(t.Context(), "convused"); err == nil || errors.Is(err, ErrIsWorkspace) {
		t.Errorf("name in use = %v", err)
	}
}
