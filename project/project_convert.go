package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jvzantvoort/workspace"
)

// ErrIsWorkspace is returned for projects that do not need to be converted
var ErrIsWorkspace = errors.New("already a workspace")

// Conversion is what it takes to make a workspace of the directory of an
// existing project
type Conversion struct {
	Name          string
	Directory     string
	Description   string
	Repos         []workspace.Repo
	WithoutOrigin []string // repositories that cannot be listed
}

// PlanConversion checks if the project can be converted and looks for its
// repositories. It does not change anything.
func PlanConversion(ctx context.Context, name string) (Conversion, error) {
	retv := Conversion{Name: name}

	proj := NewProject(name)
	if err := proj.Open(); err != nil {
		return retv, err
	}
	if err := proj.RefreshStruct(); err != nil {
		return retv, err
	}
	retv.Directory, retv.Description = proj.Directory, proj.Description

	if err := workspace.ValidateName(name); err != nil {
		return retv, err
	}
	manager, err := newManager()
	if err != nil {
		return retv, err
	}
	ws, found, err := proj.findWorkspace(manager)
	switch {
	case err != nil:
		return retv, err
	case found:
		return retv, ErrIsWorkspace
	case len(ws.Name) != 0:
		return retv, fmt.Errorf("a workspace with this name exists in %s", ws.Dir)
	}
	meta := filepath.Join(proj.Directory, workspace.MetaDirName)
	if _, err := os.Lstat(meta); err == nil {
		return retv, fmt.Errorf("%s exists, but is not registered", meta)
	}

	retv.Repos, retv.WithoutOrigin, err = workspace.FindRepos(ctx, proj.Directory)
	if err != nil {
		return retv, err
	}
	retv.addMissing(proj.Repos)
	return retv, nil
}

// addMissing adds the repositories of the project definition that are not in
// the project directory
func (c *Conversion) addMissing(repos []Repo) {
	for _, repo := range repos {
		path := filepath.Clean(repo.Destination)
		if _, err := os.Lstat(filepath.Join(c.Directory, path)); err == nil {
			continue
		}
		c.Repos = append(c.Repos, workspace.Repo{Path: path, URL: repo.Url, Branch: repo.Branch})
	}
}

// Run makes the project directory a workspace. Only the directory .workspace
// and the registration are added, the project itself does not change.
func (c Conversion) Run(ctx context.Context) error {
	manager, err := newManager()
	if err != nil {
		return err
	}
	_, err = manager.Adopt(ctx, workspace.AdoptOptions{
		Name:        c.Name,
		Directory:   c.Directory,
		Description: c.Description,
		Repos:       c.Repos,
	})
	return err
}
