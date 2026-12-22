package project

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/jvzantvoort/tmux-project/config"
	"github.com/jvzantvoort/tmux-project/utils"
)

// destination returns the path of target destination instr: relative
// paths are below the session directory.
func (proj Project) destination(instr string) (string, error) {
	retv, err := proj.ParseTemplate(instr)
	if err != nil {
		return "", fmt.Errorf("destination %q: %w", instr, err)
	}

	if !filepath.IsAbs(retv) {
		retv = filepath.Join(config.SessionDir(), retv)
	}
	return retv, nil
}

// CalcDestination is destination for the command line: it exits on an
// error.
func (proj Project) CalcDestination(instr string) string {
	retv, err := proj.destination(instr)
	utils.ErrorExit(err)
	return retv
}

func (proj Project) ProcessTarget(element *Target) error {

	utils.LogStart()
	defer utils.LogEnd()

	name, err := proj.ParseTemplate(element.Name)
	if err != nil {
		return fmt.Errorf("name %q: %w", element.Name, err)
	}
	element.Name = name

	mode, err := utils.GetMode(element.Mode)
	if err != nil {
		return err
	}

	// source_file := filepath.Join(proj.ProjectTypeDir, element.Name)
	dest_file, err := proj.destination(element.Destination)
	if err != nil {
		return err
	}
	content, err := proj.ParseTemplate(element.Content)
	if err != nil {
		return fmt.Errorf("content of %s: %w", element.Name, err)
	}

	filehandle, err := os.Create(dest_file) // #nosec G304 - controlled destination path
	if err != nil {
		return fmt.Errorf("failed to create file %s: %w", dest_file, err)
	}
	defer func() {
		if cerr := filehandle.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()

	_, err = filehandle.WriteString(content)
	if err != nil {
		return err
	}
	if err := os.Chmod(dest_file, mode); err != nil {
		return err
	}

	return nil
}
