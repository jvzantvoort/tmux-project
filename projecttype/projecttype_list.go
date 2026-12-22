package projecttype

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/jvzantvoort/tmux-project/config"
	"github.com/jvzantvoort/tmux-project/utils"
	"github.com/olekukonko/tablewriter"
)

func ListProjectTypeConfigs() error {

	ptconfigs := []ProjectTypeConfig{}
	inputdir := config.ConfigDir()

	if err := utils.MkdirAll(inputdir); err != nil {
		return err
	}

	targets, err := os.ReadDir(inputdir)
	if err != nil {
		utils.Fatalf("%s", err)
		return err
	}
	for _, target := range targets {
		target_name := target.Name()
		obj, err := New(target_name)
		utils.LogIfError(err)
		ptconfigs = append(ptconfigs, obj)
	}

	table := tablewriter.NewWriter(os.Stdout)
	table.Header([]string{"Name", "SetupActions", "Targets", "Repos", "ConfigDir", "Pattern"})

	for _, item := range ptconfigs {
		cols := []string{}
		cols = append(cols, item.ProjectType)
		cols = append(cols, fmt.Sprintf("%d", len(item.SetupActions)))
		cols = append(cols, fmt.Sprintf("%d", len(item.Targets))) // FIXME
		cols = append(cols, fmt.Sprintf("%d", len(item.Repos)))
		cols = append(cols, item.ConfigDir)
		cols = append(cols, item.Pattern)
		_ = table.Append(cols)
	}
	_ = table.Render()

	return nil

}

// Names returns the sorted names of the configured project types: the
// directories below the config directory that hold a config.yml.
func Names() ([]string, error) {
	entries, err := os.ReadDir(config.ConfigDir())
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}

	retv := []string{}
	for _, entry := range entries {
		// os.Stat follows symlinks, so a symlinked type directory counts
		if _, err := os.Stat(filepath.Join(config.ConfigDir(), entry.Name(), "config.yml")); err == nil {
			retv = append(retv, entry.Name())
		}
	}
	sort.Strings(retv)
	return retv, nil
}
