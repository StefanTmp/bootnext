// Package install installs bootnext system-wide and removes it again.
package install

import (
	"os"

	"github.com/tensorworks/bootnext/internal/process"
)

// The optional Windows desktop shortcut that toggles the next boot
type Shortcut struct {

	// The pattern the shortcut toggles to
	Pattern string

	// The description of the entry the pattern selects now, for the shortcut's tooltip
	Target string

	// Whether the next boot is armed for that entry now
	Armed bool

	// The EFI loader paths of that entry and of the BootOrder default, which pick the icons' letters
	TargetLoader  string
	DefaultLoader string
}

// Seams for tests: the file system root, the command runner and the running executable
var (
	root       = ""
	runCommand = func(command ...string) error {
		_, err := process.CaptureOutput(command)
		return err
	}
	selfExecutable = os.Executable
)
