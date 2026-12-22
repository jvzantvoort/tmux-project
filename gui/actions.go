// Package gui provides the desktop GUI of tmux-project, built with Fyne.
//
// The window itself is only compiled with the "gui" build tag, as Fyne
// needs cgo and the OpenGL and X11 development files:
//
//	go build -tags gui ./cmd/tmux-project
//
// Without the tag, Run returns ErrNotBuilt. The project operations the
// window uses live in this file and are always compiled.
package gui

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/jvzantvoort/tmux-project/project"
	"github.com/jvzantvoort/tmux-project/projecttype"
	"github.com/jvzantvoort/tmux-project/utils"
)

// ErrNotBuilt is returned by Run in a binary built without the gui tag.
var ErrNotBuilt = errors.New("this tmux-project was built without GUI support, rebuild it with: go build -tags gui ./cmd/tmux-project")

// ProjectTypes returns the names of the configured project types.
func ProjectTypes() ([]string, error) {
	return projecttype.Names()
}

// ErrArchiveExists is returned by ArchiveProject when the archive file
// exists and may not be overwritten.
var ErrArchiveExists = errors.New("archive file already exists")

// LoadProjects returns all projects, sorted by name.
func LoadProjects() ([]project.Project, error) {
	names, err := project.ProjectNames()
	if err != nil {
		return []project.Project{}, fmt.Errorf("cannot list projects: %w", err)
	}

	retv := []project.Project{}
	for _, name := range names {
		proj := project.NewProject(name)
		if err := proj.Open(); err != nil {
			utils.Warningf("cannot open project %s: %s", name, err)
			continue
		}
		retv = append(retv, *proj)
	}
	sort.Slice(retv, func(i, j int) bool { return retv[i].Name < retv[j].Name })
	return retv, nil
}

// CreateProject creates a project of type projtype, as
// "tmux-project create" does.
func CreateProject(name, projtype, description string) error {
	name = strings.TrimSpace(name)
	if err := utils.CheckSessionName("project", name); err != nil {
		return err
	}
	if len(projtype) == 0 {
		return errors.New("no project type selected")
	}

	proj := project.NewProject(name)
	// set directly: SetDescription asks on stdin when it is empty
	proj.Description = strings.TrimSpace(description)
	return proj.InitializeProject(projtype, true)
}

// UpdateProject stores a new description and status for project name.
func UpdateProject(name, description, status string) error {
	proj := project.NewProject(name)
	if err := proj.Open(); err != nil {
		return fmt.Errorf("cannot open project %s: %w", name, err)
	}
	proj.Description = strings.TrimSpace(description)
	proj.Status = status
	return proj.Save()
}

// DefaultArchiveName returns the archive "tmux-project archive" would
// write for project name: its directory with a .tar.gz suffix.
func DefaultArchiveName(name string) (string, error) {
	proj := project.NewProject(name)
	if err := proj.RefreshStruct(); err != nil {
		return "", err
	}
	if len(proj.Directory) == 0 {
		return "", fmt.Errorf("project %s has no directory", name)
	}
	return proj.Directory + ".tar.gz", nil
}

// ArchiveProject writes project name, its directory and session files, to
// archivename, or to DefaultArchiveName when it is empty. Project fields
// such as {{.Name}} in archivename are filled in. An existing archive file
// is only replaced with overwrite, otherwise the error is
// ErrArchiveExists. With markArchived the status of the project becomes
// "archived". It returns the archive file.
func ArchiveProject(name, archivename string, markArchived, overwrite bool) (string, error) {
	archivename = strings.TrimSpace(archivename)
	if len(archivename) == 0 {
		var err error
		if archivename, err = DefaultArchiveName(name); err != nil {
			return "", err
		}
	}

	proj := project.NewProject(name)
	if err := proj.RefreshStruct(); err != nil {
		return "", err
	}
	path, err := proj.ArchivePath(archivename)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(path); err == nil && !overwrite {
		return path, fmt.Errorf("%s: %w", path, ErrArchiveExists)
	}
	if err := proj.ArchiveTo(path); err != nil {
		return path, err
	}
	archivename = path

	if markArchived {
		stored := project.NewProject(name)
		if err := stored.Open(); err != nil {
			return archivename, err
		}
		stored.Status = project.StatusArchived
		if err := stored.Save(); err != nil {
			return archivename, err
		}
	}
	return archivename, nil
}
