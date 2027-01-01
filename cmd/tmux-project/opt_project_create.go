package main

import (
	"os"
	"strings"

	"github.com/jvzantvoort/tmux-project/messages"
	"github.com/jvzantvoort/tmux-project/project"
	"github.com/jvzantvoort/tmux-project/utils"
	"github.com/jvzantvoort/workspace"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// ProjectCreateCmd represents the create command
var ProjectCreateCmd = &cobra.Command{
	Use:   messages.GetUse("project/create"),
	Short: messages.GetShort("project/create"),
	Long:  messages.GetLong("project/create"),
	Run:   handleProjectCreateCmd,
}

// handleProjectCreateCmd handles the project create command
func handleProjectCreateCmd(cmd *cobra.Command, args []string) {
	if verbose {
		log.SetLevel(log.DebugLevel)
	}
	log.Debugf("%s: start", cmd.Use)

	if len(args) != 1 {
		log.Error("No project provided")
		cobra.CheckErr(cmd.Help())
		log.Debugf("%s: end", cmd.Use)
		os.Exit(1)
	}
	defer log.Debugf("%s: end", cmd.Use)
	ProjectName := args[0]
	ProjectType := GetString(*cmd, "type")
	project_description := GetString(*cmd, "description")

	if err := utils.CheckSessionName("project", ProjectName); err != nil {
		utils.Fatalf("%s", err)
	}

	proj := project.NewProject(ProjectName)
	proj.SetDescription(project_description)
	proj.AskVariable = askVariable
	err := proj.InitializeProject(ProjectType, true)
	if err != nil {
		utils.Fatalf("Encountered error: %s", err)
	} else {
		utils.Infof("InitializeProject completed")

	}
}

// askVariable asks a question of a workspace template. An empty answer, also
// when there is no input, selects the default.
func askVariable(variable workspace.Variable) (string, error) {
	question := variable.Description
	if len(question) == 0 {
		question = variable.Name
	}
	if len(variable.Default) != 0 {
		question += " [" + variable.Default + "]"
	}
	if answer := strings.TrimSpace(utils.Ask(question)); len(answer) != 0 {
		return answer, nil
	}
	return variable.Default, nil
}

func init() {
	ProjectCmd.AddCommand(ProjectCreateCmd)
	ProjectCreateCmd.Flags().StringP("type", "t", "default", "Type of project")
	ProjectCreateCmd.Flags().StringP("description", "d", "", "Description of the project")
}
