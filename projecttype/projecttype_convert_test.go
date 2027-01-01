package projecttype

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvzantvoort/tmux-project/config"
	"github.com/jvzantvoort/workspace"
)

// writeType creates a project type with the given config.yml
func writeType(t *testing.T, name, content string) string {
	t.Helper()
	dir := filepath.Join(config.ConfigDir(), name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const convertible = `---
type: conv
# what it is for
description: text
root: git@example.com:root.git
directory: "{{.HomeDir}}/{{.ProjectType}}/{{.Name}}"
pattern: ^.*$
setupactions:
  - echo {{.Name}}
repos:
  - url: git@example.com:a.git
    destination: work/a
    branch: dev
targets:
  - name: default.env
    destination: "{{.Name}}.env"
    mode: 644
`

func TestConvertType(t *testing.T) {
	path := writeType(t, "conv", convertible)
	before, err := New("conv")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanConversion("conv", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(plan.TemplateDir) })
	if _, err := os.Stat(plan.TemplateDir); err == nil {
		t.Fatal("planning created the template")
	}
	if err := plan.Run(); err != nil {
		t.Fatal(err)
	}

	after, err := New("conv")
	if err != nil {
		t.Fatal(err)
	}
	if after.Workspace != "conv" || after.Root != "directory" || len(after.Repos) != 0 {
		t.Errorf("not converted: %+v", after)
	}
	if after.Directory != before.Directory || after.Pattern != before.Pattern || after.Description != "text" ||
		len(after.SetupActions) != 1 || len(after.Targets) != 1 || after.Targets[0] != before.Targets[0] {
		t.Errorf("other settings changed: %+v, was %+v", after, before)
	}
	if content, _ := os.ReadFile(path); !strings.Contains(string(content), "# what it is for") {
		t.Errorf("comment lost:\n%s", content)
	}
	if content, _ := os.ReadFile(path + BackupSuffix); string(content) != convertible {
		t.Error("original not kept")
	}

	manager, err := workspace.New()
	if err != nil {
		t.Fatal(err)
	}
	tmpl, err := manager.Template("conv")
	if err != nil {
		t.Fatal(err)
	}
	if tmpl.Config.Root != "git@example.com:root.git" || tmpl.Config.BaseDir != "~/conv" || tmpl.Config.Description != "text" {
		t.Errorf("template = %+v", tmpl.Config)
	}
	list, _ := os.ReadFile(filepath.Join(plan.TemplateDir, workspace.MetaDirName, "repos.lst"))
	if !strings.Contains(string(list), "work/a;git@example.com:a.git;dev\n") {
		t.Errorf("repos.lst = %q", list)
	}

	if _, err := PlanConversion("conv", ""); !errors.Is(err, ErrUsesWorkspace) {
		t.Errorf("second conversion = %v", err)
	}
}

func TestConvertType_Refused(t *testing.T) {
	path := writeType(t, "refuse", convertible)
	dir := filepath.Join(config.Home(), ".config", "workspace", "templates", "refuse")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if _, err := PlanConversion("refuse", ""); err == nil {
		t.Error("existing template would be overwritten")
	}

	// a backup of an earlier conversion is not overwritten
	if err := os.WriteFile(path+BackupSuffix, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanConversion("refuse", "other")
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Run(); err == nil {
		t.Error("existing backup not refused")
	}
	if backup, _ := os.ReadFile(path + BackupSuffix); string(backup) != "mine" {
		t.Error("backup overwritten")
	}
	if content, _ := os.ReadFile(path); string(content) != convertible {
		t.Error("configuration changed")
	}
	if _, err := os.Stat(plan.TemplateDir); err == nil {
		t.Error("template left behind")
	}

	writeType(t, "broken", "directory: {{.HomeDir}}/x\n")
	writeType(t, "outside", "directory: /x\nrepos:\n  - url: u\n    destination: ../y\n")
	for _, name := range []string{"broken", "outside", "no-such-type"} {
		if _, err := PlanConversion(name, ""); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
