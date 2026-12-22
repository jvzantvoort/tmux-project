//go:build gui

package gui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/jvzantvoort/tmux-project/project"
	"github.com/jvzantvoort/tmux-project/utils"
)

// appID identifies the application to Fyne, e.g. for its preferences.
const appID = "io.github.jvzantvoort.tmux-project"

// Run opens the GUI window and returns when it is closed.
func Run() error {
	u := newUI(app.NewWithID(appID))
	u.win.ShowAndRun()
	return nil
}

// ui holds the window and the widgets of the GUI.
type ui struct {
	app      fyne.App
	win      fyne.Window
	projects []project.Project
	selected int // index in projects, -1 when none is selected

	list        *widget.List
	name        *widget.Label
	directory   *widget.Label
	projtype    *widget.Label
	created     *widget.Label
	activity    *widget.Label
	description *widget.Entry
	status      *widget.Select
	saveButton  *widget.Button
	archiveBtn  *widget.Button
	details     *fyne.Container
	placeholder *widget.Label
	message     *widget.Label

	// runAsync runs work outside the UI thread, then done on it. Tests
	// replace it to run both in order.
	runAsync func(work, done func())
	// loading is set while the details are filled in, so the change
	// handlers do not mark the project as modified.
	loading bool
}

func newUI(a fyne.App) *ui {
	u := &ui{
		app:      a,
		win:      a.NewWindow("tmux-project"),
		selected: -1,
		runAsync: func(work, done func()) {
			go func() {
				work()
				fyne.Do(done)
			}()
		},
	}
	u.win.SetContent(u.build())
	u.win.Resize(fyne.NewSize(900, 560))
	u.reload("")
	return u
}

// build creates the widgets and returns the window content.
func (u *ui) build() fyne.CanvasObject {
	u.list = widget.NewList(
		func() int { return len(u.projects) },
		func() fyne.CanvasObject {
			name := widget.NewLabel("project name")
			name.TextStyle = fyne.TextStyle{Bold: true}
			name.Truncation = fyne.TextTruncateEllipsis
			status := widget.NewLabel("status")
			status.TextStyle = fyne.TextStyle{Italic: true}
			status.Importance = widget.LowImportance
			status.SizeName = theme.SizeNameCaptionText
			return container.New(layout.NewCustomPaddedVBoxLayout(0), name, status)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			row := obj.(*fyne.Container)
			proj := u.projects[id]
			for _, child := range row.Objects {
				label := child.(*widget.Label)
				if label.TextStyle.Bold {
					label.SetText(proj.Name)
				} else {
					label.SetText(proj.Status)
				}
			}
		},
	)
	u.list.OnSelected = func(id widget.ListItemID) { u.selectProject(id) }
	u.list.OnUnselected = func(widget.ListItemID) { u.selectProject(-1) }

	u.name = widget.NewLabel("")
	u.directory = widget.NewLabel("")
	u.directory.Wrapping = fyne.TextWrapBreak
	u.projtype = widget.NewLabel("")
	u.created = widget.NewLabel("")
	u.activity = widget.NewLabel("")

	u.description = widget.NewMultiLineEntry()
	u.description.SetMinRowsVisible(3)
	u.description.Wrapping = fyne.TextWrapWord
	u.description.OnChanged = func(string) { u.modified() }

	u.status = widget.NewSelect(project.StatusOptions, func(string) { u.modified() })

	u.saveButton = widget.NewButtonWithIcon("Save", theme.DocumentSaveIcon(), u.save)
	u.saveButton.Importance = widget.HighImportance
	u.archiveBtn = widget.NewButtonWithIcon("Archive…", theme.DownloadIcon(), u.showArchiveDialog)

	form := widget.NewForm(
		widget.NewFormItem("Name", u.name),
		widget.NewFormItem("Directory", u.directory),
		widget.NewFormItem("Type", u.projtype),
		widget.NewFormItem("Created", u.created),
		widget.NewFormItem("Last activity", u.activity),
		widget.NewFormItem("Description", u.description),
		widget.NewFormItem("Status", u.status),
	)
	buttons := container.NewHBox(u.saveButton, u.archiveBtn)
	u.details = container.NewBorder(nil, buttons, nil, nil, container.NewVScroll(form))
	u.placeholder = widget.NewLabel("Select a project, or create one with +")
	u.placeholder.Alignment = fyne.TextAlignCenter

	toolbar := widget.NewToolbar(
		widget.NewToolbarAction(theme.ContentAddIcon(), u.showCreateDialog),
		widget.NewToolbarAction(theme.ViewRefreshIcon(), func() { u.reload(u.selectedName()) }),
	)
	u.message = widget.NewLabel("")
	u.message.Truncation = fyne.TextTruncateEllipsis

	right := container.NewStack(u.placeholder, u.details)
	split := container.NewHSplit(u.list, container.NewPadded(right))
	split.Offset = 0.32
	return container.NewBorder(toolbar, u.message, nil, nil, split)
}

