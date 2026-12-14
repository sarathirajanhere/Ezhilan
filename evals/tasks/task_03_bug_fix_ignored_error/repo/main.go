package main

import (
	"os"
	"strings"
)

// ReadFirstLine reads the first line of a file.
func ReadFirstLine(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	lines := strings.Split(string(data), "\n")
	return lines[0], nil
}

func main() {
	println(ReadFirstLine("nonexistent.txt"))
}