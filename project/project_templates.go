package project

import (
	"bytes"
	"embed"
	"fmt"
	"os"
	"strings"
	"text/template"

	log "github.com/sirupsen/logrus"

	"github.com/jvzantvoort/tmux-project/utils"
)

//go:embed scripts/*

var Content embed.FS

func GetScriptContent(name string) string {
	filename := fmt.Sprintf("scripts/%s", name)

	msgstr, err := Content.ReadFile(filename)
	if err != nil {
		log.Errorf("%s", err)
		msgstr = []byte("undefined")
	}
	return strings.TrimSuffix(string(msgstr), "\n")

}

// ParseTemplate fills in templatestring with the fields of the project.
func (proj Project) ParseTemplate(templatestring string) (string, error) {
	tmpl, err := template.New("project").Parse(templatestring)
	if err != nil {
		return "", err
	}

	buf := new(bytes.Buffer)
	if err := tmpl.Execute(buf, proj); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Parse is ParseTemplate for the command line: it exits on an error.
func (proj Project) Parse(templatestring string) string {
	utils.LogStart()
	defer utils.LogEnd()

	retv, err := proj.ParseTemplate(templatestring)
	utils.ErrorExit(err)
	return retv
}

func (proj Project) LoadFile(target string) (string, error) {

	var retv string

	utils.LogStart()
	defer utils.LogEnd()

	content, err := os.ReadFile(target) // #nosec G304 - controlled template path
	if err != nil {
		return "", err
	}

	retv = proj.Parse(string(content))

	return retv, nil
}
