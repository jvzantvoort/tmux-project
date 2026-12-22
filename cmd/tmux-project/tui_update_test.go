package main

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jvzantvoort/tmux-project/config"
	"github.com/jvzantvoort/tmux-project/project"
)

func runeKey(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// press sends each message through Update and returns the resulting model
// and the command of the last one.
func press(t *testing.T, m Model, msgs ...tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, msg := range msgs {
		var next tea.Model
		next, cmd = m.Update(msg)
		m = next.(Model)
	}
	return m, cmd
}

// editModel returns a model in the edit view of a single project.
func editModel(t *testing.T) Model {
	t.Helper()
	m := NewModel()
	m.projects = []project.Project{{Name: "demo", Description: "old", Status: "parked"}}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.viewMode != ViewProjectEdit || m.editingProject == nil {
		t.Fatalf("enter did not open the edit view: %v", m.viewMode)
	}
	return m
}

func TestUpdate_Quit(t *testing.T) {
	for _, key := range []tea.KeyMsg{runeKey("q"), {Type: tea.KeyCtrlC}} {
		_, cmd := press(t, NewModel(), key)
		if cmd == nil {
			t.Fatalf("%s returned no command", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s did not quit", key)
		}
	}
}

func TestUpdate_ErrorMsg(t *testing.T) {
	want := errors.New("boom")
	m, _ := press(t, NewModel(), want)
	if !errors.Is(m.err, want) {
		t.Errorf("err = %v, want %v", m.err, want)
	}
}

func TestUpdate_HelpAndConfigViews(t *testing.T) {
	m, _ := press(t, NewModel(), runeKey("?"))
	if m.viewMode != ViewHelp {
		t.Fatalf("? did not open help: %v", m.viewMode)
	}
	if !strings.Contains(m.View(), "Help") {
		t.Error("help view does not render its title")
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.viewMode != ViewProjectList {
		t.Errorf("esc did not leave help: %v", m.viewMode)
	}

	m, _ = press(t, m, runeKey("c"))
	if m.viewMode != ViewConfig {
		t.Fatalf("c did not open config: %v", m.viewMode)
	}
	view := m.View()
	if !strings.Contains(view, config.SessionDir()) || !strings.Contains(view, config.ConfigDir()) {
		t.Errorf("config view misses the directories:\n%s", view)
	}
	m, _ = press(t, m, runeKey("q"))
	if m.viewMode != ViewProjectList {
		t.Errorf("q did not leave config: %v", m.viewMode)
	}
}

func TestView_ProjectList(t *testing.T) {
	m := NewModel()
	m.projects = nil
	if !strings.Contains(m.View(), "No projects found") {
		t.Error("empty list message missing")
	}

	m.projects = []project.Project{{Name: "alpha", Description: "first"}, {Name: "beta"}}
	m.message = "hello there"
	view := m.View()
	for _, want := range []string{"alpha", "first", "beta", "hello there"} {
		if !strings.Contains(view, want) {
			t.Errorf("project list view misses %q", want)
		}
	}
}

func TestView_ProjectEdit(t *testing.T) {
	m := NewModel()
	m.viewMode = ViewProjectEdit
	if got := m.View(); got != "No project selected" {
		t.Errorf("edit view without project = %q", got)
	}

	m = editModel(t)
	view := m.View()
	for _, want := range []string{"Editing: demo", "Name", "(ro)", "old", "parked", "s: save project"} {
		if !strings.Contains(view, want) {
			t.Errorf("edit view misses %q", want)
		}
	}
}

func TestUpdate_StatusDropdown(t *testing.T) {
	m := editModel(t)
	m.editField = 4

	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.dropdownOpen {
		t.Fatal("enter on status did not open the dropdown")
	}
	if statusOptions[m.dropdownSelected] != "parked" {
		t.Errorf("dropdown starts at %q, want the current status", statusOptions[m.dropdownSelected])
	}
	view := m.View()
	if !strings.Contains(view, "Enter: select") || !strings.Contains(view, "in review") {
		t.Errorf("dropdown not rendered:\n%s", view)
	}

	// move to the top, one more up stays there
	for range statusOptions {
		m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyUp})
	}
	if m.dropdownSelected != 0 {
		t.Fatalf("dropdownSelected = %d, want 0", m.dropdownSelected)
	}
	m, _ = press(t, m, runeKey("j"), runeKey("j"))
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.dropdownOpen {
		t.Error("enter did not close the dropdown")
	}
	if m.editingProject.Status != statusOptions[2] {
		t.Errorf("Status = %q, want %q", m.editingProject.Status, statusOptions[2])
	}

	// esc closes without changing
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyEsc})
	if m.dropdownOpen || m.editingProject.Status != statusOptions[2] {
		t.Errorf("esc changed status to %q (open=%v)", m.editingProject.Status, m.dropdownOpen)
	}

	// bottom boundary
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	for range len(statusOptions) + 2 {
		m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyDown})
	}
	if m.dropdownSelected != len(statusOptions)-1 {
		t.Errorf("dropdownSelected = %d, want last", m.dropdownSelected)
	}
}

func TestUpdate_EditTextField(t *testing.T) {
	m := editModel(t)
	m.editField = 2 // description

	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.isEditing {
		t.Fatal("enter did not start editing")
	}
	if !strings.Contains(m.View(), "Enter: save field") {
		t.Error("editing help not shown")
	}

	m, _ = press(t, m, runeKey("!"), tea.KeyMsg{Type: tea.KeyEnter})
	if m.isEditing {
		t.Error("enter did not finish editing")
	}
	if m.editingProject.Description != "old!" {
		t.Errorf("Description = %q, want %q", m.editingProject.Description, "old!")
	}

	// esc throws the change away
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter}, runeKey("x"), tea.KeyMsg{Type: tea.KeyEsc})
	if m.isEditing {
		t.Error("esc did not finish editing")
	}
	if got := m.textInputs[2].Value(); got != "old!" {
		t.Errorf("input after esc = %q, want %q", got, "old!")
	}
}

func TestUpdate_LeaveEditView(t *testing.T) {
	m := editModel(t)
	m.message = "something"
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.viewMode != ViewProjectList || m.editingProject != nil || m.message != "" {
		t.Errorf("esc did not reset the edit view: mode %v project %v message %q", m.viewMode, m.editingProject, m.message)
	}
}

func TestInit_NoCommand(t *testing.T) {
	if cmd := NewModel().Init(); cmd != nil {
		t.Error("Init should not return a command")
	}
}
