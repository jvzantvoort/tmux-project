package utils

import (
	"fmt"
	"os"
)

// Ask prompts the user with a question and returns their input as a string.
// It reads no further than the end of the line, so the next question gets
// the next line, also when the input is not a terminal.
func Ask(question string) string {
	fmt.Printf("%s: ", question)
	line := []byte{}
	char := make([]byte, 1)
	for {
		count, err := os.Stdin.Read(char)
		if count == 1 {
			if char[0] == '\n' {
				break
			}
			line = append(line, char[0])
		}
		if err != nil {
			break
		}
	}
	return string(line)
}
