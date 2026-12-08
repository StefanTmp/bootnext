package install

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/tensorworks/bootnext/internal/desktop"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const environmentKey = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`

// The installation folder; only administrators can write Program Files, which matters because the shortcut runs it elevated
func installDir() string {
	return filepath.Join(os.Getenv("ProgramFiles"), "bootnext")
}

// Where the installed executable lives
func Executable() string {
	return filepath.Join(installDir(), "bootnext.exe")
}

// There is no shutdown hook under Windows: setting BootNext is the whole change
func HookActive() bool {
	return false
}

func say(format string, args ...interface{}) {
	fmt.Printf(format+"\n", args...)
}

// Reads the machine PATH without expanding it: rewriting it expanded (as REG_SZ) would break
// entries that rely on variables such as %SystemRoot%
func readPath() ([]string, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, environmentKey, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer key.Close()
	value, _, err := key.GetStringValue("Path")
	if err != nil {
		return nil, err
	}
	entries := []string{}
	for _, entry := range strings.Split(value, ";") {
		if entry != "" {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

func writePath(entries []string) error {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, environmentKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.SetExpandStringValue("Path", strings.Join(entries, ";")); err != nil {
		return err
	}

	// Tell Explorer and new shells that the environment changed
	environment, _ := windows.UTF16PtrFromString("Environment")
	var result uintptr
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
		0xffff, 0x1A, 0, uintptr(unsafe.Pointer(environment)), 2, 5000, uintptr(unsafe.Pointer(&result)))
	return nil
}

func samePath(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(a, `\`), strings.TrimRight(b, `\`))
}

// Adds or removes a folder on the machine PATH; returns whether it changed anything
func setOnPath(dir string, present bool) (bool, error) {
	entries, err := readPath()
	if err != nil {
		return false, err
	}
	kept, found := []string{}, false
	for _, entry := range entries {
		if samePath(entry, dir) {
			found = true
		} else {
			kept = append(kept, entry)
		}
	}
	if found == present {
		return false, nil
	}
	if present {
		kept = append(kept, dir)
	}
	return true, writePath(kept)
}

// Removes a file or folder now, or at the next restart when it is in use (the running executable)
func remove(path string) error {
	err := os.RemoveAll(path)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	filepath.Walk(path, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			if os.Remove(p) != nil {
				name, _ := windows.UTF16PtrFromString(p)
				windows.MoveFileEx(name, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
			}
		}
		return nil
	})
	name, _ := windows.UTF16PtrFromString(path)
	if os.Remove(path) != nil {
		windows.MoveFileEx(name, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
		say("%s is in use; it will be removed at the next restart", path)
	}
	return nil
}

func removeIfPresent(path string) error {
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	if err := remove(path); err != nil {
		return err
	}
	say("Removed %s", path)
	return nil
}

// Installs the executable into Program Files and puts it on the system PATH; with a shortcut,
// also the "bootnext next boot" desktop shortcut and its sign-in reset
func Install(shortcut *Shortcut) error {
	executable := Executable()
	copied, err := copySelf(executable)
	if err != nil {
		return fmt.Errorf("failed to copy the executable to %s: %v", executable, err)
	}
	if copied {
		say("Installed %s", executable)
	} else {
		say("%s is the running executable; left as is", executable)
	}

	if changed, err := setOnPath(installDir(), true); err != nil {
		return fmt.Errorf("failed to update the system PATH: %v", err)
	} else if changed {
		say("Added %s to the system PATH (new terminals see it)", installDir())
	} else {
		say("%s is already on the system PATH", installDir())
	}

	if shortcut == nil {
		return nil
	}
	if err := desktop.CreateShortcuts(executable, shortcut.Pattern, shortcut.Target, shortcut.Armed,
		shortcut.TargetLoader, shortcut.DefaultLoader); err != nil {
		return err
	}
	state := "the default"
	if shortcut.Armed {
		state = shortcut.Target + ", once"
	}
	say("Created the bootnext next boot desktop shortcut for \"%s\" (next boot: %s) and its sign-in reset", shortcut.Pattern, state)
	return nil
}

// Removes the executable, its PATH entry, the shortcuts and the marker
func Uninstall() error {
	if lnk, err := desktop.ShortcutPath(); err == nil {
		if err := removeIfPresent(lnk); err != nil {
			return err
		}
	}
	if logon, err := desktop.LogonPath(); err == nil {
		if err := removeIfPresent(logon); err != nil {
			return err
		}
	}
	if err := removeIfPresent(desktop.MarkerDir()); err != nil {
		return err
	}
	if changed, err := setOnPath(installDir(), false); err != nil {
		return err
	} else if changed {
		say("Removed %s from the system PATH", installDir())
	}
	return removeIfPresent(installDir())
}
