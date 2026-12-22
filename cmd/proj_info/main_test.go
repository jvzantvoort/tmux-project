package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/fatih/color"
	"github.com/jvzantvoort/tmux-project/project"
)

func TestMain(m *testing.M) {
	color.NoColor = true
	os.Exit(m.Run())
}

func TestUniqueList(t *testing.T) {
	got := uniqueList("b", "a", "b", "c", "a")
	sort.Strings(got)
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("uniqueList = %v, want %v", got, want)
	}
	if got := uniqueList(); len(got) != 0 {
		t.Errorf("uniqueList() = %v, want empty", got)
	}
}

func TestOrderChapters(t *testing.T) {
	tests := []struct {
		in, want []string
	}{
		{[]string{"zeta", "rest", "alpha", "root"}, []string{"alpha", "root", "zeta", "rest"}},
		{[]string{"b", "a"}, []string{"a", "b"}},
		{[]string{"rest"}, []string{"rest"}},
		{[]string{}, []string{}},
	}
	for _, tt := range tests {
		if got := orderChapters(slices.Clone(tt.in)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("orderChapters(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestGetFields(t *testing.T) {
	p := ProjectDef{Name: "repo", Branch: "main"}
	if got, want := p.GetFields(), []string{"repo", " ", "main"}; !reflect.DeepEqual(got, want) {
		t.Errorf("GetFields = %q, want %q", got, want)
	}

	p = ProjectDef{Name: "repo", Branch: "feature", Status: map[string]int{"M": 2}}
	if got, want := p.GetFields(), []string{"repo", "[M:2]", "feature"}; !reflect.DeepEqual(got, want) {
		t.Errorf("GetFields = %q, want %q", got, want)
	}
}

// makeTree creates a project directory containing fake git checkouts at
// the given relative paths and returns its path.
func makeTree(t *testing.T, repos ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, repo := range repos {
		if err := os.MkdirAll(filepath.Join(root, repo, ".git"), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestDirDepthMap(t *testing.T) {
	root := makeTree(t, "", "a", "b/c", "work/x/y")
	got, err := DirDepthMap(root)
	if err != nil {
		t.Fatalf("DirDepthMap: %v", err)
	}
	want := map[string]int{"": 0, "a": 1, "b/c": 2, "work/x/y": 3}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DirDepthMap = %v, want %v", got, want)
	}
}

func TestDirDepthMap_Missing(t *testing.T) {
	got, err := DirDepthMap(filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatalf("DirDepthMap: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("DirDepthMap of missing dir = %v, want empty", got)
	}
}

func TestWalkAllProjects(t *testing.T) {
	root := makeTree(t, "a", "b/c", "work/x/y", "deep/er/still")

	got, err := walkAllProjects(root, 2)
	if err != nil {
		t.Fatalf("walkAllProjects: %v", err)
	}
	var rel []string
	for _, p := range got {
		rel = append(rel, strings.TrimPrefix(p, root+string(os.PathSeparator)))
	}
	// work/ may be one level deeper than the others
	if want := []string{"a", "b/c", "work/x/y"}; !reflect.DeepEqual(rel, want) {
		t.Errorf("walkAllProjects = %v, want %v", rel, want)
	}
}

func TestFindAllProjects(t *testing.T) {
	root := makeTree(t, "", "lib/one", "lib/two", "tools", "scratch")
	chapters := project.Chapters{
		{Path: "lib/*", Chapter: "libraries"},
		{Path: "scratch", Chapter: HiddenChapter},
	}

	got := findAllProjects(root, 2, chapters)

	byName := map[string]string{}
	for _, p := range got {
		byName[p.Name] = p.Chapter
	}
	want := map[string]string{
		".":       "root",
		"lib/one": "libraries",
		"lib/two": "libraries",
		"tools":   "rest",
		"scratch": HiddenChapter,
	}
	if !reflect.DeepEqual(byName, want) {
		t.Errorf("findAllProjects = %v, want %v", byName, want)
	}
}

func TestNewProjectDefInit(t *testing.T) {
	root := makeTree(t, "sub")
	pd := NewProjectDef(root, filepath.Join(root, "sub"))
	pd.Init(nil)
	if pd.Name != "sub" || pd.Chapter != "rest" {
		t.Errorf("Init: name %q chapter %q", pd.Name, pd.Chapter)
	}
	if pd.Info == nil || !pd.Info.IsDir() {
		t.Errorf("Info not set: %v", pd.Info)
	}

	rootDef := NewProjectDef(root, root)
	rootDef.Init(nil)
	if rootDef.Name != "." || rootDef.Chapter != "root" {
		t.Errorf("root Init: name %q chapter %q", rootDef.Name, rootDef.Chapter)
	}
}
