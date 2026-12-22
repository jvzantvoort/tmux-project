package projecttype

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/jvzantvoort/tmux-project/config"
)

func TestNames(t *testing.T) {
	setupType(t, "zz-names")
	setupType(t, "aa-names")

	// a directory without config.yml and a plain file are not project types
	stray := filepath.Join(config.ConfigDir(), "not-a-type")
	if err := os.MkdirAll(stray, 0o750); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(stray) })
	file := filepath.Join(config.ConfigDir(), "README")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(file) })

	got, err := Names()
	if err != nil {
		t.Fatalf("Names: %v", err)
	}
	if want := []string{"aa-names", "zz-names"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Names = %v, want %v", got, want)
	}
}

func TestNames_NoConfigDir(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	got, err := Names()
	if err != nil {
		t.Fatalf("Names: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("Names = %v, want empty", got)
	}
}

func TestNames_Symlink(t *testing.T) {
	// a type kept elsewhere, e.g. in a dotfiles repository, and linked in
	real := t.TempDir()
	ptc := ProjectTypeConfig{ProjectType: "linked", ProjectTypeDir: real}
	if err := ptc.Setup(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(config.ConfigDir(), 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(config.ConfigDir(), "linked")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(link) })

	got, err := Names()
	if err != nil {
		t.Fatalf("Names: %v", err)
	}
	if !slices.Contains(got, "linked") {
		t.Errorf("Names = %v, want the symlinked type in it", got)
	}
}