// selectedName returns the name of the selected project, or "".
func (u *ui) selectedName() string {
	if u.selected < 0 || u.selected >= len(u.projects) {
		return ""
	}
	return u.projects[u.selected].Name
}

// reload reads the projects again and selects project name, if present.
func (u *ui) reload(name string) {
	projects, err := LoadProjects()
	u.projects = projects
	if err != nil {
		dialog.ShowError(err, u.win)
	}
	u.list.Refresh()
	u.list.UnselectAll()
	u.selectProject(-1)
	if idx := slices.IndexFunc(u.projects, func(p project.Project) bool { return p.Name == name }); idx >= 0 {
		u.list.Select(idx)
	}
}

// selectProject shows the details of project id, or the placeholder.
func (u *ui) selectProject(id int) {
	u.selected = id
	if id < 0 || id >= len(u.projects) {
		u.selected = -1
		u.details.Hide()
		u.placeholder.Show()
		return
	}
	proj := u.projects[id]

	u.loading = true
	u.name.SetText(proj.Name)
	u.directory.SetText(proj.Directory)
	u.projtype.SetText(proj.ProjectType)
	u.created.SetText(proj.CreationTime)
	u.activity.SetText(lastActivity(proj))
	u.description.SetText(proj.Description)
	u.status.ClearSelected()
	u.status.Options = slices.Clone(project.StatusOptions)
	if len(proj.Status) != 0 {
		if !slices.Contains(u.status.Options, proj.Status) {
			// keep a status set outside the GUI selectable
			u.status.Options = append(u.status.Options, proj.Status)
		}
		u.status.SetSelected(proj.Status)
	}
	u.loading = false

	u.saveButton.Disable()
	u.placeholder.Hide()
	u.details.Show()
}

// lastActivity formats the last activity of proj for display.
func lastActivity(proj project.Project) string {
	since, err := proj.TimeSinceLastActivity()
	if err != nil {
		return "unknown"
	}
	return project.FormatDuration(since) + " ago"
}

// modified enables saving after the user changed a field.
func (u *ui) modified() {
	if !u.loading && u.selected >= 0 {
		u.saveButton.Enable()
	}
}

// setMessage shows msg in the status line.
func (u *ui) setMessage(format string, args ...any) {
	u.message.SetText(fmt.Sprintf(format, args...))
}

// save stores the description and status of the selected project.
func (u *ui) save() {
	name := u.selectedName()
	if len(name) == 0 {
		return
	}
	if err := UpdateProject(name, u.description.Text, u.status.Selected); err != nil {
		dialog.ShowError(err, u.win)
		return
	}
	u.setMessage("Saved %s", name)
	u.reload(name)
}

