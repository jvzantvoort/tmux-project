// Package project provides core functionality for managing tmux-based projects.
// It handles project creation, configuration, archiving, and lifecycle management
// including integration with git repositories and tmux sessions.
package project

import (
	"errors"
	"fmt"
	"go/build"
	"os"
	"os/user"
	"regexp"
	"strings"
	"time"

	errno "github.com/jvzantvoort/tmux-project/errors"
	"github.com/jvzantvoort/tmux-project/git"
	"github.com/jvzantvoort/tmux-project/projecttype"
	"github.com/jvzantvoort/tmux-project/utils"
)

// NewProject initialize a Project object
func NewProject(projectname string) *Project {

	utils.LogStart()
	defer utils.LogEnd()
	utils.LogArgument("projectname", projectname)

	retv := &Project{}

	retv.Name = projectname

	return retv
}

func (proj Project) NameIsValid() bool {

	utils.LogStart()
	defer utils.LogEnd()

	pattern, err := regexp.Compile(proj.Pattern)
	if err != nil {
		utils.Errorf("invalid pattern %q in project type %s: %s", proj.Pattern, proj.ProjectType, err)
		return false
	}

	if pattern.MatchString(proj.Name) {
		utils.Debugf("project name matches pattern")
		return true
	} else {
		utils.Warningf("project name %s does not matches pattern %s", proj.Name, proj.Pattern)
		return false
	}

}

func (proj *Project) InjectExternal() {
	utils.LogStart()
	defer utils.LogEnd()

	// load homedir object info
	proj.HomeDir, _ = os.UserHomeDir()
	utils.LogVariable("proj.HomeDir", proj.HomeDir)

	// load build object info
	buildContext := build.Default
	proj.GOARCH = buildContext.GOARCH
	utils.LogVariable("proj.GOARCH", proj.GOARCH)

	proj.GOOS = buildContext.GOOS
	utils.LogVariable("proj.GOOS", proj.GOOS)

	proj.GOPATH = buildContext.GOPATH
	utils.LogVariable("proj.GOPATH", proj.GOPATH)

	// load user info
	if currentUser, err := user.Current(); err == nil {
		proj.USER = currentUser.Username
		utils.LogVariable("proj.USER", proj.USER)
	}

}

func (proj *Project) InjectProjectType(projtype string) error {
	utils.LogStart()
	defer utils.LogEnd()

	utils.LogArgument("projtype", projtype)

	// load project type object info
	ptobj, err := projecttype.New(projtype)
	if err != nil {
		return err
	}
	proj.Directory = ptobj.Directory
	utils.LogVariable("proj.Directory", proj.Directory)

	proj.ProjectType = ptobj.ProjectType
	utils.LogVariable("proj.ProjectType", proj.ProjectType)

	proj.Pattern = ptobj.Pattern
	utils.LogVariable("proj.Pattern", proj.Pattern)

	proj.ProjectTypeDir = ptobj.ProjectTypeDir
	utils.LogVariable("proj.ProjectTypeDir", proj.ProjectTypeDir)

	proj.Root = ptobj.Root
	utils.LogVariable("proj.Root", proj.Root)

	proj.WorkspaceTemplate = ptobj.Workspace
	utils.LogVariable("proj.WorkspaceTemplate", proj.WorkspaceTemplate)

	proj.SetupActions = ptobj.SetupActions
	proj.Repos = []Repo{}
	for _, inob := range ptobj.Repos {
		obj := &Repo{}
		obj.Url = inob.Url
		obj.Destination = inob.Destination
		obj.Branch = inob.Branch
		proj.Repos = append(proj.Repos, *obj)

	}

	for _, element := range ptobj.Targets {
		content, _ := ptobj.Content(element.Name)
		obj := Target{
			Name:        element.Name,
			Destination: element.Destination,
			Mode:        element.Mode,
			Content:     content,
		}
		proj.Targets = append(proj.Targets, obj)
	}
	return nil
}

// RefreshStruct refreshes the project structure by loading the project configuration file.
// It checks if the project exists and if not, it injects the project type configuration.
func (proj *Project) RefreshStruct(args ...string) error {
	utils.LogStart()
	defer utils.LogEnd()

	var project_type string
	if len(args) == 1 {
		project_type = args[0]
	}

	proj.Exists = true

	// try to load the configfile
	err := proj.Open()
	if err == nil {
		utils.Debugf("successfully read configfile")
	} else {

		// cannot find or open the project
		proj.Exists = false

		// The error was *not* that the file does not exist
		if errno.IsProjectNotExist(err) {
			if len(project_type) == 0 {
				return errno.ErrProjectTypeNotDefined
			}
			err := proj.InjectProjectType(project_type)
			if err != nil {
				return err
			}
		} else {
			utils.Errorf("failed to open project file: %s", err)
			return err
		}
	}

	if proj.Root == "" {
		proj.Root = "directory" // Default to "directory" if root is not specified
		utils.Debugf("no root defined, using default: %s", proj.Root)
	}

	proj.InjectExternal()

	// Translate some stuff
	directory, err := proj.ParseTemplate(proj.Directory)
	if err != nil {
		return fmt.Errorf("directory %q: %w", proj.Directory, err)
	}
	proj.Directory = directory
	utils.LogVariable("proj.Directory", proj.Directory)
	return nil
}

