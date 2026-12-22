//go:build !gui

package gui

// Run reports that this binary has no GUI: build with -tags gui for it.
func Run() error {
	return ErrNotBuilt
}
