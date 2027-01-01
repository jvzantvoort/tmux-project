package main

import (
	"errors"
	"fmt"

	"github.com/jvzantvoort/tmux-project/messages"
	"github.com/jvzantvoort/tmux-project/projecttype"
	"github.com/jvzantvoort/tmux-project/utils"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// TypeConvertCmd represents the type convert command
var TypeConvertCmd = &cobra.Command{
	Use:          messages.GetUse("type/convert"),
	Short:        messages.GetShort("type/convert"),
	Long:         messages.GetLong("type/convert"),
	Args:         cobra.ExactArgs(1),
	RunE:         handleTypeConvertCmd,
	SilenceUsage: true,
}

func handleTypeConvertCmd(cmd *cobra.Command, args []string) error {
	if verbose {
		log.SetLevel(log.DebugLevel)
	}
	dryRun, _ := cmd.Flags().GetBool("dry-run")
	assumeYes, _ := cmd.Flags().GetBool("yes")

	plan, err := projecttype.PlanConversion(args[0], GetString(*cmd, "template"))
	if err != nil {
		return err
	}
	fmt.Printf("create %s\n", plan.TemplateDir)
	fmt.Printf("change %s, the original is kept as %s\n", plan.ConfigFile, plan.ConfigFile+projecttype.BackupSuffix)
	if dryRun {
		return nil
	}
	if !assumeYes && !confirm("Convert project type "+args[0]+"?") {
		return errors.New("aborted, nothing converted")
	}
	if err := plan.Run(); err != nil {
		return err
	}
	utils.Infof("project type %s now uses workspace template %s", args[0], plan.Template)
	return nil
}

func init() {
	TypeCmd.AddCommand(TypeConvertCmd)
	TypeConvertCmd.Flags().StringP("template", "t", "", "Name of the workspace template (default: the project type)")
	TypeConvertCmd.Flags().BoolP("dry-run", "n", false, "Only show what would be changed")
	TypeConvertCmd.Flags().BoolP("yes", "y", false, "Do not ask for confirmation")
}
