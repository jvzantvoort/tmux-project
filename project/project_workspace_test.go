package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jvzantvoort/tmux-project/config"
	"github.com/jvzantvoort/workspace"
)

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// setupWorkspaceType creates a project type using a workspace template of
// the same name, holding files (path to content). Tasks are executable.
func setupWorkspaceType(t *testing.T, name string, files map[string]string) *workspace.Manager {
	t.Helper()
	setupProjectType(t, name)
	cfg := filepath.Join(config.ConfigDir(), name, "config.yml")
	data, err := os.ReadFile(cfg) // #nosec G304 - test path
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, cfg, string(data)+"workspace: "+name+"\n", 0o600)

	manager, err := newManager()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(manager.TemplateDir, name)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	writeFile(t, filepath.Join(dir, "workspace.yaml"), "version: \"1\"\nvariables:\n  - name: author\n    default: me\n", 0o600)
	for path, content := range files {
		mode := os.FileMode(0o600)
		if strings.Contains(path, "/tasks/") {
			mode = 0o700
		}
		writeFile(t, filepath.Join(dir, path), content, mode)
	}
	return manager
}

func TestWorkspaceLifecycle(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "destroyed")
	manager := setupWorkspaceType(t, "wstype", map[string]string{
		"AUTHOR.gtmpl":                "{{ .author }}",
		".workspace/tasks/setup/10":   "#!/bin/sh\necho \"$WORKSPACE\" > setup.out\n",
		".workspace/tasks/destroy/10": "#!/bin/sh\ntouch " + marker + "\n",
		".workspace/tasks/update/10":  "#!/bin/sh\nexit 1\n",
	})

	proj := NewProject("wsproj")
	proj.Description = "a workspace"
	proj.AskVariable = func(v workspace.Variable) (string, error) { return v.Name + "-answer", nil }
	if err := proj.InitializeProject("wstype", true); err != nil {
		t.Fatalf("InitializeProject: %v", err)
	}
	for file, want := range map[string]string{"AUTHOR": "author-answer", "setup.out": "wsproj\n"} {
		if got, err := os.ReadFile(filepath.Join(proj.Directory, file)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", file, got, err, want)
		}
	}

	ws, err := manager.Get("wsproj")
	if err != nil {
		t.Fatalf("not registered: %v", err)
	}
	if cfg, err := ws.Config(); err != nil || cfg.Description != "a workspace" || cfg.Template != "wstype" {
		t.Errorf("Config = %+v, %v", cfg, err)
	}

	stored := NewProject("wsproj")
	if err := stored.RefreshStruct(); err != nil {
		t.Fatal(err)
	}
	registration := filepath.Join(manager.RegistryDir, "wsproj")
	targets := stored.RemovalTargets()
	for _, want := range []string{registration, stored.Directory, stored.ProjectConfigFile()} {
		if !slices.Contains(targets, want) {
			t.Errorf("RemovalTargets %v misses %s", targets, want)
		}
	}
	if err := stored.Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	for _, target := range targets {
		if exists(target) {
			t.Errorf("%s still exists", target)
		}
	}
	if !exists(marker) {
		t.Error("destroy task not executed")
	}
}

// A failing destroy task keeps everything, so the removal can be repeated.
func TestWorkspaceRemove_TaskFails(t *testing.T) {
	setupWorkspaceType(t, "wsfail", map[string]string{
		".workspace/tasks/destroy/10": "#!/bin/sh\ntest -e allowed\n",
	})
	proj := NewProject("wsfailproj")
	if err := proj.InitializeProject("wsfail", true); err != nil {
		t.Fatal(err)
	}
	if err := proj.Remove(); err == nil {
		t.Fatal("Remove should fail")
	}
	if !exists(proj.Directory) || !exists(proj.ProjectConfigFile()) {
		t.Error("project not kept")
	}
	writeFile(t, filepath.Join(proj.Directory, "allowed"), "", 0o600)
	if err := proj.Remove(); err != nil {
		t.Fatalf("second Remove: %v", err)
	}
	if exists(proj.Directory) || exists(proj.ProjectConfigFile()) {
		t.Error("project not removed")
	}
}

// If the directory is already gone the registration is still cleaned up,
// and it is not replaced with a plain directory.
func TestWorkspace_DirectoryGone(t *testing.T) {
	manager := setupWorkspaceType(t, "wsgone", nil)
	proj := NewProject("wsgoneproj")
	if err := proj.InitializeProject("wsgone", true); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(proj.Directory); err != nil {
		t.Fatal(err)
	}
	if err := NewProject("wsgoneproj").InitializeProject("wsgone", true); err == nil || exists(proj.Directory) {
		t.Errorf("recreated as a plain directory: %v", err)
	}
	if err := proj.Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := manager.Get("wsgoneproj"); err == nil {
		t.Error("still registered")
	}
}

// A later failure keeps the project, a failure of the template does not
// leave anything behind.
func TestWorkspaceCreate_Errors(t *testing.T) {
	setupWorkspaceType(t, "wstask", map[string]string{
		".workspace/tasks/setup/10": "#!/bin/sh\nexit 1\n",
	})
	proj := NewProject("wstaskproj")
	if err := proj.InitializeProject("wstask", true); err == nil {
		t.Error("failing setup task not reported")
	}
	if !exists(proj.Directory) || !exists(proj.ProjectConfigFile()) {
		t.Error("project not kept after a failing setup task")
	}
	if err := proj.Remove(); err != nil {
		t.Error(err)
	}

	setupWorkspaceType(t, "wsbad", map[string]string{"x.gtmpl": "{{ .undefined }}"})
	bad := NewProject("wsbadproj")
	if err := bad.InitializeProject("wsbad", true); err == nil {
		t.Error("bad template not reported")
	}
	if exists(bad.Directory) || exists(bad.ProjectConfigFile()) {
		t.Error("leftovers of a failed creation")
	}

	root := NewProject("wsrootproj")
	root.Directory, root.Root, root.WorkspaceTemplate = filepath.Join(t.TempDir(), "x"), "git@example.com:x.git", "wsbad"
	if created, err := root.createDirectory(); err == nil || created {
		t.Error("root together with workspace not refused")
	}
}

// Removing a plain project leaves a workspace alone that has the same name
// but is somewhere else.
func TestRemove_OtherWorkspace(t *testing.T) {
	manager := setupWorkspaceType(t, "wsother", nil)
	other, err := manager.Create(t.Context(), workspace.CreateOptions{Name: "samename", Destination: filepath.Join(t.TempDir(), "elsewhere")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Remove(t.Context(), other, workspace.RemoveOptions{}) })

	setupProjectType(t, "plain")
	proj := NewProject("samename")
	if err := proj.InitializeProject("plain", true); err != nil {
		t.Fatal(err)
	}
	if err := proj.Remove(); err != nil {
		t.Fatal(err)
	}
	if exists(proj.Directory) {
		t.Error("project not removed")
	}
	if err := other.Check(); err != nil {
		t.Errorf("other workspace is damaged: %v", err)
	}
	if _, err := manager.Get("samename"); err != nil {
		t.Errorf("other workspace is unregistered: %v", err)
	}
}