func (proj *Project) SetDescription(instr ...string) {
	proj.Description = strings.Join(instr, " ")
	proj.Description = strings.TrimSpace(proj.Description)
	if len(proj.Description) == 0 {
		proj.Description = utils.Ask("Description")
	}
}

func (proj *Project) InitializeProject(projtype string, safe bool) error {

	utils.LogStart()
	defer utils.LogEnd()
	utils.LogArgument("projtype", projtype)
	utils.LogArgument("safe", safe)

	if err := utils.CheckSessionName("project", proj.Name); err != nil {
		return err
	}

	// SetupSessionDir setup the ~/.tmux.d directory
	if err := utils.SetupSessionDir(false); err != nil {
		return err
	}

	if err := proj.RefreshStruct(projtype); err != nil {
		return err
	}

	utils.LogVariable("proj.Root", proj.Root)

	if safe && !proj.Exists {
		if !proj.NameIsValid() {
			return fmt.Errorf("name %s does not match pattern %s of project type %s", proj.Name, proj.Pattern, proj.ProjectType)
		}
	}

	if len(proj.Directory) == 0 {
		return fmt.Errorf("project type %s does not define a directory", proj.ProjectType)
	}

	// From the moment the project directory exists the project is saved,
	// even when a later step fails; it can then be inspected or removed.
	var errs []error

	created, err := proj.createDirectory()
	if err != nil {
		if !created {
			return err
		}
		errs = append(errs, err)
	}

	// Write the proj files
	for _, target := range proj.Targets {
		if err := proj.ProcessTarget(&target); err != nil {
			errs = append(errs, fmt.Errorf("target %s: %w", target.Name, err))
		}
	}

	gqueue := git.NewQueue()
	for _, repo := range proj.Repos {
		gqueue.Add(repo.Url, proj.Directory, repo.Destination, repo.Branch)
	}
	if err := gqueue.Run(); err != nil {
		errs = append(errs, err)
	}

	// setup actions run in order and may depend on the repositories
	if err := proj.runSetupActions(); err != nil {
		errs = append(errs, err)
	}

	if !proj.Exists {
		now := time.Now().Format(time.RFC3339)
		proj.CreationTime = now
		proj.LastActivity = now
	}

	if err := proj.Save(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// createDirectory creates the project directory: as a workspace, as a clone
// of a git repository or empty. It returns whether the directory has been
// created, which can also be the case if there is an error.
func (proj *Project) createDirectory() (bool, error) {
	if len(proj.WorkspaceTemplate) != 0 {
		return proj.createWorkspace()
	}

	// an existing project of which the directory is gone: without this a
	// plain directory would take the place of the workspace
	if len(proj.workspaceTargets()) != 0 {
		return false, fmt.Errorf("%s is registered as a workspace, remove it first", proj.Directory)
	}

	if proj.Root != "directory" {
		// if root is not "directory" the project is a git repository
		utils.Debugf("project root is not 'directory', cloning from %s", proj.Root)

		// get the parent directory of the project
		ngit := git.NewGitCmd(proj.HomeDir)
		if nerr := ngit.Clone(proj.Root, proj.Directory); nerr != nil {
			return false, nerr
		}
	} else {

		// Fail if directory already exists
		if _, err := os.Stat(proj.Directory); !os.IsNotExist(err) {
			return false, fmt.Errorf("%s already exists", proj.Directory)
		}

		if err := utils.MkdirAll(proj.Directory); err != nil {
			return false, fmt.Errorf("directory %s cannot be created: %w", proj.Directory, err)
		}
	}
	return true, nil
}

// runSetupActions runs the setup actions of the project in its
// directory, in order. An action whose template cannot be filled in is
// skipped and reported.
func (proj *Project) runSetupActions() error {
	var errs []error
	queue := utils.NewQueue()
	for _, step := range proj.SetupActions {
		parsed, err := proj.ParseTemplate(step)
		if err != nil {
			errs = append(errs, fmt.Errorf("setup action %q: %w", step, err))
			continue
		}
		queue.Add(proj.Directory, parsed)
	}
	if err := queue.Run(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// TimeSinceLastActivity calculates the duration between LastActivity and now
func (proj *Project) TimeSinceLastActivity() (time.Duration, error) {
	if proj.LastActivity == "" {
		return 0, errors.New("LastActivity is empty")
	}

	lastActivity, err := time.Parse(time.RFC3339, proj.LastActivity)
	if err != nil {
		return 0, err
	}

	return time.Since(lastActivity), nil
}

// FormatDuration converts a duration into a human-readable format
func FormatDuration(d time.Duration) string {
	if d < 0 {
		return "0 seconds"
	}

	days := int(d.Hours() / 24)
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	if days > 0 {
		if days == 1 {
			return "1 day"
		}
		return fmt.Sprintf("%d days", days)
	}

	if hours > 0 {
		if hours == 1 {
			return "1 hour"
		}
		return fmt.Sprintf("%d hours", hours)
	}

	if minutes > 0 {
		if minutes == 1 {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", minutes)
	}

	if seconds == 1 {
		return "1 second"
	}
	return fmt.Sprintf("%d seconds", seconds)
}
