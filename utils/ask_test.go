package utils

import (
	"os"
	"strings"
	"testing"
)

func TestAsk_SimulateInput(t *testing.T) {
	// Save original stdin
	oldStdin := os.Stdin
	r, w, _ := os.Pipe()
	os.Stdin = r
	defer func() { os.Stdin = oldStdin }()

	input := "answer\n"
	if _, err := w.Write([]byte(input)); err != nil {
		t.Fatalf("failed to write to pipe: %v", err)
	}
	w.Close()

	result := Ask("What is your name?")
	if result != strings.TrimSpace(input) {
		t.Errorf("expected %q, got %q", strings.TrimSpace(input), result)
	}
}

// every question gets its own line, also when the input is not a terminal
func TestAsk_Consecutive(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = orig })
	_, _ = w.WriteString("one\n\nthree")
	_ = w.Close()
	for _, want := range []string{"one", "", "three", ""} {
		if got := Ask("question"); got != want {
			t.Errorf("Ask = %q, want %q", got, want)
		}
	}
}
