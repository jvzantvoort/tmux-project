package main

import (
	"github.com/jvzantvoort/tmux-project/gui"
	"github.com/jvzantvoort/tmux-project/messages"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

var guiCmd = &cobra.Command{
	Use:   messages.GetUse("gui"),
	Short: messages.GetShort("gui"),
	Long:  messages.GetLong("gui"),
	Args:  cobra.NoArgs,
	RunE:  runGUI,
}

func init() {
	rootCmd.AddCommand(guiCmd)
}

func runGUI(cmd *cobra.Command, args []string) error {
	if verbose {
		log.SetLevel(log.DebugLevel)
	}
	cmd.SilenceUsage = true
	return gui.Run()
}
