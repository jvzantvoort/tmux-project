// Package archive provides utilities for archiving and finding files and symlinks within project directories.
package archive

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jvzantvoort/tmux-project/utils"
)

// TarArchive encapsulates the tar.gz creation logic for a set of files and symlinks.
type TarArchive struct {
	Links      map[string]string // Links maps symlink names to their targets.
	Targets    []string          // Targets is a list of files to include in the archive.
	OutputFile string            // OutputFile is the path to the resulting tar.gz file.
}

// NewTarArchive creates a new TarArchive for the given output file.
func NewTarArchive(outputFile string) *TarArchive {
	retv := &TarArchive{OutputFile: outputFile}
	retv.Links = make(map[string]string)
	return retv
}

// AddFile adds a file to the list of files to be included in the tar.gz archive.
func (t *TarArchive) AddFile(filePath string) {
	t.Targets = append(t.Targets, filePath)
}

// AddSymlink adds a symbolic link to the tar.gz archive.
func (t *TarArchive) AddSymlink(linkName, target string) {
	t.Links[linkName] = target
}

// AddFiles adds a list of files and symlinks to the tar.gz archive by scanning the provided paths.
func (t *TarArchive) AddFiles(paths []string) error {
	targets, links, err := FindFiles(paths)
	if err != nil {
		return err
	}
	for _, target := range targets {
		t.AddFile(target)
	}

	for linkName, target := range links {
		t.AddSymlink(linkName, target)
	}
	return nil
}

// CreateArchive creates the tar.gz archive with the added files and symlinks.
func (t *TarArchive) CreateArchive() error {
	utils.LogStart()
	defer utils.LogEnd()
	// Create the output file
	outFile, err := os.Create(t.OutputFile)
	if err != nil {
		return fmt.Errorf("error creating output file: %w", err)
	}
	defer func() {
		if cerr := outFile.Close(); cerr != nil {
			utils.Errorf("failed to close output file: %s", cerr)
		}
	}()

	// Create a new gzip writer
	gzipWriter := gzip.NewWriter(outFile)
	defer func() {
		if cerr := gzipWriter.Close(); cerr != nil {
			utils.Errorf("failed to close gzip writer: %s", cerr)
		}
	}()

	// Create a new tar writer
	tarWriter := tar.NewWriter(gzipWriter)
	defer func() {
		if cerr := tarWriter.Close(); cerr != nil {
			utils.Errorf("failed to close tar writer: %s", cerr)
		}
	}()

	// Add files to the tar archive
	for _, file := range t.Targets {
		if err := t.addFileToTar(tarWriter, file); err != nil {
			return fmt.Errorf("error adding file to tar: %w", err)
		}
	}

	// Add symbolic links to the tar archive
	for linkName, target := range t.Links {
		if err := t.addSymlinkToTar(tarWriter, linkName, target); err != nil {
			return fmt.Errorf("error adding symlink to tar: %w", err)
		}
	}

	return nil
}

// entryName returns the archive entry name for path: absolute paths are
// stored relative to the filesystem root, as tar itself does, so the
// archive extracts below the current directory without warnings.
func entryName(path string) string {
	return strings.TrimLeft(filepath.ToSlash(path), "/")
}

// addFileToTar adds a file, or a directory without its content, to the given tar writer.
func (t *TarArchive) addFileToTar(tarWriter *tar.Writer, filePath string) error {
	file, err := os.Open(filePath) // #nosec G304 - controlled path from caller
	if err != nil {
		return err
	}
	defer func() {
		if cerr := file.Close(); cerr != nil {
			utils.Errorf("failed to close file: %s", cerr)
		}
	}()

	// Get file info
	info, err := file.Stat()
	if err != nil {
		return err
	}

	// Create a tar header from the file info
	header, err := tar.FileInfoHeader(info, info.Name())
	if err != nil {
		return err
	}

	// must provide real name
	// (see https://golang.org/src/archive/tar/common.go?#L626)
	header.Name = entryName(filePath)
	if info.IsDir() {
		header.Name += "/"
	}
	utils.Debugf("header.Name: %s", header.Name)

	// Write the tar header
	err = tarWriter.WriteHeader(header)
	if err != nil {
		return err
	}

	if info.IsDir() {
		return nil
	}

	// Copy the file data to the tar writer
	_, err = io.Copy(tarWriter, file)
	if err != nil {
		return err
	}

	return nil
}

// addSymlinkToTar adds a symbolic link to the given tar writer.
func (t *TarArchive) addSymlinkToTar(tarWriter *tar.Writer, linkName, target string) error {
	// Create a tar header for the symlink
	header := &tar.Header{
		Name:     entryName(linkName),
		Mode:     0777, // Permissions for the symlink
		Typeflag: tar.TypeSymlink,
		Linkname: target,
	}

	// Write the tar header
	err := tarWriter.WriteHeader(header)
	if err != nil {
		return err
	}

	return nil
}
