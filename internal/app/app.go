// Package app holds what bootnext decides: which entry, when to set or clear BootNext, when to
// defer it to the shutdown hook, and when to restart. Everything it touches goes through System,
// so every path can be tested with a fake.
package app

import (
	"fmt"
	"io"
	"strings"

	"github.com/tensorworks/bootnext/internal/install"
	"github.com/tensorworks/bootnext/internal/request"
	"github.com/tensorworks/bootnext/internal/uefi"
)

// The command line, parsed
type Options struct {
	Pattern   string
	DryRun    bool
	List      bool
	NoElevate bool
	NoReboot  bool
	Cancel    bool
	Toggle    bool
	Force     bool
	Install   bool
	Uninstall bool
	Shortcut  bool
	GUI       bool
	Hook      bool
}

// Everything outside the process that bootnext reads or changes
type System interface {

	// The operating system, as runtime.GOOS names it
	GOOS() string

	// Whether the operating system was booted in UEFI mode
	UEFIEnabled() (bool, error)

	// The tools that must be on the PATH, and whether one is
	RequiredTools() []string
	HasTool(tool string) bool

	// Privilege elevation; RunElevated re-runs the process elevated and returns its exit code
	IsElevated() bool
	RunElevated() (int, error)

	// Firmware access
	ReadState() (uefi.State, error)
	SetBootNext(entry uefi.BootEntry) error
	ClearBootNext() error

	// Starts a restart; force overrides applications that would delay or block it
	Reboot(force bool) error

	// The Linux shutdown hook and its pending request; HookActive is false where there is no hook
	HookActive() bool
	Uptime() (int64, error)
	WriteRequest(req request.Request) error
	ReadRequest() (*request.Request, error)
	RemoveRequest() error

	// Records a change of the next boot outside firmware (the Windows desktop shortcut and its
	// marker), with the loader of the BootOrder default, which picks the default icon's letter
	RecordChange(armed bool, defaultLoader string) error

	// Asks the user whether to restart now (GUI mode)
	AskRestart(next string) bool

	// Installs or removes bootnext system-wide
	Install(shortcut *install.Shortcut) error
	Uninstall() error
}

// Returned by Run when the process was re-run elevated; the caller exits with Code
type ElevatedExit struct {
	Code int
}

func (e ElevatedExit) Error() string {
	return fmt.Sprintf("the elevated process exited with code %d", e.Code)
}

// Checks the combination of flags and pattern
func Validate(opts Options, goos string) error {
	modes := []string{}
	for name, set := range map[string]bool{
		"--list": opts.List, "--cancel": opts.Cancel, "--toggle": opts.Toggle,
		"--install": opts.Install, "--uninstall": opts.Uninstall, "--hook": opts.Hook,
	} {
		if set {
			modes = append(modes, name)
		}
	}
	if len(modes) > 1 {
		return fmt.Errorf("only one of --list, --cancel, --toggle, --install and --uninstall can be used at a time")
	}

	switch {
	case opts.Cancel || opts.Uninstall || opts.Hook:
		if opts.Pattern != "" {
			return fmt.Errorf("%s takes no pattern", modes[0])
		}
	case opts.Install:
		if opts.Pattern != "" && !opts.Shortcut {
			return fmt.Errorf("--install takes a pattern only together with --shortcut")
		}
	case opts.List:
	default:
		if opts.Pattern == "" {
			return fmt.Errorf("a pattern must be specified for selecting the target UEFI boot entry")
		}
	}

	if opts.Shortcut {
		if goos != "windows" {
			return fmt.Errorf("--shortcut is only supported under Windows")
		}
		if !opts.Install || opts.Pattern == "" {
			return fmt.Errorf("--shortcut needs --install and a pattern, e.g. bootnext ubuntu --install --shortcut")
		}
	}
	if opts.GUI && goos != "windows" {
		return fmt.Errorf("--gui is only supported under Windows")
	}
	if opts.Hook && goos != "linux" {
		return fmt.Errorf("--hook is only supported under Linux")
	}
	if opts.DryRun && (opts.Install || opts.Uninstall || opts.Hook) {
		return fmt.Errorf("--dry-run cannot be combined with %s", modes[0])
	}
	return nil
}

// Reports whether the options need elevated privileges: writing NVRAM variables does everywhere,
// and reading them does under Windows. The hook already runs as root.
func NeedsElevation(opts Options, goos string) bool {
	if opts.Hook {
		return false
	}
	return (!opts.DryRun && !opts.List) || goos == "windows"
}

