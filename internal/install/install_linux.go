package install

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tensorworks/bootnext/internal/request"
)

// Where the installed executable lives; the shutdown hook runs this root-owned copy
const executablePath = "/usr/local/bin/bootnext"

// The systemd unit whose stop, late in shutdown, applies a pending request
const HookUnit = "bootnext-hook.service"

const unitPath = "/etc/systemd/system/" + HookUnit

// The unit is stopped before efivarfs is unmounted, so the hook can still write BootNext. The hook
// makes one firmware write and waits on nothing, and the stop timeout bounds it, so it cannot hold up a shutdown.
const unitFile = `[Unit]
Description=bootnext: turn a pending boot request into UEFI BootNext at shutdown
Documentation=https://github.com/tensorworks/bootnext
After=local-fs.target sys-firmware-efi-efivars.mount
ConditionPathExists=/sys/firmware/efi

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/bin/true
ExecStop=` + executablePath + ` --hook
TimeoutStopSec=10s

[Install]
WantedBy=multi-user.target
`

// Returns where the installed executable lives
func Executable() string {
	return executablePath
}

func path(p string) string {
	return filepath.Join(root, p)
}

func say(format string, args ...interface{}) {
	fmt.Printf(format+"\n", args...)
}

func systemctl(args ...string) error {
	return runCommand(append([]string{"systemctl"}, args...)...)
}

func exists(p string) bool {
	_, err := os.Stat(path(p))
	return err == nil
}

// Reports whether the shutdown hook is active, i.e. whether a request would be acted on
func HookActive() bool {
	return systemctl("is-active", "--quiet", HookUnit) == nil
}

// Installs the executable and the shutdown hook (Linux); the shortcut is a Windows feature
func Install(shortcut *Shortcut) error {
	if shortcut != nil {
		return fmt.Errorf("the --shortcut flag is only supported under Windows")
	}
	copied, err := copySelf(path(executablePath))
	if err != nil {
		return fmt.Errorf("failed to copy the executable to %s: %v", executablePath, err)
	}
	if copied {
		say("Installed %s", executablePath)
	} else {
		say("%s is the running executable; left as is", executablePath)
	}

	if err := os.MkdirAll(filepath.Dir(path(unitPath)), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(path(unitPath), []byte(unitFile), 0644); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"daemon-reload"},
		{"enable", HookUnit},
		// Started, never restarted: a restart runs the stop hook, which would apply a pending request mid-session
		{"start", HookUnit},
	} {
		if err := systemctl(args...); err != nil {
			return err
		}
	}
	say("Enabled %s; a restart through bootnext now sets BootNext at shutdown", HookUnit)
	return nil
}

// Removes the executable and the shutdown hook
func Uninstall() error {
	if err := request.Remove(path(request.Dir)); err != nil {
		return err
	}
	if exists(unitPath) {
		if err := systemctl("disable", "--now", HookUnit); err != nil {
			return err
		}
		if err := os.Remove(path(unitPath)); err != nil {
			return err
		}
		if err := systemctl("daemon-reload"); err != nil {
			return err
		}
		say("Removed %s", HookUnit)
	}
	if exists(executablePath) {
		if err := os.Remove(path(executablePath)); err != nil {
			return err
		}
		say("Removed %s", executablePath)
	}
	return nil
}
