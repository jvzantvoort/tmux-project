package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jvzantvoort/tmux-project/messages"
	"github.com/jvzantvoort/tmux-project/project"
	"github.com/jvzantvoort/tmux-project/utils"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// ProjectConvertCmd represents the convert command
var ProjectConvertCmd = &cobra.Command{
	Use:          messages.GetUse("project/convert"),
	Short:        messages.GetShort("project/convert"),
	Long:         messages.GetLong("project/convert"),
	RunE:         handleProjectConvertCmd,
	SilenceUsage: true,
}

// confirm returns true only if the answer is yes
func confirm(question string) bool {
	answer := strings.ToLower(strings.TrimSpace(utils.Ask(question + " [y/N]")))
	return answer == "y" || answer == "yes"
}

func printConversion(plan project.Conversion) {
	fmt.Printf("%s (%s)\n", plan.Name, plan.Directory)
	for _, repo := range plan.Repos {
		fmt.Printf("  repository  %s  %s\n", repo.Path, repo.URL)
	}
	for _, path := range plan.WithoutOrigin {
		fmt.Printf("  not listed  %s  (no remote \"origin\")\n", path)
	}
}

func handleProjectConvertCmd(cmd *cobra.Command, args []string) error {
	if verbose {
		log.SetLevel(log.DebugLevel)
	}
	all, _ := cmd.Flags().GetBool("all")
	dryRun, _ := cmd.Flags().GetBool("dry-run")
	assumeYes, _ := cmd.Flags().GetBool("yes")

	if all == (len(args) != 0) {
		return errors.New("name the projects to convert, or use --all")
	}
	if all {
		var err error
		if args, err = project.ProjectNames(); err != nil {
			return err
		}
	}

	// a project that cannot be converted does not stop the others
	failed := 0
	plans := []project.Conversion{}
	for _, name := range args {
		plan, err := project.PlanConversion(cmd.Context(), name)
		switch {
		case errors.Is(err, project.ErrIsWorkspace):
			fmt.Printf("%s: %s\n", name, err)
		case err != nil:
			utils.Errorf("%s: %s", name, err)
			failed++
		default:
			printConversion(plan)
			plans = append(plans, plan)
		}
	}

	if !dryRun && len(plans) != 0 {
		if !assumeYes && !confirm(fmt.Sprintf("\nConvert %d project(s) to a workspace?", len(plans))) {
			return errors.New("aborted, nothing converted")
		}
		for _, plan := range plans {
			if err := plan.Run(cmd.Context()); err != nil {
				utils.Errorf("%s: %s", plan.Name, err)
				failed++
				continue
			}
			utils.Infof("converted %s", plan.Name)
		}
	}
	if failed != 0 {
		return fmt.Errorf("%d project(s) cannot be converted", failed)
	}
	return nil
}

func init() {
	ProjectCmd.AddCommand(ProjectConvertCmd)
	ProjectConvertCmd.Flags().BoolP("all", "a", false, "Convert all projects")
	ProjectConvertCmd.Flags().BoolP("dry-run", "n", false, "Only show what would be converted")
	ProjectConvertCmd.Flags().BoolP("yes", "y", false, "Do not ask for confirmation")
}