// showCreateDialog asks for the name, type and description of a new
// project and creates it.
func (u *ui) showCreateDialog() {
	types, err := ProjectTypes()
	if err != nil {
		dialog.ShowError(err, u.win)
		return
	}
	if len(types) == 0 {
		dialog.ShowInformation("No project types",
			"There are no project types yet.\nCreate one with: tmux-project type init <name>", u.win)
		return
	}

	name := widget.NewEntry()
	name.SetPlaceHolder("project name")
	name.Validator = func(s string) error { return utils.CheckSessionName("project", strings.TrimSpace(s)) }

	projtype := widget.NewSelect(types, nil)
	projtype.SetSelectedIndex(0)
	if slices.Contains(types, "default") {
		projtype.SetSelected("default")
	}

	description := widget.NewMultiLineEntry()
	description.SetMinRowsVisible(3)

	items := []*widget.FormItem{
		widget.NewFormItem("Name", name),
		widget.NewFormItem("Type", projtype),
		widget.NewFormItem("Description", description),
	}
	form := dialog.NewForm("New project", "Create", "Cancel", items, func(ok bool) {
		if ok {
			u.createProject(name.Text, projtype.Selected, description.Text)
		}
	}, u.win)
	form.Resize(fyne.NewSize(480, 0))
	form.Show()
	u.win.Canvas().Focus(name)
}

// createProject creates the project in the background: setup actions and
// git clones can take a while.
func (u *ui) createProject(name, projtype, description string) {
	name = strings.TrimSpace(name)
	busy := u.busy(fmt.Sprintf("Creating %s…", name))

	var err error
	u.runAsync(
		func() { err = CreateProject(name, projtype, description) },
		func() {
			busy.Hide()
			// the project is saved even when a later setup step failed
			u.reload(name)
			if err != nil {
				dialog.ShowError(fmt.Errorf("creating %s: %w", name, err), u.win)
				return
			}
			u.setMessage("Created %s", name)
		},
	)
}

// showArchiveDialog asks where to archive the selected project.
func (u *ui) showArchiveDialog() {
	name := u.selectedName()
	if len(name) == 0 {
		return
	}
	defaultName, err := DefaultArchiveName(name)
	if err != nil {
		dialog.ShowError(err, u.win)
		return
	}

	file := widget.NewEntry()
	file.SetText(defaultName)
	file.Validator = func(s string) error {
		if len(strings.TrimSpace(s)) == 0 {
			return fmt.Errorf("no archive file given")
		}
		return nil
	}
	mark := widget.NewCheck("Set the status to \""+project.StatusArchived+"\"", nil)
	mark.SetChecked(true)

	items := []*widget.FormItem{
		widget.NewFormItem("Archive file", file),
		widget.NewFormItem("", mark),
	}
	form := dialog.NewForm("Archive "+name, "Archive", "Cancel", items, func(ok bool) {
		if ok {
			u.archiveProject(name, file.Text, mark.Checked, false)
		}
	}, u.win)
	form.Resize(fyne.NewSize(560, 0))
	form.Show()
}

// archiveProject archives project name in the background. When the
// archive file exists and overwrite is false, it asks before replacing it.
func (u *ui) archiveProject(name, file string, markArchived, overwrite bool) {
	busy := u.busy(fmt.Sprintf("Archiving %s…", name))

	var written string
	var err error
	u.runAsync(
		func() { written, err = ArchiveProject(name, file, markArchived, overwrite) },
		func() {
			busy.Hide()
			if errors.Is(err, ErrArchiveExists) {
				dialog.ShowConfirm("Replace archive?",
					fmt.Sprintf("%s already exists.\nDo you want to replace it?", written),
					func(replace bool) {
						if replace {
							u.archiveProject(name, file, markArchived, true)
						}
					}, u.win)
				return
			}
			u.reload(name)
			if err != nil {
				dialog.ShowError(fmt.Errorf("archiving %s: %w", name, err), u.win)
				return
			}
			u.setMessage("Archived %s to %s", name, written)
		},
	)
}

// busy shows a modal progress dialog with title; hide it when done.
func (u *ui) busy(title string) dialog.Dialog {
	d := dialog.NewCustomWithoutButtons(title, widget.NewProgressBarInfinite(), u.win)
	d.Show()
	return d
}
