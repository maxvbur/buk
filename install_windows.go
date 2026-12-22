//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func installTo() (string, error) {
	d := os.Getenv("LOCALAPPDATA")
	if d == "" {
		return "", errors.New("não achei a pasta LOCALAPPDATA")
	}
	return filepath.Join(d, "Programs", "buk", "buk.exe"), nil
}

// addPath põe a pasta no PATH só deste usuário, sem mexer no resto.
func addPath(dir string) (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	p, kind, err := k.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return false, err
	}
	for _, x := range strings.Split(p, ";") {
		if e, err := registry.ExpandString(x); err == nil {
			x = e
		}
		if strings.EqualFold(strings.TrimRight(strings.TrimSpace(x), `\`), dir) {
			return false, nil
		}
	}
	if p = strings.TrimRight(p, ";"); p != "" {
		p += ";"
	}
	if kind == registry.SZ {
		err = k.SetStringValue("Path", p+dir)
	} else {
		err = k.SetExpandStringValue("Path", p+dir)
	}
	if err != nil {
		return false, err
	}
	env, _ := windows.UTF16PtrFromString("Environment") // avisa o Windows, senão só vale depois de reiniciar
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(0xFFFF, 0x001A, 0, uintptr(unsafe.Pointer(env)), 2, 2000, 0)
	return true, nil
}

func oldInstall(now string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(now)), "lombada", "lombada.exe")
}

// forgetOld apaga a pasta antiga, se ficou vazia, e tira ela do PATH.
func forgetOld(dir string) {
	os.Remove(dir)
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	p, kind, err := k.GetStringValue("Path")
	if err != nil {
		return
	}
	var keep []string
	for _, x := range strings.Split(p, ";") {
		e, err := registry.ExpandString(x)
		if err != nil {
			e = x
		}
		if !strings.EqualFold(strings.TrimRight(strings.TrimSpace(e), `\`), dir) {
			keep = append(keep, x)
		}
	}
	if q := strings.Join(keep, ";"); q != p {
		if kind == registry.SZ {
			k.SetStringValue("Path", q)
		} else {
			k.SetExpandStringValue("Path", q)
		}
	}
}
