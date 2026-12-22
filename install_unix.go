//go:build !windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

func installTo() (string, error) {
	h, err := os.UserHomeDir()
	return filepath.Join(h, ".local", "bin", "lombada"), err
}

func addPath(dir string) (bool, error) {
	if !slices.Contains(filepath.SplitList(os.Getenv("PATH")), dir) {
		fmt.Printf("falta pôr no PATH. no ~/.bashrc: export PATH=\"%s:$PATH\"\n", dir)
		return true, nil
	}
	return false, nil
}
