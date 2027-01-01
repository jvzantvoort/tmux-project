package projecttype

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jvzantvoort/workspace"
	"go.yaml.in/yaml/v3"
)

// ErrUsesWorkspace is returned for project types that are already converted
var ErrUsesWorkspace = errors.New("already uses a workspace template")

// BackupSuffix is added to the name of the configuration that is replaced
const BackupSuffix = ".orig"

// Conversion is what it takes to create the projects of a type from a
// workspace template
type Conversion struct {
	Template    string // name of the new template
	TemplateDir string
	ConfigFile  string // changed to refer to the template

	files  map[string][]byte // files of the template
	config []byte            // new content of ConfigFile
}

// PlanConversion prepares the conversion of a project type: its root and repos
// move to a new workspace template, by default of the same name. The targets
// and setup actions stay, as they can use all fields of the project. It does
// not change anything.
func PlanConversion(projecttype, template string) (Conversion, error) {
	retv := Conversion{Template: template}
	if len(template) == 0 {
		retv.Template = projecttype
	}
	ptc, err := New(projecttype)
	if err != nil {
		return retv, fmt.Errorf("cannot read project type %s: %w", projecttype, err)
	}
	retv.ConfigFile = ptc.ConfigFile
	if len(ptc.Workspace) != 0 {
		return retv, fmt.Errorf("%w: %s", ErrUsesWorkspace, ptc.Workspace)
	}

	if err := workspace.ValidateName(retv.Template); err != nil {
		return retv, err
	}
	manager, err := workspace.New()
	if err != nil {
		return retv, err
	}
	retv.TemplateDir = filepath.Join(manager.TemplateDir, retv.Template)
	if _, err := os.Lstat(retv.TemplateDir); err == nil {
		return retv, fmt.Errorf("workspace template %s already exists, choose another name with --template", retv.Template)
	}

	if retv.files, err = ptc.templateFiles(); err != nil {
		return retv, err
	}
	retv.config, err = convertConfig(ptc.ConfigFile, retv.Template)
	return retv, err
}

// templateFiles returns the files of the workspace template
func (ptc ProjectTypeConfig) templateFiles() (map[string][]byte, error) {
	config := struct {
		Description string `yaml:"description"`
		Version     string `yaml:"version"`
		BaseDir     string `yaml:"base_dir,omitempty"`
		Root        string `yaml:"root,omitempty"`
	}{Description: ptc.Description, Version: "1.0.0", BaseDir: ptc.baseDir()}
	if ptc.Root != "directory" {
		config.Root = ptc.Root
	}
	content, err := encode(config)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{"workspace.yaml": content}
	if len(ptc.Repos) == 0 {
		return files, nil
	}

	list := "# path;url[;branch]\n"
	for _, repo := range ptc.Repos {
		list += repo.Destination + ";" + repo.Url
		if len(repo.Branch) != 0 {
			list += ";" + repo.Branch
		}
		list += "\n"
	}
	parsed, err := workspace.ParseRepos(strings.NewReader(list))
	if err != nil {
		return nil, fmt.Errorf("repos: %w", err)
	}
	if len(parsed) != len(ptc.Repos) {
		return nil, errors.New("repos: a destination or url cannot be stored in repos.lst")
	}
	files[filepath.Join(workspace.MetaDirName, "repos.lst")] = []byte(list)
	return files, nil
}

// baseDir returns where "workspace create" puts workspaces, if that can be
// derived from the directory. Projects do not use it.
func (ptc ProjectTypeConfig) baseDir() string {
	base, ok := strings.CutSuffix(ptc.Directory, "/{{.Name}}")
	if !ok {
		return ""
	}
	base = strings.NewReplacer("{{.HomeDir}}", "~", "{{.ProjectType}}", ptc.ProjectType).Replace(base)
	if strings.Contains(base, "{{") || !filepath.IsAbs(strings.TrimPrefix(base, "~")) {
		return ""
	}
	return base
}

func encode(value any) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("---\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return buf.Bytes(), enc.Close()
}

// convertConfig returns the content of configfile with a reference to the
// template instead of what has moved there
func convertConfig(configfile, template string) ([]byte, error) {
	content, err := os.ReadFile(configfile) // #nosec G304 - controlled config path
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s is not a mapping", configfile)
	}
	mapping := doc.Content[0]
	nodes := []*yaml.Node{}
	for indx := 0; indx+1 < len(mapping.Content); indx += 2 {
		switch mapping.Content[indx].Value {
		case "root", "repos", "workspace":
		default:
			nodes = append(nodes, mapping.Content[indx], mapping.Content[indx+1])
		}
	}
	nodes = append(nodes,
		&yaml.Node{Kind: yaml.ScalarNode, Value: "workspace"},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: template})
	mapping.Content = nodes
	return encode(&doc)
}

// Run creates the workspace template and changes the project type. The
// original configuration is kept with BackupSuffix.
func (c Conversion) Run() error {
	original, err := os.ReadFile(c.ConfigFile)
	if err != nil {
		return err
	}
	backup, err := os.OpenFile(c.ConfigFile+BackupSuffix, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304 - controlled config path
	if err != nil {
		return err
	}
	_, err = backup.Write(original)
	if err = errors.Join(err, backup.Close()); err != nil {
		return err
	}

	if err := c.writeTemplate(); err != nil {
		return errors.Join(err, os.RemoveAll(c.TemplateDir), os.Remove(c.ConfigFile+BackupSuffix))
	}

	// renamed, so the configuration is never incomplete
	updated := c.ConfigFile + ".new"
	err = os.WriteFile(updated, c.config, 0o600)
	if err == nil {
		err = os.Rename(updated, c.ConfigFile)
	}
	if err != nil {
		_ = os.Remove(updated)
		return errors.Join(err, os.RemoveAll(c.TemplateDir), os.Remove(c.ConfigFile+BackupSuffix))
	}
	return nil
}

// writeTemplate creates the template and checks if it can be used
func (c Conversion) writeTemplate() error {
	for name, content := range c.files {
		path := filepath.Join(c.TemplateDir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(path, content, 0o600); err != nil {
			return err
		}
	}
	manager, err := workspace.New()
	if err != nil {
		return err
	}
	_, err = manager.Template(c.Template)
	return err
}
