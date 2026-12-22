//go:build windows

package main

import (
	"os"
	"os/exec"

	"golang.org/x/sys/windows"
)

// No Windows o console precisa ser avisado de que vai falar VT nos dois sentidos.
func enterRaw() (func(), error) {
	in, out := windows.Handle(os.Stdin.Fd()), windows.Handle(os.Stdout.Fd())
	var im, om uint32
	if err := windows.GetConsoleMode(in, &im); err != nil {
		return nil, err
	}
	if err := windows.GetConsoleMode(out, &om); err != nil {
		return nil, err
	}
	raw := im &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT |
		windows.ENABLE_PROCESSED_INPUT | windows.ENABLE_QUICK_EDIT_MODE)
	raw |= windows.ENABLE_VIRTUAL_TERMINAL_INPUT | windows.ENABLE_EXTENDED_FLAGS
	if err := windows.SetConsoleMode(in, raw); err != nil {
		return nil, err
	}
	vt := om | windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING | windows.DISABLE_NEWLINE_AUTO_RETURN
	if err := windows.SetConsoleMode(out, vt); err != nil {
		windows.SetConsoleMode(in, im)
		return nil, err
	}
	return func() {
		windows.SetConsoleMode(in, im)
		windows.SetConsoleMode(out, om)
	}, nil
}

func openURI(uri string) error {
	c := exec.Command("rundll32", "url.dll,FileProtocolHandler", uri)
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}
