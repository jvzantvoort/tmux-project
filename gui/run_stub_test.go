//go:build !gui

package gui

import (
	"errors"
	"testing"
)

func TestRunWithoutTag(t *testing.T) {
	if err := Run(); !errors.Is(err, ErrNotBuilt) {
		t.Errorf("Run = %v, want ErrNotBuilt", err)
	}
}
