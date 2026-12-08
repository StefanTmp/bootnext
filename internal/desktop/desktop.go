// Package desktop holds the Windows desktop side of bootnext: the "bootnext next boot" shortcut whose icon
// shows whether the next boot is armed, the marker that lets a sign-in reset that icon, and dialogs.
//
// The shortcut is the only state outside firmware. The firmware deletes BootNext at the next boot,
// whichever OS starts, but the shortcut does not change by itself. So a shortcut in the user's
// Startup folder runs `bootnext --logon` at sign-in: unelevated, reading no firmware, it compares
// the arm time in the marker file with the boot time and turns the icon back when the arm came
// before the boot. A sign-out without a restart leaves an armed icon armed.
//
// This file holds the platform-neutral logic, so it is tested on every platform.
package desktop

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/tensorworks/bootnext/internal/icons"
)

// The names of the desktop shortcut and of the sign-in reset in the Startup folder. Both start with
// "bootnext" so they cannot take the place of another tool's shortcut of the same purpose.
const (
	ShortcutName = "bootnext next boot.lnk"
	LogonName    = "bootnext logon reset.lnk"
)

// Returns the content of a marker recording an arm made at the given time
func formatMarker(armed time.Time) string {
	return "armed=" + armed.UTC().Format(time.RFC3339Nano) + "\n"
}

// Reports whether a marker shows an arm made since the boot: an arm made before the boot was
// spent by it, and one made since stands, however soon after the boot it came
func markerArmed(content string, boot time.Time) bool {
	line := strings.TrimSpace(strings.TrimPrefix(strings.SplitN(content, "\n", 2)[0], "armed="))
	armed, err := time.Parse(time.RFC3339Nano, line)
	if err != nil {
		return false
	}
	return !armed.Before(boot)
}

// The kinds of system the shortcut's two states start, which pick the icons' letters. The
// armed kind is fixed when the shortcut is created; the default kind follows BootOrder, which
// Windows updates may reorder, so every change made through bootnext records it again.
type Kinds struct {
	Default icons.Kind
	Armed   icons.Kind
}

// Returns the kinds with the default taken from the loader the BootOrder default starts now
func (k Kinds) withDefaultLoader(loader string) Kinds {
	k.Default = icons.KindOf(loader)
	return k
}

// Returns the content of the file that records the kinds
func formatKinds(k Kinds) string {
	return "default=" + k.Default.String() + "\narmed=" + k.Armed.String() + "\n"
}

// Parses the file that records the kinds; anything missing or unknown is Other
func parseKinds(content string) Kinds {
	k := Kinds{}
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "default=") {
			k.Default = icons.ParseKind(strings.TrimPrefix(line, "default="))
		} else if strings.HasPrefix(line, "armed=") {
			k.Armed = icons.ParseKind(strings.TrimPrefix(line, "armed="))
		}
	}
	return k
}

// Returns the IconLocation of the icon for a state, in the folder holding the icons
func iconFor(dir string, armed bool, k Kinds) string {
	kind := k.Default
	if armed {
		kind = k.Armed
	}
	return filepath.Join(dir, icons.FileName(armed, kind)) + ",0"
}

// Returns the arguments of the desktop shortcut that toggles to the pattern
func toggleArguments(pattern string) string {
	return quoteArg(pattern) + " --toggle --gui"
}

// Returns the tooltip of the desktop shortcut
func toggleDescription(target string) string {
	return fmt.Sprintf("Next boot: double-click to switch between %s (once) and the default", target)
}

// Resets the shortcut after sign-in: writes the icon for the marker's state until the marker
// reads the same after the write as before it
//
// This runs some seconds after the desktop appears, so a click on the shortcut can come first or
// land while it runs. The marker is only read here, never removed, and read again after each icon
// write: a click writes the marker before the icon, so the last write always matches the marker.
func resetLoop(armed func() bool, update func(bool) error, pause func()) {
	for attempt := 0; attempt < 5; attempt++ {
		state := armed()
		if err := update(state); err != nil {
			pause()
			continue
		}
		if armed() == state {
			return
		}
	}
}

// Quotes a command-line argument the way the Go runtime and the C runtime split it
// (the rules of syscall.EscapeArg, which exists only under Windows)
func quoteArg(arg string) string {
	if arg == "" {
		return `""`
	}
	if !strings.ContainsAny(arg, " \t\"") {
		return arg
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for _, c := range arg {
		switch c {
		case '\\':
			slashes++
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes+1))
			slashes = 0
		default:
			slashes = 0
		}
		b.WriteRune(c)
	}
	b.WriteString(strings.Repeat(`\`, slashes))
	b.WriteByte('"')
	return b.String()
}
