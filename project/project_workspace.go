package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jvzantvoort/tmux-project/utils"
	"github.com/jvzantvoort/tmux-project/version"
	"github.com/jvzantvoort/workspace"
)

// newManager returns the manager of the workspaces of the user. As with
// setup actions, the tasks of a workspace do not get any input.
func newManager() (*workspace.Manager, error) {
	manager, err := workspace.New()
	if err != nil {
		return nil, err
	}
	manager.Stdin = nil
	manager.Version = version.GetVersion().Short()
	return manager, nil
}

// realPath returns path without symbolic links, as workspaces are
// registered. The last element of path does not need to exist.
func realPath(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	if parent, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		return filepath.Join(parent, filepath.Base(path))
	}
	return filepath.Clean(path)
}

// findWorkspace returns the workspace that is the directory of the project.
// The registry is leading, so nothing is stored in the project itself. It
// returns false if the project is a plain directory.
func (proj Project) findWorkspace(manager *workspace.Manager) (workspace.Workspace, bool, error) {
	if len(proj.Directory) == 0 || workspace.ValidateName(proj.Name) != nil {
		return workspace.Workspace{}, false, nil
	}
	ws, err := manager.Get(proj.Name)
	if errors.Is(err, workspace.ErrNotFound) {
		return ws, false, nil
	}
	if err != nil {
		return ws, false, err
	}
	// a workspace of the same name can exist elsewhere
	return ws, realPath(ws.Dir) == realPath(proj.Directory), nil
}

// createWorkspace creates the project directory as a workspace. It returns
// true if the directory has been created, also when a later step failed.
func (proj Project) createWorkspace() (bool, error) {
	utils.LogStart()
	defer utils.LogEnd()

	if proj.Root != "directory" {
		return false, fmt.Errorf("project type %s defines both root and workspace, set root in the workspace template instead", proj.ProjectType)
	}
	manager, err := newManager()
	if err != nil {
		return false, err
	}
	ws, err := manager.Create(context.Background(), workspace.CreateOptions{
		Name:        proj.Name,
		Destination: proj.Directory,
		Description: proj.Description,
		Template:    proj.WorkspaceTemplate,
		Ask:         proj.AskVariable,
	})
	if err != nil {
		err = fmt.Errorf("workspace: %w", err)
	}
	return len(ws.Name) != 0, err
}

// workspaceTargets returns what is removed in addition to the files of the
// project if its directory is a workspace.
func (proj Project) workspaceTargets() []string {
	manager, err := newManager()
	if err != nil {
		return nil
	}
	ws, found, err := proj.findWorkspace(manager)
	if err != nil || !found {
		return nil
	}
	return []string{ws.Dir, filepath.Join(manager.RegistryDir, ws.Name)}
}

// removeWorkspace executes the destroy tasks and removes the directory and
// registration of the workspace, if the project directory is one.
func (proj Project) removeWorkspace() error {
	manager, err := newManager()
	if err != nil {
		return err
	}
	ws, found, err := proj.findWorkspace(manager)
	if err != nil || !found {
		return err
	}
	home, _ := os.UserHomeDir()
	if err := CheckRemovableDir(ws.Dir, realPath(home)); err != nil {
		return err
	}
	if err := manager.Remove(context.Background(), ws, workspace.RemoveOptions{}); err != nil {
		return fmt.Errorf("workspace: %w", err)
	}
	utils.Infof("removed workspace %s", ws.Dir)
	return nil
}