// Runs bootnext with the given options
func Run(opts Options, sys System, out io.Writer) error {
	goos := sys.GOOS()
	if err := Validate(opts, goos); err != nil {
		return err
	}
	if opts.Hook {
		RunHook(sys, out)
		return nil
	}

	// Verify that the operating system has been booted in UEFI mode
	enabled, err := sys.UEFIEnabled()
	if err != nil {
		return fmt.Errorf("failed to query system UEFI status: %v", err)
	} else if !enabled {
		return fmt.Errorf("unsupported system configuration: the operating system has not been booted in UEFI mode")
	}

	// Verify that all of the system tools we require for interacting with UEFI NVRAM variables are available
	for _, tool := range sys.RequiredTools() {
		if !sys.HasTool(tool) {
			return fmt.Errorf("a required application was not found in the system PATH: %v", tool)
		}
	}

	// Determine whether the process is running with insufficient privileges
	if NeedsElevation(opts, goos) && !sys.IsElevated() {
		if !opts.NoElevate {
			exitCode, err := sys.RunElevated()
			if err != nil {
				if opts.GUI {
					// Declining the UAC prompt is how the user says no; nothing changed
					return nil
				}
				return fmt.Errorf("failed to re-launch the process with elevated privileges: %v", err)
			}
			return ElevatedExit{Code: exitCode}
		}
		fmt.Fprint(out, "Warning: running without elevated privileges, access to UEFI NVRAM variables may be denied.\n\n")
	}

	if opts.Uninstall {
		return uninstall(sys, out)
	}

	state, err := sys.ReadState()
	if err != nil {
		return fmt.Errorf("failed to list UEFI boot entries: %v", err)
	}

	switch {
	case opts.List:
		printStatus(sys, out, state)
		return nil
	case opts.Cancel:
		return cancel(sys, out, state)
	case opts.Install:
		return installSystem(sys, out, state, opts)
	}

	// Print the list of boot entries, then select the target
	if !opts.GUI {
		printEntries(out, state)
		fmt.Fprintf(out, "\nMatching boot entries against regular expression \"%s\"\n", opts.Pattern)
	}
	entry, err := state.Select(opts.Pattern)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Found matching boot entry: \"%s\"\n", entry.Description)

	switch {
	case opts.Toggle:
		return toggle(sys, out, state, entry, opts)
	case opts.NoReboot:
		return arm(sys, out, state, entry, opts.DryRun)
	default:
		return restart(sys, out, state, entry, opts)
	}
}

func printEntries(out io.Writer, state uefi.State) {
	fmt.Fprintln(out, "Detected the following UEFI boot entries:")
	for _, entry := range state.Entries {
		fmt.Fprintf(out, "- ID: \"%s\", Description: \"%s\"", entry.ID, entry.Description)
		if entry.Path != "" {
			fmt.Fprintf(out, ", Path: \"%s\"", entry.Path)
		}
		marks := []string{}
		if entry.ID == state.Current {
			marks = append(marks, "current")
		}
		if entry.ID == state.Next {
			marks = append(marks, "next")
		}
		if len(marks) > 0 {
			fmt.Fprintf(out, " (%s)", strings.Join(marks, ", "))
		}
		fmt.Fprintln(out)
	}
}

// Names an entry by its description, falling back to its identifier
func describe(state uefi.State, id string) string {
	if entry, ok := state.Entry(id); ok {
		return entry.Description
	}
	return id
}

// Returns the loader path of the BootOrder default, or "" when it is unknown
func defaultLoader(state uefi.State) string {
	if len(state.Order) > 0 {
		if first, ok := state.Entry(state.Order[0]); ok {
			return first.Path
		}
	}
	return ""
}

// Names what the next boot starts when BootNext is unset
func defaultTarget(state uefi.State) string {
	if len(state.Order) == 0 {
		return "the default boot entry"
	}
	return describe(state, state.Order[0])
}

func printStatus(sys System, out io.Writer, state uefi.State) {
	printEntries(out, state)
	fmt.Fprintln(out)

	order := []string{}
	for _, id := range state.Order {
		order = append(order, fmt.Sprintf("%s (%s)", id, describe(state, id)))
	}
	fmt.Fprintf(out, "BootOrder: %s\n", strings.Join(order, ", "))
	if state.Next != "" {
		fmt.Fprintf(out, "BootNext: %s (%s), once\n", state.Next, describe(state, state.Next))
	} else {
		fmt.Fprintf(out, "BootNext: not set; the next boot follows BootOrder (%s)\n", defaultTarget(state))
	}

	if sys.GOOS() != "linux" {
		return
	}
	if sys.HookActive() {
		fmt.Fprintln(out, "Shutdown hook: active")
	} else {
		fmt.Fprintln(out, "Shutdown hook: not installed; a restart sets BootNext at once (see --install)")
	}
	req, err := sys.ReadRequest()
	switch {
	case err != nil:
		fmt.Fprintf(out, "Pending request: unreadable: %v\n", err)
	case req == nil:
		fmt.Fprintln(out, "Pending request: none")
	default:
		now, _ := sys.Uptime()
		age, _ := req.Age(now)
		fmt.Fprintf(out, "Pending request: \"%s\", made %ds ago (honoured up to %ds)\n", req.Pattern, age, request.MaxAge)
	}
}

