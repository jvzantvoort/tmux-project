//go:build gui

package gui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/jvzantvoort/tmux-project/project"
)

// newTestUI returns a UI on a headless test app that runs background
// work synchronously.
func newTestUI(t *testing.T) *ui {
	t.Helper()
	u := newUI(test.NewTempApp(t))
	u.runAsync = func(work, done func()) {
		work()
		done()
	}
	t.Cleanup(u.win.Close)
	return u
}

func indexOf(t *testing.T, u *ui, name string) int {
	t.Helper()
	idx := slices.IndexFunc(u.projects, func(p project.Project) bool { return p.Name == name })
	if idx < 0 {
		t.Fatalf("project %s not listed", name)
	}
	return idx
}

func TestUI_StartsWithoutSelection(t *testing.T) {
	u := newTestUI(t)
	if u.selected != -1 || u.details.Visible() || !u.placeholder.Visible() {
		t.Errorf("selected %d, details visible %v, placeholder visible %v",
			u.selected, u.details.Visible(), u.placeholder.Visible())
	}
}

func TestUI_CreateSelectAndSave(t *testing.T) {
	setupType(t, "uitype")
	u := newTestUI(t)

	u.createProject(" uiproj ", "uitype", "first version")
	t.Cleanup(func() {
		proj := project.NewProject("uiproj")
		if err := proj.Open(); err == nil {
			_ = proj.Remove()
		}
	})
	if u.message.Text != "Created uiproj" {
		t.Errorf("message = %q", u.message.Text)
	}
	if u.selectedName() != "uiproj" {
		t.Fatalf("new project not selected, selected %q", u.selectedName())
	}

	// the details show the project, unchanged, so saving is disabled
	if u.name.Text != "uiproj" || u.projtype.Text != "uitype" || u.description.Text != "first version" {
		t.Errorf("details: name %q type %q description %q", u.name.Text, u.projtype.Text, u.description.Text)
	}
	if !u.saveButton.Disabled() {
		t.Error("save enabled before any change")
	}

	// edit and save
	test.Type(u.description, " edited")
	u.status.SetSelected("in review")
	if u.saveButton.Disabled() {
		t.Fatal("save still disabled after a change")
	}
	test.Tap(u.saveButton)

	stored := project.NewProject("uiproj")
	if err := stored.Open(); err != nil {
		t.Fatal(err)
	}
	if stored.Status != "in review" {
		t.Errorf("stored status %q", stored.Status)
	}
	if stored.Description != u.description.Text || len(stored.Description) <= len("first version") {
		t.Errorf("stored description %q, entry %q", stored.Description, u.description.Text)
	}
	if u.selectedName() != "uiproj" || !u.saveButton.Disabled() {
		t.Errorf("after save: selected %q, save disabled %v", u.selectedName(), u.saveButton.Disabled())
	}
}

func TestUI_CreateError(t *testing.T) {
	u := newTestUI(t)
	before := len(u.projects)
	u.createProject("uifail", "no-such-type", "")
	if len(u.projects) != before {
		t.Errorf("project list changed after a failed create")
	}
	if u.message.Text == "Created uifail" {
		t.Error("failed create reported success")
	}
}

func TestUI_Archive(t *testing.T) {
	setupType(t, "uiarchivetype")
	createProject(t, "uiarchive", "uiarchivetype", "")

	u := newTestUI(t)
	u.list.Select(indexOf(t, u, "uiarchive"))

	out := filepath.Join(t.TempDir(), "uiarchive.tar.gz")
	u.archiveProject("uiarchive", out, true, false)

	if _, err := os.Stat(out); err != nil {
		t.Fatalf("archive not written: %v", err)
	}
	if u.message.Text != "Archived uiarchive to "+out {
		t.Errorf("message = %q", u.message.Text)
	}
	if u.selectedName() != "uiarchive" || u.status.Selected != project.StatusArchived {
		t.Errorf("selected %q with status %q", u.selectedName(), u.status.Selected)
	}
}

func TestUI_UnknownStatusStaysSelectable(t *testing.T) {
	setupType(t, "uistatustype")
	createProject(t, "uistatus", "uistatustype", "")
	if err := UpdateProject("uistatus", "", "on fire"); err != nil {
		t.Fatal(err)
	}

	u := newTestUI(t)
	u.list.Select(indexOf(t, u, "uistatus"))
	if u.status.Selected != "on fire" {
		t.Errorf("status = %q, want the stored one", u.status.Selected)
	}
	u.list.UnselectAll()
	if u.details.Visible() {
		t.Error("details still shown without selection")
	}
}

func TestUI_Dialogs(t *testing.T) {
	setupType(t, "uidialogtype")
	createProject(t, "uidialog", "uidialogtype", "")
	u := newTestUI(t)

	// opening the dialogs must not fail
	u.showCreateDialog()
	u.list.Select(indexOf(t, u, "uidialog"))
	u.showArchiveDialog()
	if overlays := u.win.Canvas().Overlays().List(); len(overlays) != 2 {
		t.Errorf("got %d dialogs open, want 2", len(overlays))
	}
}

func TestUI_ArchiveAsksBeforeReplacing(t *testing.T) {
	setupType(t, "uireplacetype")
	createProject(t, "uireplace", "uireplacetype", "")
	u := newTestUI(t)
	u.list.Select(indexOf(t, u, "uireplace"))

	out := filepath.Join(t.TempDir(), "uireplace.tar.gz")
	if err := os.WriteFile(out, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}

	u.archiveProject("uireplace", out, true, false)
	if data, _ := os.ReadFile(out); string(data) != "keep me" {
		t.Fatal("existing archive replaced without asking")
	}
	if n := len(u.win.Canvas().Overlays().List()); n != 1 {
		t.Fatalf("got %d dialogs, want the replace question", n)
	}
	if u.status.Selected == project.StatusArchived {
		t.Error("status set before the archive was written")
	}

	// what the dialog runs when the user answers yes
	u.archiveProject("uireplace", out, true, true)
	if data, _ := os.ReadFile(out); string(data) == "keep me" {
		t.Error("archive not replaced after confirming")
	}
	if u.status.Selected != project.StatusArchived {
		t.Errorf("status = %q, want archived", u.status.Selected)
	}
}

func TestUI_ArchiveBadTemplateKeepsRunning(t *testing.T) {
	setupType(t, "uitempltype")
	createProject(t, "uitempl", "uitempltype", "")
	u := newTestUI(t)
	u.list.Select(indexOf(t, u, "uitempl"))

	u.archiveProject("uitempl", filepath.Join(t.TempDir(), "{{x}}.tar.gz"), false, false)
	if n := len(u.win.Canvas().Overlays().List()); n != 1 {
		t.Errorf("got %d dialogs, want an error dialog", n)
	}
	if u.selectedName() != "uitempl" {
		t.Errorf("selection lost: %q", u.selectedName())
	}
}
