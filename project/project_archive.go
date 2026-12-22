package project

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jvzantvoort/tmux-project/archive"
	"github.com/jvzantvoort/tmux-project/utils"
)

func (proj Project) ListFiles() []string {
	utils.LogStart()
	defer utils.LogEnd()

	retv := []string{}

	utils.Debugf("  add %#v", proj.Directory)
	retv = append(retv, proj.Directory)

	utils.Debugf("  add %#v", proj.ProjectConfigFile())
	retv = append(retv, proj.ProjectConfigFile())

	for _, proj_target := range proj.Targets {
		dest := proj.CalcDestination(proj_target.Destination)
		utils.Debugf("  add %s (%s)", dest, proj.Directory)
		retv = append(retv, dest)
	}
	return retv
}

// ArchivePath returns the file that Archive writes for archivedescr: its
// project fields filled in and a leading ~ expanded.
func (proj Project) ArchivePath(archivedescr string) (string, error) {
	if len(strings.TrimSpace(archivedescr)) == 0 || archivedescr == ".tar.gz" {
		return "", errors.New("no name for archive")
	}
	parsed, err := proj.ParseTemplate(archivedescr)
	if err != nil {
		return "", fmt.Errorf("archive name %q: %w", archivedescr, err)
	}
	return utils.Expand(parsed)
}

// Archive writes the project to the archive that ArchivePath returns for
// archivedescr.
func (proj Project) Archive(archivedescr string) error {
	archivename, err := proj.ArchivePath(archivedescr)
	if err != nil {
		return err
	}
	return proj.ArchiveTo(archivename)
}

// ArchiveTo writes the project directory, its target files and its
// session files to the tar.gz file archivename, taken as it is.
func (proj Project) ArchiveTo(archivename string) error {
	utils.LogStart()
	defer utils.LogEnd()

	utils.Debugf("archive name: %s", archivename)

	tar := archive.NewTarArchive(archivename)

	if err := tar.AddFiles(proj.ListFiles()); err != nil {
		return err
	}

	return tar.CreateArchive()

}
