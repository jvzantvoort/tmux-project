package project

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jvzantvoort/tmux-project/config"
	errno "github.com/jvzantvoort/tmux-project/errors"
	"github.com/jvzantvoort/tmux-project/projecttype"
)

// setupProjectType creates a project type from the embedded templates in
// the isolated config directory.
func setupProjectType(t *testing.T, name string) {
	t.Helper()
	ptc := projecttype.ProjectTypeConfig{
		ProjectType:    name,
		ProjectTypeDir: filepath.Join(config.ConfigDir(), name),
	}
	if err := ptc.Setup(); err != nil {
		t.Fatalf("setting up project type %s: %v", name, err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(ptc.ProjectTypeDir) })
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		in   time.Duration
		want string
	}{
		{-time.Second, "0 seconds"},
		{0, "0 seconds"},
		{time.Second, "1 second"},
		{42 * time.Second, "42 seconds"},
		{time.Minute, "1 minute"},
		{5*time.Minute + 30*time.Second, "5 minutes"},
		{time.Hour, "1 hour"},
		{3*time.Hour + 59*time.Minute, "3 hours"},
		{24 * time.Hour, "1 day"},
		{50 * time.Hour, "2 days"},
	}
	for _, tt := range tests {
		if got := FormatDuration(tt.in); got != tt.want {
			t.Errorf("FormatDuration(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestTimeSinceLastActivity(t *testing.T) {
	proj := NewProject("activity")

	if _, err := proj.TimeSinceLastActivity(); err == nil {
		t.Error("expected error for empty LastActivity")
	}

	proj.LastActivity = "not a timestamp"
	if _, err := proj.TimeSinceLastActivity(); err == nil {
		t.Error("expected error for invalid LastActivity")
	}

	proj.LastActivity = time.Now().Add(-2 * time.Hour).Format(time.RFC3339)
	d, err := proj.TimeSinceLastActivity()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d < 2*time.Hour || d > 2*time.Hour+time.Minute {
		t.Errorf("duration = %v, want about 2h", d)
	}
}

func TestUpdateLastActivity(t *testing.T) {
	proj := NewProject("lastactivity")
	t.Cleanup(func() { _ = os.Remove(proj.ProjectConfigFile()) })

	before := time.Now().Add(-time.Second)
	if err := proj.UpdateLastActivity(); err != nil {
		t.Fatalf("UpdateLastActivity: %v", err)
	}

	stored := NewProject("lastactivity")
	if err := stored.Open(); err != nil {
		t.Fatalf("Open: %v", err)
	}
	ts, err := time.Parse(time.RFC3339, stored.LastActivity)
	if err != nil {
		t.Fatalf("stored LastActivity %q: %v", stored.LastActivity, err)
	}
	if ts.Before(before.Truncate(time.Second)) {
		t.Errorf("LastActivity %v is older than %v", ts, before)
	}
}

func TestParse(t *testing.T) {
	proj := Project{Name: "demo", ProjectType: "golang", HomeDir: "/home/u"}
	got := proj.Parse("{{.HomeDir}}/{{.ProjectType}}/{{.Name}}")
	if got != "/home/u/golang/demo" {
		t.Errorf("Parse = %q", got)
	}
	if got := proj.Parse("no template"); got != "no template" {
		t.Errorf("Parse of plain text = %q", got)
	}
}

func TestLoadFile(t *testing.T) {
	proj := Project{Name: "demo"}
	path := filepath.Join(t.TempDir(), "tmpl")
	if err := os.WriteFile(path, []byte("name={{.Name}}"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := proj.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if got != "name=demo" {
		t.Errorf("LoadFile = %q", got)
	}

	if _, err := proj.LoadFile(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("expected error for missing file")
	}
}

func TestGetScriptContent(t *testing.T) {
	if got := GetScriptContent("confess"); got == "undefined" || len(got) == 0 {
		t.Errorf("confess script not embedded: %q", got)
	}
	if got := GetScriptContent("no-such-script"); got != "undefined" {
		t.Errorf("unknown script = %q, want undefined", got)
	}
}

func TestCalcDestination(t *testing.T) {
	proj := Project{Name: "demo"}
	if got, want := proj.CalcDestination("{{.Name}}.env"), filepath.Join(config.SessionDir(), "demo.env"); got != want {
		t.Errorf("relative destination = %q, want %q", got, want)
	}
	if got := proj.CalcDestination("/etc/{{.Name}}.conf"); got != "/etc/demo.conf" {
		t.Errorf("absolute destination = %q", got)
	}
}

func TestProcessTarget(t *testing.T) {
	dir := t.TempDir()
	proj := Project{Name: "demo"}
	target := Target{
		Name:        "{{.Name}}.rc",
		Destination: filepath.Join(dir, "{{.Name}}.rc"),
		Mode:        "640",
		Content:     "export NAME={{.Name}}\n",
	}
	if err := proj.ProcessTarget(&target); err != nil {
		t.Fatalf("ProcessTarget: %v", err)
	}
	if target.Name != "demo.rc" {
		t.Errorf("target name not parsed: %q", target.Name)
	}

	dest := filepath.Join(dir, "demo.rc")
	data, err := os.ReadFile(dest) // #nosec G304 - test path
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "export NAME=demo\n" {
		t.Errorf("content = %q", data)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, want 0640", info.Mode().Perm())
	}
}

func TestProcessTarget_Errors(t *testing.T) {
	proj := Project{Name: "demo"}
	bad := Target{Destination: filepath.Join(t.TempDir(), "x"), Mode: "rw-"}
	if err := proj.ProcessTarget(&bad); err == nil {
		t.Error("expected error for invalid mode")
	}
	missingDir := Target{Destination: filepath.Join(t.TempDir(), "no", "dir", "x"), Mode: "644"}
	if err := proj.ProcessTarget(&missingDir); err == nil {
		t.Error("expected error for missing destination directory")
	}
}

func TestInjectProjectType(t *testing.T) {
	setupProjectType(t, "injecttype")

	proj := NewProject("demo")
	if err := proj.InjectProjectType("injecttype"); err != nil {
		t.Fatalf("InjectProjectType: %v", err)
	}
	if proj.ProjectType != "injecttype" {
		t.Errorf("ProjectType = %q", proj.ProjectType)
	}
	if proj.Pattern == "" || proj.Directory == "" {
		t.Errorf("pattern/directory not injected: %+v", proj)
	}
	if len(proj.Targets) != 3 {
		t.Fatalf("got %d targets, want 3", len(proj.Targets))
	}
	for _, target := range proj.Targets {
		if len(target.Content) == 0 {
			t.Errorf("target %s has no content", target.Name)
		}
	}

	if err := NewProject("demo").InjectProjectType("no-such-type"); err == nil {
		t.Error("expected error for unknown project type")
	}
}

func TestRefreshStruct(t *testing.T) {
	setupProjectType(t, "refreshtype")

	t.Run("new project without type", func(t *testing.T) {
		err := NewProject("refresh-none").RefreshStruct()
		if !errors.Is(err, errno.ErrProjectTypeNotDefined) {
			t.Errorf("error = %v, want ErrProjectTypeNotDefined", err)
		}
	})

	t.Run("new project with type", func(t *testing.T) {
		proj := NewProject("refresh-new")
		if err := proj.RefreshStruct("refreshtype"); err != nil {
			t.Fatalf("RefreshStruct: %v", err)
		}
		if proj.Exists {
			t.Error("Exists should be false for a new project")
		}
		want := filepath.Join(config.Home(), "refreshtype", "refresh-new")
		if proj.Directory != want {
			t.Errorf("Directory = %q, want %q", proj.Directory, want)
		}
		if proj.Root != "directory" {
			t.Errorf("Root = %q", proj.Root)
		}
	})

	t.Run("existing project", func(t *testing.T) {
		saved := Project{Name: "refresh-existing", ProjectType: "x", Directory: "/srv/{{.Name}}"}
		if err := saved.Save(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Remove(saved.ProjectConfigFile()) })

		proj := NewProject("refresh-existing")
		if err := proj.RefreshStruct(); err != nil {
			t.Fatalf("RefreshStruct: %v", err)
		}
		if !proj.Exists {
			t.Error("Exists should be true")
		}
		if proj.Directory != "/srv/refresh-existing" {
			t.Errorf("Directory = %q", proj.Directory)
		}
		if proj.Root != "directory" {
			t.Errorf("Root default not applied: %q", proj.Root)
		}
	})
}

// TestInitializeAndRemove creates a project from a project type, checks
// what was written, archives it and then removes it again.
func TestInitializeAndRemove(t *testing.T) {
	setupProjectType(t, "lifecycle")

	proj := NewProject("lifeproj")
	if err := proj.InitializeProject("lifecycle", true); err != nil {
		t.Fatalf("InitializeProject: %v", err)
	}

	if info, err := os.Stat(proj.Directory); err != nil || !info.IsDir() {
		t.Fatalf("project directory %s not created: %v", proj.Directory, err)
	}
	sessionFiles := []string{"lifeproj.json", "lifeproj.env", "lifeproj.rc", "lifeproj.chapters.yml"}
	for _, name := range sessionFiles {
		if _, err := os.Stat(filepath.Join(config.SessionDir(), name)); err != nil {
			t.Errorf("session file %s missing: %v", name, err)
		}
	}

	stored := NewProject("lifeproj")
	if err := stored.Open(); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if stored.CreationTime == "" || stored.LastActivity == "" {
		t.Errorf("timestamps not set: %+v", stored)
	}

	// a second initialisation must refuse the existing directory
	if err := NewProject("lifeproj").InitializeProject("lifecycle", true); err == nil {
		t.Error("expected error when the project directory already exists")
	}

	// archive
	archiveFile := filepath.Join(t.TempDir(), "lifeproj.tar.gz")
	if err := stored.Archive(archiveFile); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if info, err := os.Stat(archiveFile); err != nil || info.Size() == 0 {
		t.Errorf("archive not written: %v", err)
	}

	// removal
	targets := stored.RemovalTargets()
	if !slices.Contains(targets, proj.Directory) {
		t.Errorf("RemovalTargets %v misses the project directory", targets)
	}
	for _, name := range sessionFiles {
		if !slices.Contains(targets, filepath.Join(config.SessionDir(), name)) {
			t.Errorf("RemovalTargets %v misses %s", targets, name)
		}
	}
	if len(targets) != len(sessionFiles)+1 {
		t.Errorf("RemovalTargets has duplicates or extras: %v", targets)
	}

	if err := stored.Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	for _, target := range targets {
		if _, err := os.Lstat(target); !os.IsNotExist(err) {
			t.Errorf("%s still exists after Remove", target)
		}
	}
	if got := stored.RemovalTargets(); len(got) != 0 {
		t.Errorf("RemovalTargets after Remove = %v", got)
	}
}

func TestInitializeProject_Validation(t *testing.T) {
	setupProjectType(t, "strict")
	// restrict the generated pattern to lower case letters only
	cfg := filepath.Join(config.ConfigDir(), "strict", "config.yml")
	data, err := os.ReadFile(cfg) // #nosec G304 - test path
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "pattern: ^.*$", "pattern: ^[a-z]+$", 1))
	if err := os.WriteFile(cfg, data, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := NewProject("Bad1").InitializeProject("strict", true); err == nil {
		t.Error("expected pattern mismatch error")
	}
	if err := NewProject("bad:name").InitializeProject("strict", true); err == nil {
		t.Error("expected invalid session name error")
	}
}

func TestRemove_RefusesHome(t *testing.T) {
	proj := Project{Name: "homeproj", Directory: config.Home()}
	if err := proj.Remove(); err == nil {
		t.Fatal("Remove must refuse to delete the home directory")
	}
	if _, err := os.Stat(config.Home()); err != nil {
		t.Fatalf("home directory is gone: %v", err)
	}
}
