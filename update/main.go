// Package update provides self-update functionality for the tmux-project application.
// It checks for new releases on GitHub and can download and install updates automatically.
package update

import (
	"github.com/jvzantvoort/tmux-project/version"
	"github.com/jvzantvoort/workspace/update"
)

const (
	RepoUser string = "jvzantvoort"
	RepoName string = "tmux-project"
)

func newUpdater() update.Updater {
	return update.Updater{
		Owner:   RepoUser,
		Repo:    RepoName,
		Current: version.GetVersion().Short(),
	}
}

// Execute checks for updates and installs the latest version if available.
// If forceUpdate is true, it will update even if already on the latest version.
func Execute(forceUpdate bool) error {
	return newUpdater().Execute(forceUpdate)
}
