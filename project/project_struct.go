package project

import "github.com/jvzantvoort/workspace"

// Target defines a structure of a file
type Target struct {
	Name        string `json:"name"`
	Destination string `json:"destination"`
	Mode        string `json:"mode"`
	Content     string `json:"-"`
}

// Repo defines the struct of a (git) repository
type Repo struct {
	Url         string `json:"url"`
	Destination string `json:"destination"`
	Branch      string `json:"branch"`
}

// Project defines a structure of a project
type Project struct {
	SetupActions   []string `json:"setupactions"`
	Repos          []Repo   `json:"repos"`
	Targets        []Target `json:"targets"`
	Name           string   `json:"name"`
	ProjectType    string   `json:"type"`
	Description    string   `json:"description"`
	Directory      string   `json:"directory"`
	Status         string   `json:"status"`
	CreationTime   string   `json:"creationtime"`
	LastActivity   string   `json:"lastactivity"`
	Root           string   `json:"root"` // Root type of the project directory or git url
	HomeDir        string   `json:"-"`
	ProjectTypeDir string   `json:"-"` // Directory where project type files are located
	Pattern        string   `json:"-"` // pattern obtained from ProjectType
	GOARCH         string   `json:"-"` // target architecture
	GOOS           string   `json:"-"` // target operating system
	GOPATH         string   `json:"-"` // Go paths
	USER           string   `json:"-"` // Username
	Exists         bool     `json:"-"` // project exists

	// WorkspaceTemplate is the template to create the project directory
	// from as a workspace, empty for a plain directory
	WorkspaceTemplate string `json:"-"`
	// AskVariable answers the questions of the workspace template. The
	// defaults are used if it is nil.
	AskVariable func(workspace.Variable) (string, error) `json:"-"`
}
