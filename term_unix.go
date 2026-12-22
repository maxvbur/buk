//go:build !windows

package main

import (
	"os/exec"

	"golang.org/x/term"
)

func enterRaw() (func(), error) {
	st, err := term.MakeRaw(0)
	if err != nil {
		return nil, err
	}
	return func() { term.Restore(0, st) }, nil
}

func openURI(uri string) error {
	c := exec.Command("xdg-open", uri)
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}
