// Package archive provides utilities for archiving and finding files and symlinks within project directories.
package archive

import (
	"os"
	"path/filepath"

	"github.com/jvzantvoort/tmux-project/utils"
)

// FindFiles walks through the given targets and returns a slice of all found files and empty directories.
// Other directories are implied by what they contain.
// It also returns a map of symlinks found, mapping the symlink path to its target.
func FindFiles(targets []string) ([]string, map[string]string, error) {
	utils.LogStart()
	defer utils.LogEnd()

	var files []string
	links := make(map[string]string)

	for _, target := range targets {
		err := filepath.Walk(target, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}

			switch {
			case info.Mode()&os.ModeSymlink != 0:
				linkTarget, err := os.Readlink(path)
				if err != nil {
					return err
				}
				links[path] = linkTarget
			case info.IsDir():
				entries, err := os.ReadDir(path)
				if err != nil {
					return err
				}
				if len(entries) == 0 {
					utils.Debugf("add empty directory: %s", path)
					files = append(files, path)
				}
			default:
				utils.Debugf("add target: %s", path)
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}

	return files, links, nil
}