func cancel(sys System, out io.Writer, state uefi.State) error {
	req, readErr := sys.ReadRequest()
	if err := sys.RemoveRequest(); err != nil {
		return fmt.Errorf("failed to drop the pending request: %v", err)
	}
	if req != nil || readErr != nil {
		fmt.Fprintln(out, "Dropped the pending request")
	}
	if state.Next != "" {
		if err := sys.ClearBootNext(); err != nil {
			return fmt.Errorf("failed to clear the BootNext variable: %v", err)
		}
		fmt.Fprintf(out, "Cleared BootNext (was %s)\n", describe(state, state.Next))
	} else {
		fmt.Fprintln(out, "BootNext was not set")
	}
	if err := sys.RecordChange(false, defaultLoader(state)); err != nil {
		return err
	}
	fmt.Fprintf(out, "Next boot: %s\n", defaultTarget(state))
	return nil
}

func uninstall(sys System, out io.Writer) error {
	// Leave nothing set in firmware or pending
	if err := sys.RemoveRequest(); err != nil {
		return fmt.Errorf("failed to drop the pending request: %v", err)
	}
	if err := sys.ClearBootNext(); err != nil {
		return fmt.Errorf("failed to clear the BootNext variable: %v", err)
	}
	if err := sys.Uninstall(); err != nil {
		return fmt.Errorf("failed to uninstall: %v", err)
	}
	fmt.Fprintln(out, "Uninstalled bootnext")
	return nil
}

func installSystem(sys System, out io.Writer, state uefi.State, opts Options) error {
	var shortcut *install.Shortcut
	if opts.Shortcut {
		entry, err := state.Select(opts.Pattern)
		if err != nil {
			return err
		}
		shortcut = &install.Shortcut{
			Pattern:       opts.Pattern,
			Target:        entry.Description,
			Armed:         state.Next == entry.ID,
			TargetLoader:  entry.Path,
			DefaultLoader: defaultLoader(state),
		}
		if len(state.Order) > 0 && state.Order[0] == entry.ID {
			fmt.Fprintf(out, "Warning: \"%s\" is already first in BootOrder, so the shortcut would arm the entry that boots anyway.\n", entry.Description)
			for _, id := range state.Order[1:] {
				if other, ok := state.Entry(id); ok && other.ID != entry.ID {
					fmt.Fprintf(out, "A shortcut for the other system is probably what you want, e.g. one whose pattern matches \"%s\".\n", other.Description)
					break
				}
			}
		}
	}
	if err := sys.Install(shortcut); err != nil {
		return fmt.Errorf("failed to install: %v", err)
	}
	fmt.Fprintln(out, "Installed bootnext")
	return nil
}

// Sets BootNext and keeps it, without restarting
func arm(sys System, out io.Writer, state uefi.State, entry uefi.BootEntry, dryRun bool) error {
	if dryRun {
		fmt.Fprintf(out, "Dry run: would set BootNext to %s (%s) without rebooting\n", entry.ID, entry.Description)
		return nil
	}
	fmt.Fprintln(out, "Setting the BootNext variable...")
	if err := sys.SetBootNext(entry); err != nil {
		return fmt.Errorf("failed to set BootNext variable value: %v", err)
	}
	if err := sys.RecordChange(true, defaultLoader(state)); err != nil {
		return err
	}
	fmt.Fprintf(out, "Next boot: %s, once\n", entry.Description)
	return nil
}

// Switches the next boot between the entry and the default
func toggle(sys System, out io.Writer, state uefi.State, entry uefi.BootEntry, opts Options) error {
	armed := state.Next != entry.ID
	next := entry.Description
	if !armed {
		next = defaultTarget(state)
	}
	if opts.DryRun {
		if armed {
			fmt.Fprintf(out, "Dry run: would set BootNext to %s (%s)\n", entry.ID, entry.Description)
		} else {
			fmt.Fprintf(out, "Dry run: would clear BootNext; the next boot would follow BootOrder (%s)\n", next)
		}
		return nil
	}

	if armed {
		err := sys.SetBootNext(entry)
		if err != nil {
			return fmt.Errorf("failed to set BootNext variable value: %v", err)
		}
	} else if err := sys.ClearBootNext(); err != nil {
		return fmt.Errorf("failed to clear the BootNext variable: %v", err)
	}

	// Verify, so the shortcut never shows a state the firmware does not have
	after, err := sys.ReadState()
	if err != nil {
		return fmt.Errorf("failed to read back the BootNext variable: %v", err)
	}
	if (after.Next == entry.ID) != armed {
		return fmt.Errorf("the firmware did not take the change; BootNext is \"%s\"", after.Next)
	}
	if err := sys.RecordChange(armed, defaultLoader(after)); err != nil {
		return err
	}
	if armed {
		fmt.Fprintf(out, "Next boot: %s, once. Restart the normal way when ready.\n", next)
	} else {
		fmt.Fprintf(out, "Next boot: %s\n", next)
	}

	// The selection is committed; a refused or cancelled restart never undoes it
	if opts.GUI && sys.AskRestart(next) {
		if err := sys.Reboot(opts.Force); err != nil {
			return fmt.Errorf("failed to reboot: %v; the next boot stays %s", err, next)
		}
	}
	return nil
}

// Restarts into the entry: through the shutdown hook when it is active, else by setting BootNext now
func restart(sys System, out io.Writer, state uefi.State, entry uefi.BootEntry, opts Options) error {
	deferred := sys.HookActive()
	if opts.DryRun {
		how := "set BootNext to " + entry.ID
		if deferred {
			how = "record a request that the shutdown hook turns into BootNext " + entry.ID
		}
		fmt.Fprintf(out, "Dry run: would %s (%s), then reboot\n", how, entry.Description)
		return nil
	}

	if deferred {
		uptime, err := sys.Uptime()
		if err != nil {
			return fmt.Errorf("failed to read the system uptime: %v", err)
		}
		if err := sys.WriteRequest(request.Request{Pattern: opts.Pattern, Uptime: uptime}); err != nil {
			return fmt.Errorf("failed to record the boot request: %v", err)
		}
		fmt.Fprintln(out, "Recorded the boot request; the shutdown hook sets BootNext as the system goes down")
		fmt.Fprintln(out, "Rebooting now...")
		if err := sys.Reboot(opts.Force); err != nil {
			if dropErr := sys.RemoveRequest(); dropErr != nil {
				return fmt.Errorf("failed to reboot: %v; the request could not be dropped either: %v", err, dropErr)
			}
			return fmt.Errorf("failed to reboot: %v; the request was dropped and the boot order is unchanged", err)
		}
		return nil
	}

	fmt.Fprintln(out, "Setting the BootNext variable...")
	if err := sys.SetBootNext(entry); err != nil {
		return fmt.Errorf("failed to set BootNext variable value: %v", err)
	}
	if err := sys.RecordChange(true, defaultLoader(state)); err != nil {
		return err
	}
	if sys.GOOS() == "linux" {
		fmt.Fprintln(out, "Note: the shutdown hook is not installed, so a cancelled restart leaves BootNext set (see --install)")
	}
	fmt.Fprintln(out, "Rebooting now...")
	if err := sys.Reboot(opts.Force); err != nil {
		return fmt.Errorf("failed to reboot: %v; BootNext stays set to %s", err, entry.Description)
	}
	return nil
}

// Applies a pending request at shutdown (`--hook`, run by the systemd unit as root)
//
// It never fails the unit: whatever goes wrong, BootOrder applies and the reason is logged.
func RunHook(sys System, out io.Writer) {
	req, err := sys.ReadRequest()
	if err != nil {
		sys.RemoveRequest()
		fmt.Fprintf(out, "bootnext: %v; dropped, BootOrder applies\n", err)
		return
	}
	if req == nil {
		return
	}
	if err := sys.RemoveRequest(); err != nil {
		fmt.Fprintf(out, "bootnext: could not remove the request: %v\n", err)
	}

	now, err := sys.Uptime()
	if err != nil {
		fmt.Fprintf(out, "bootnext: could not read the uptime: %v; request dropped, BootOrder applies\n", err)
		return
	}
	age, ok := req.Age(now)
	if !ok {
		fmt.Fprintf(out, "bootnext: request for \"%s\" is %ds old (limit %ds); dropped, BootOrder applies\n", req.Pattern, age, request.MaxAge)
		return
	}

	// The request holds only the pattern; the entry is looked up again here
	state, err := sys.ReadState()
	if err != nil {
		fmt.Fprintf(out, "bootnext: could not read the boot entries: %v; BootOrder applies\n", err)
		return
	}
	entry, err := state.Select(req.Pattern)
	if err != nil {
		fmt.Fprintf(out, "bootnext: %v; BootOrder applies\n", err)
		return
	}
	if err := sys.SetBootNext(entry); err != nil {
		fmt.Fprintf(out, "bootnext: could not set BootNext=%s: %v; BootOrder applies\n", entry.ID, err)
		return
	}
	fmt.Fprintf(out, "bootnext: BootNext=%s (%s), request %ds old\n", entry.ID, entry.Description, age)
}
