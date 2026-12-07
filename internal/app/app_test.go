package app

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/tensorworks/bootnext/internal/install"
	"github.com/tensorworks/bootnext/internal/request"
	"github.com/tensorworks/bootnext/internal/uefi"
)

// A fake System that records every change
type fake struct {
	goos        string
	uefi        bool
	uefiErr     error
	missingTool string
	elevated    bool
	elevateCode int
	elevateErr  error
	elevations  int

	state       uefi.State
	readErr     error
	setErr      error
	clearErr    error
	ignoreWrite bool // the firmware accepts writes but keeps its value

	hook       bool
	uptime     int64
	uptimeErr  error
	req        *request.Request
	reqReadErr error
	reqErr     error
	removeErr  error

	rebootErr error
	reboots   []bool
	recorded  []bool
	loaders   []string
	answer    bool
	asked     []string

	installed  []*install.Shortcut
	installErr error
	uninstalls int
	uninstErr  error
	recordErr  error
	calls      []string
}

func newFake() *fake {
	return &fake{
		goos: "linux", uefi: true, elevated: true, uptime: 5000,
		state: uefi.State{
			Entries: []uefi.BootEntry{
				{ID: "0000", Description: "Ubuntu", Path: `\EFI\ubuntu\shimx64.efi`},
				{ID: "0003", Description: "Windows Boot Manager", Path: `\EFI\Microsoft\Boot\bootmgfw.efi`},
				{ID: "0009", Description: "UEFI:  USB, Partition 1"},
			},
			Current: "0000",
			Order:   []string{"0003", "0000"},
		},
	}
}

func (f *fake) log(call string)            { f.calls = append(f.calls, call) }
func (f *fake) GOOS() string               { return f.goos }
func (f *fake) UEFIEnabled() (bool, error) { return f.uefi, f.uefiErr }
func (f *fake) RequiredTools() []string    { return []string{"efibootmgr"} }
func (f *fake) HasTool(tool string) bool   { return tool != f.missingTool }
func (f *fake) IsElevated() bool           { return f.elevated }
func (f *fake) RunElevated() (int, error) {
	f.elevations++
	return f.elevateCode, f.elevateErr
}
func (f *fake) ReadState() (uefi.State, error) { f.log("read"); return f.state, f.readErr }
func (f *fake) SetBootNext(e uefi.BootEntry) error {
	f.log("set " + e.ID)
	if f.setErr == nil && !f.ignoreWrite {
		f.state.Next = e.ID
	}
	return f.setErr
}
func (f *fake) ClearBootNext() error {
	f.log("clear")
	if f.clearErr == nil && !f.ignoreWrite {
		f.state.Next = ""
	}
	return f.clearErr
}
func (f *fake) Reboot(force bool) error {
	f.log("reboot")
	f.reboots = append(f.reboots, force)
	return f.rebootErr
}
func (f *fake) HookActive() bool       { return f.hook }
func (f *fake) Uptime() (int64, error) { return f.uptime, f.uptimeErr }
func (f *fake) WriteRequest(r request.Request) error {
	f.log("request " + r.Pattern)
	if f.reqErr == nil {
		f.req = &r
	}
	return f.reqErr
}
func (f *fake) ReadRequest() (*request.Request, error) { return f.req, f.reqReadErr }
func (f *fake) RemoveRequest() error {
	f.log("drop")
	if f.removeErr != nil {
		return f.removeErr
	}
	f.req = nil
	return nil
}
func (f *fake) RecordChange(armed bool, defaultLoader string) error {
	f.recorded = append(f.recorded, armed)
	f.loaders = append(f.loaders, defaultLoader)
	return f.recordErr
}
func (f *fake) AskRestart(next string) bool { f.asked = append(f.asked, next); return f.answer }
func (f *fake) Install(s *install.Shortcut) error {
	f.installed = append(f.installed, s)
	return f.installErr
}
func (f *fake) Uninstall() error { f.uninstalls++; return f.uninstErr }

func run(t *testing.T, f *fake, opts Options) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := Run(opts, f, &out)
	return out.String(), err
}

func calls(f *fake) string { return strings.Join(f.calls, ", ") }

func TestValidate(t *testing.T) {
	bad := map[string]struct {
		opts Options
		goos string
	}{
		"no pattern":             {Options{}, "linux"},
		"two modes":              {Options{List: true, Cancel: true}, "linux"},
		"cancel with pattern":    {Options{Cancel: true, Pattern: "x"}, "linux"},
		"uninstall with pattern": {Options{Uninstall: true, Pattern: "x"}, "linux"},
		"hook with pattern":      {Options{Hook: true, Pattern: "x"}, "linux"},
		"install with pattern":   {Options{Install: true, Pattern: "x"}, "windows"},
		"shortcut on linux":      {Options{Install: true, Shortcut: true, Pattern: "x"}, "linux"},
		"shortcut alone":         {Options{Shortcut: true, Pattern: "x"}, "windows"},
		"shortcut no pattern":    {Options{Install: true, Shortcut: true}, "windows"},
		"gui on linux":           {Options{GUI: true, Toggle: true, Pattern: "x"}, "linux"},
		"hook on windows":        {Options{Hook: true}, "windows"},
		"dry-run install":        {Options{Install: true, DryRun: true}, "linux"},
		"toggle no pattern":      {Options{Toggle: true}, "linux"},
	}
	for name, c := range bad {
		if err := Validate(c.opts, c.goos); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	good := map[string]struct {
		opts Options
		goos string
	}{
		"boot":             {Options{Pattern: "usb"}, "linux"},
		"list":             {Options{List: true}, "linux"},
		"list and pattern": {Options{List: true, Pattern: "usb"}, "linux"},
		"cancel":           {Options{Cancel: true}, "windows"},
		"install":          {Options{Install: true}, "linux"},
		"install shortcut": {Options{Install: true, Shortcut: true, Pattern: "ubuntu"}, "windows"},
		"toggle gui":       {Options{Toggle: true, GUI: true, Pattern: "ubuntu"}, "windows"},
		"hook":             {Options{Hook: true}, "linux"},
		"dry run":          {Options{Pattern: "usb", DryRun: true}, "windows"},
	}
	for name, c := range good {
		if err := Validate(c.opts, c.goos); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The elevation rules the README documents
func TestNeedsElevation(t *testing.T) {
	cases := []struct {
		opts Options
		goos string
		want bool
	}{
		{Options{Pattern: "usb"}, "linux", true},
		{Options{Pattern: "usb", DryRun: true}, "linux", false},
		{Options{List: true}, "linux", false},
		{Options{Hook: true}, "linux", false},
		{Options{List: true}, "windows", true},
		{Options{Pattern: "usb", DryRun: true}, "windows", true},
	}
	for _, c := range cases {
		if got := NeedsElevation(c.opts, c.goos); got != c.want {
			t.Errorf("NeedsElevation(%+v, %s) = %v", c.opts, c.goos, got)
		}
	}
}

func TestPreflight(t *testing.T) {
	f := newFake()
	f.uefi = false
	if _, err := run(t, f, Options{Pattern: "usb"}); err == nil || !strings.Contains(err.Error(), "UEFI mode") {
		t.Errorf("legacy BIOS: %v", err)
	}
	f = newFake()
	f.uefiErr = errors.New("boom")
	if _, err := run(t, f, Options{Pattern: "usb"}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("UEFI query error: %v", err)
	}
	f = newFake()
	f.missingTool = "efibootmgr"
	if _, err := run(t, f, Options{Pattern: "usb"}); err == nil || !strings.Contains(err.Error(), "efibootmgr") {
		t.Errorf("missing tool: %v", err)
	}
	f = newFake()
	f.readErr = errors.New("no access")
	if _, err := run(t, f, Options{Pattern: "usb"}); err == nil || !strings.Contains(err.Error(), "no access") {
		t.Errorf("read error: %v", err)
	}
	if _, err := run(t, newFake(), Options{Pattern: "nothing-matches"}); err == nil {
		t.Error("no match was accepted")
	}
	if _, err := run(t, newFake(), Options{}); err == nil {
		t.Error("missing pattern was accepted")
	}
}

func TestElevation(t *testing.T) {
	f := newFake()
	f.elevated = false
	f.elevateCode = 3
	_, err := run(t, f, Options{Pattern: "usb"})
	var exit ElevatedExit
	if !errors.As(err, &exit) || exit.Code != 3 || f.elevations != 1 || len(f.calls) != 0 {
		t.Errorf("relaunch: %v, %d elevations, calls %s", err, f.elevations, calls(f))
	}
	if exit.Error() == "" {
		t.Error("empty ElevatedExit message")
	}

	f = newFake()
	f.elevated = false
	f.elevateErr = errors.New("declined")
	if _, err := run(t, f, Options{Pattern: "usb"}); err == nil || !strings.Contains(err.Error(), "declined") {
		t.Errorf("declined in a terminal: %v", err)
	}

	f = newFake()
	f.goos = "windows"
	f.elevated = false
	f.elevateErr = errors.New("declined")
	if _, err := run(t, f, Options{Pattern: "ubuntu", Toggle: true, GUI: true}); err != nil || len(f.calls) != 0 {
		t.Errorf("declined in the GUI must be silent and change nothing: %v, %s", err, calls(f))
	}

	f = newFake()
	f.elevated = false
	out, err := run(t, f, Options{Pattern: "usb", NoElevate: true})
	if err != nil || f.elevations != 0 || !strings.Contains(out, "Warning: running without elevated privileges") {
		t.Errorf("--no-elevate: %v, %d elevations", err, f.elevations)
	}

	f = newFake()
	f.elevated = false
	if _, err := run(t, f, Options{List: true}); err != nil || f.elevations != 0 {
		t.Errorf("--list must not elevate under Linux: %v", err)
	}
}

// Without the shutdown hook, a restart behaves as the README describes: set BootNext, then reboot
func TestRestartDirect(t *testing.T) {
	f := newFake()
	out, err := run(t, f, Options{Pattern: "usb"})
	if err != nil || calls(f) != "read, set 0009, reboot" {
		t.Fatalf("%v; calls %s", err, calls(f))
	}
	for _, want := range []string{"Detected the following UEFI boot entries:", `Found matching boot entry: "UEFI:  USB, Partition 1"`, "Setting the BootNext variable...", "Rebooting now...", "shutdown hook is not installed"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if len(f.recorded) != 1 || !f.recorded[0] || f.reboots[0] {
		t.Errorf("recorded %v, reboots %v", f.recorded, f.reboots)
	}

	f = newFake()
	f.goos = "windows"
	out, _ = run(t, f, Options{Pattern: "usb", Force: true})
	if strings.Contains(out, "shutdown hook") || !f.reboots[0] {
		t.Errorf("windows: hook note or force lost:\n%s", out)
	}

	f = newFake()
	f.setErr = errors.New("denied")
	if _, err := run(t, f, Options{Pattern: "usb"}); err == nil || len(f.reboots) != 0 {
		t.Errorf("a failed write must not reboot: %v", err)
	}

	f = newFake()
	f.rebootErr = errors.New("inhibited")
	if _, err := run(t, f, Options{Pattern: "usb"}); err == nil || !strings.Contains(err.Error(), "BootNext stays set") {
		t.Errorf("refused reboot: %v", err)
	}

	f = newFake()
	f.recordErr = errors.New("shortcut")
	if _, err := run(t, f, Options{Pattern: "usb"}); err == nil || len(f.reboots) != 0 {
		t.Errorf("record error: %v", err)
	}
}

// With the shutdown hook, the restart records a request instead of setting BootNext
func TestRestartDeferred(t *testing.T) {
	f := newFake()
	f.hook = true
	_, err := run(t, f, Options{Pattern: "windows", Force: true})
	if err != nil || calls(f) != "read, request windows, reboot" {
		t.Fatalf("%v; calls %s", err, calls(f))
	}
	if f.req == nil || f.req.Uptime != 5000 || !f.reboots[0] || f.state.Next != "" {
		t.Errorf("request %+v, reboots %v, BootNext %q", f.req, f.reboots, f.state.Next)
	}

	f = newFake()
	f.hook = true
	f.rebootErr = errors.New("inhibited")
	_, err = run(t, f, Options{Pattern: "windows"})
	if err == nil || f.req != nil || !strings.Contains(err.Error(), "request was dropped") {
		t.Errorf("a refused restart must drop the request: %v, %+v", err, f.req)
	}

	f = newFake()
	f.hook = true
	f.uptimeErr = errors.New("no /proc")
	if _, err := run(t, f, Options{Pattern: "windows"}); err == nil || len(f.reboots) != 0 {
		t.Errorf("uptime error: %v", err)
	}

	f = newFake()
	f.hook = true
	f.reqErr = errors.New("read-only")
	if _, err := run(t, f, Options{Pattern: "windows"}); err == nil || len(f.reboots) != 0 {
		t.Errorf("request write error: %v", err)
	}
}

func TestDryRun(t *testing.T) {
	for _, hook := range []bool{false, true} {
		f := newFake()
		f.hook = hook
		out, err := run(t, f, Options{Pattern: "uefi", DryRun: true})
		if err != nil || calls(f) != "read" || !strings.Contains(out, "Dry run: would") || !strings.Contains(out, "0009") {
			t.Errorf("hook %v: %v; calls %s\n%s", hook, err, calls(f), out)
		}
	}
	f := newFake()
	out, _ := run(t, f, Options{Pattern: "usb", DryRun: true, NoReboot: true})
	if calls(f) != "read" || !strings.Contains(out, "without rebooting") {
		t.Errorf("dry run --no-reboot: %s\n%s", calls(f), out)
	}
}

func TestNoReboot(t *testing.T) {
	f := newFake()
	f.hook = true // --no-reboot sets BootNext at once, as documented, hook or not
	out, err := run(t, f, Options{Pattern: "usb", NoReboot: true})
	if err != nil || calls(f) != "read, set 0009" || len(f.reboots) != 0 || !strings.Contains(out, "Next boot: UEFI:  USB, Partition 1, once") {
		t.Errorf("%v; calls %s\n%s", err, calls(f), out)
	}
	f = newFake()
	f.setErr = errors.New("denied")
	if _, err := run(t, f, Options{Pattern: "usb", NoReboot: true}); err == nil {
		t.Error("write error ignored")
	}
	f = newFake()
	f.recordErr = errors.New("shortcut")
	if _, err := run(t, f, Options{Pattern: "usb", NoReboot: true}); err == nil {
		t.Error("record error ignored")
	}
}

func TestToggle(t *testing.T) {
	// Arm, then disarm
	f := newFake()
	f.goos = "windows"
	out, err := run(t, f, Options{Pattern: "ubuntu", Toggle: true})
	if err != nil || f.state.Next != "0000" || calls(f) != "read, set 0000, read" || len(f.reboots) != 0 {
		t.Fatalf("arm: %v; calls %s", err, calls(f))
	}
	if !strings.Contains(out, "Next boot: Ubuntu, once") || len(f.recorded) != 1 || !f.recorded[0] {
		t.Errorf("arm output/record: %v\n%s", f.recorded, out)
	}
	f.calls = nil
	out, err = run(t, f, Options{Pattern: "ubuntu", Toggle: true})
	if err != nil || f.state.Next != "" || calls(f) != "read, clear, read" {
		t.Fatalf("disarm: %v; calls %s", err, calls(f))
	}
	if !strings.Contains(out, "Next boot: Windows Boot Manager") || f.recorded[1] {
		t.Errorf("disarm output/record: %v\n%s", f.recorded, out)
	}

	// BootNext pointing elsewhere: toggle arms the target
	f = newFake()
	f.state.Next = "0009"
	run(t, f, Options{Pattern: "ubuntu", Toggle: true})
	if f.state.Next != "0000" {
		t.Errorf("BootNext elsewhere: now %q", f.state.Next)
	}

	// Dry runs change nothing
	for _, next := range []string{"", "0000"} {
		f = newFake()
		f.state.Next = next
		out, _ := run(t, f, Options{Pattern: "ubuntu", Toggle: true, DryRun: true})
		if calls(f) != "read" || !strings.Contains(out, "Dry run") {
			t.Errorf("dry run from %q: %s", next, calls(f))
		}
	}

	// A write the firmware does not keep is reported and not recorded
	f = newFake()
	f.ignoreWrite = true
	if _, err := run(t, f, Options{Pattern: "ubuntu", Toggle: true}); err == nil || len(f.recorded) != 0 {
		t.Errorf("unverified write: %v, recorded %v", err, f.recorded)
	}

	// Errors
	for name, mutate := range map[string]func(*fake){
		"set":    func(f *fake) { f.setErr = errors.New("x") },
		"clear":  func(f *fake) { f.state.Next = "0000"; f.clearErr = errors.New("x") },
		"record": func(f *fake) { f.recordErr = errors.New("x") },
	} {
		f = newFake()
		mutate(f)
		if _, err := run(t, f, Options{Pattern: "ubuntu", Toggle: true}); err == nil {
			t.Errorf("%s error ignored", name)
		}
	}
	f = newFake()
	f.readErr = nil
	count := 0
	g := &readFailsSecond{fake: f, count: &count}
	var buf bytes.Buffer
	if err := Run(Options{Pattern: "ubuntu", Toggle: true}, g, &buf); err == nil {
		t.Error("read-back error ignored")
	}
}

// Fails the second ReadState, the read-back after a toggle
type readFailsSecond struct {
	*fake
	count *int
}

func (r *readFailsSecond) ReadState() (uefi.State, error) {
	*r.count++
	if *r.count == 2 {
		return uefi.State{}, errors.New("gone")
	}
	return r.fake.ReadState()
}

// The shortcut: the restart question comes after the change is committed, and its answer never undoes it
func TestToggleGUI(t *testing.T) {
	for _, initial := range []string{"", "0000"} {
		for _, choice := range []string{"no", "yes", "failure"} {
			f := newFake()
			f.goos = "windows"
			f.state.Next = initial
			f.answer = choice != "no"
			if choice == "failure" {
				f.rebootErr = errors.New("refused")
			}
			_, err := run(t, f, Options{Pattern: "ubuntu", Toggle: true, GUI: true})

			want, next := "0000", "Ubuntu"
			if initial == "0000" {
				want, next = "", "Windows Boot Manager"
			}
			if f.state.Next != want {
				t.Errorf("%q/%s: BootNext %q, want %q", initial, choice, f.state.Next, want)
			}
			if len(f.asked) != 1 || f.asked[0] != next {
				t.Errorf("%q/%s: asked %v, want %q", initial, choice, f.asked, next)
			}
			if len(f.reboots) != map[bool]int{false: 0, true: 1}[f.answer] || (len(f.reboots) == 1 && f.reboots[0]) {
				t.Errorf("%q/%s: reboots %v", initial, choice, f.reboots)
			}
			if (err != nil) != (choice == "failure") || (err != nil && !strings.Contains(err.Error(), "next boot stays "+next)) {
				t.Errorf("%q/%s: err %v", initial, choice, err)
			}
		}
	}

	// A failed change never asks or restarts
	f := newFake()
	f.goos = "windows"
	f.setErr = errors.New("denied")
	f.answer = true
	if _, err := run(t, f, Options{Pattern: "ubuntu", Toggle: true, GUI: true}); err == nil || len(f.asked) != 0 || len(f.reboots) != 0 {
		t.Errorf("failed change: %v, asked %v, reboots %v", err, f.asked, f.reboots)
	}

	// Without --gui, toggle never asks
	f = newFake()
	f.answer = true
	run(t, f, Options{Pattern: "ubuntu", Toggle: true})
	if len(f.asked) != 0 || len(f.reboots) != 0 {
		t.Errorf("terminal toggle asked or restarted")
	}
}

func TestCancel(t *testing.T) {
	f := newFake()
	f.state.Next = "0000"
	f.req = &request.Request{Pattern: "ubuntu", Uptime: 1}
	out, err := run(t, f, Options{Cancel: true})
	if err != nil || f.state.Next != "" || f.req != nil || len(f.recorded) != 1 || f.recorded[0] {
		t.Fatalf("%v, next %q, req %+v, recorded %v", err, f.state.Next, f.req, f.recorded)
	}
	for _, want := range []string{"Dropped the pending request", "Cleared BootNext (was Ubuntu)", "Next boot: Windows Boot Manager"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}

	f = newFake()
	out, _ = run(t, f, Options{Cancel: true})
	if strings.Contains(calls(f), "clear") || !strings.Contains(out, "BootNext was not set") || strings.Contains(out, "Dropped") {
		t.Errorf("nothing to cancel: %s\n%s", calls(f), out)
	}

	f = newFake()
	f.state.Next = "0000"
	f.clearErr = errors.New("x")
	if _, err := run(t, f, Options{Cancel: true}); err == nil {
		t.Error("clear error ignored")
	}
	f = newFake()
	f.recordErr = errors.New("x")
	if _, err := run(t, f, Options{Cancel: true}); err == nil {
		t.Error("record error ignored")
	}
}

func TestList(t *testing.T) {
	f := newFake()
	f.state.Next = "0009"
	f.hook = true
	f.req = &request.Request{Pattern: "windows", Uptime: 4990}
	out, err := run(t, f, Options{List: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Detected the following UEFI boot entries:",
		`- ID: "0000", Description: "Ubuntu", Path: "\EFI\ubuntu\shimx64.efi" (current)`,
		`- ID: "0009", Description: "UEFI:  USB, Partition 1" (next)`,
		"BootOrder: 0003 (Windows Boot Manager), 0000 (Ubuntu)",
		"BootNext: 0009 (UEFI:  USB, Partition 1), once",
		"Shutdown hook: active",
		`Pending request: "windows", made 10s ago`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if calls(f) != "read" {
		t.Errorf("--list changed something: %s", calls(f))
	}

	f = newFake()
	out, _ = run(t, f, Options{List: true})
	for _, want := range []string{"BootNext: not set; the next boot follows BootOrder (Windows Boot Manager)", "Shutdown hook: not installed", "Pending request: none"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}

	f = newFake()
	f.reqReadErr = errors.New("garbled")
	out, _ = run(t, f, Options{List: true})
	if !strings.Contains(out, "Pending request: unreadable: garbled") {
		t.Errorf("unreadable request:\n%s", out)
	}

	f = newFake()
	f.goos = "windows"
	f.state.Order = nil
	f.state.Next = "FFFF"
	out, _ = run(t, f, Options{List: true})
	if strings.Contains(out, "Shutdown hook") || !strings.Contains(out, "BootNext: FFFF (FFFF), once") {
		t.Errorf("windows list:\n%s", out)
	}
	if defaultTarget(uefi.State{}) != "the default boot entry" {
		t.Error("defaultTarget without BootOrder")
	}
}

func TestInstall(t *testing.T) {
	f := newFake()
	if _, err := run(t, f, Options{Install: true}); err != nil || len(f.installed) != 1 || f.installed[0] != nil {
		t.Errorf("plain install: %v, %v", err, f.installed)
	}

	f = newFake()
	f.goos = "windows"
	f.state.Next = "0000"
	if _, err := run(t, f, Options{Install: true, Shortcut: true, Pattern: "ubuntu"}); err != nil {
		t.Fatal(err)
	}
	if s := f.installed[0]; s == nil || s.Pattern != "ubuntu" || s.Target != "Ubuntu" || !s.Armed ||
		s.TargetLoader != `\EFI\ubuntu\shimx64.efi` || s.DefaultLoader != `\EFI\Microsoft\Boot\bootmgfw.efi` {
		t.Errorf("shortcut %+v", f.installed[0])
	}

	// Without BootOrder, or with a BootOrder entry that is not listed, the default's loader is unknown
	for _, order := range [][]string{nil, {"FFFF"}} {
		f = newFake()
		f.goos = "windows"
		f.state.Order = order
		run(t, f, Options{Install: true, Shortcut: true, Pattern: "ubuntu"})
		if s := f.installed[0]; s.DefaultLoader != "" || s.Armed {
			t.Errorf("order %v: shortcut %+v", order, s)
		}
	}

	f = newFake()
	f.goos = "windows"
	if _, err := run(t, f, Options{Install: true, Shortcut: true, Pattern: "macos"}); err == nil || len(f.installed) != 0 {
		t.Errorf("unmatched shortcut pattern: %v", err)
	}

	f = newFake()
	f.installErr = errors.New("read-only")
	if _, err := run(t, f, Options{Install: true}); err == nil {
		t.Error("install error ignored")
	}
}

func TestUninstall(t *testing.T) {
	f := newFake()
	f.state.Next = "0000"
	f.req = &request.Request{Pattern: "x"}
	if _, err := run(t, f, Options{Uninstall: true}); err != nil || f.uninstalls != 1 || f.state.Next != "" || f.req != nil {
		t.Errorf("%v, uninstalls %d, next %q, req %+v", err, f.uninstalls, f.state.Next, f.req)
	}
	f = newFake()
	f.clearErr = errors.New("x")
	if _, err := run(t, f, Options{Uninstall: true}); err == nil || f.uninstalls != 0 {
		t.Error("clear error ignored")
	}
	f = newFake()
	f.uninstErr = errors.New("x")
	if _, err := run(t, f, Options{Uninstall: true}); err == nil {
		t.Error("uninstall error ignored")
	}
}

func TestHook(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*fake)
		wantSet string
		wantLog string
	}{
		{"no request", func(f *fake) {}, "", ""},
		{"fresh request", func(f *fake) { f.req = &request.Request{Pattern: "windows", Uptime: 4900} }, "0003", "BootNext=0003 (Windows Boot Manager), request 100s old"},
		{"stale request", func(f *fake) { f.req = &request.Request{Pattern: "windows", Uptime: 4000} }, "", "1000s old (limit 600s); dropped"},
		{"future request", func(f *fake) { f.req = &request.Request{Pattern: "windows", Uptime: 9000} }, "", "dropped"},
		{"malformed", func(f *fake) { f.reqReadErr = errors.New("malformed request") }, "", "malformed request; dropped"},
		{"no match", func(f *fake) { f.req = &request.Request{Pattern: "macos", Uptime: 4900} }, "", "could not find"},
		{"read error", func(f *fake) {
			f.req = &request.Request{Pattern: "windows", Uptime: 4900}
			f.readErr = errors.New("efivars")
		}, "", "could not read the boot entries"},
		{"set error", func(f *fake) { f.req = &request.Request{Pattern: "windows", Uptime: 4900}; f.setErr = errors.New("ro") }, "", "could not set BootNext=0003"},
		{"uptime error", func(f *fake) {
			f.req = &request.Request{Pattern: "windows", Uptime: 4900}
			f.uptimeErr = errors.New("x")
		}, "", "could not read the uptime"},
	}
	for _, c := range cases {
		f := newFake()
		f.elevated = false // the hook never elevates
		c.mutate(f)
		out, err := run(t, f, Options{Hook: true})
		if err != nil || f.elevations != 0 {
			t.Errorf("%s: %v, elevations %d", c.name, err, f.elevations)
		}
		if f.state.Next != c.wantSet && !(c.name == "set error") {
			t.Errorf("%s: BootNext %q, want %q", c.name, f.state.Next, c.wantSet)
		}
		if c.wantLog == "" && out != "" || !strings.Contains(out, c.wantLog) {
			t.Errorf("%s: log %q, want %q", c.name, out, c.wantLog)
		}
		if f.req != nil {
			t.Errorf("%s: request left behind", c.name)
		}
	}
}

// A request that cannot be removed is reported, never ignored
func TestRemoveRequestErrors(t *testing.T) {
	f := newFake()
	f.removeErr = errors.New("ro")
	if _, err := run(t, f, Options{Cancel: true}); err == nil {
		t.Error("cancel ignored the error")
	}
	f = newFake()
	f.removeErr = errors.New("ro")
	if _, err := run(t, f, Options{Uninstall: true}); err == nil || f.uninstalls != 0 {
		t.Error("uninstall ignored the error")
	}
	f = newFake()
	f.hook = true
	f.rebootErr = errors.New("inhibited")
	f.removeErr = errors.New("ro")
	if _, err := run(t, f, Options{Pattern: "windows"}); err == nil || !strings.Contains(err.Error(), "could not be dropped") {
		t.Errorf("refused restart with a stuck request: %v", err)
	}
	f = newFake()
	f.req = &request.Request{Pattern: "windows", Uptime: 4900}
	f.removeErr = errors.New("ro")
	out, _ := run(t, f, Options{Hook: true})
	if !strings.Contains(out, "could not remove the request") || f.state.Next != "0003" {
		t.Errorf("hook with a stuck request: %q, BootNext %q", out, f.state.Next)
	}
}

const (
	windowsLoader = `\EFI\Microsoft\Boot\bootmgfw.efi`
	ubuntuLoader  = `\EFI\ubuntu\shimx64.efi`
)

// Every recorded change carries the loader of the BootOrder default, so the shortcut's default icon
// follows BootOrder even when Windows reorders it between changes
func TestRecordedDefaultLoader(t *testing.T) {
	for name, opts := range map[string]Options{
		"cancel":    {Cancel: true},
		"no-reboot": {Pattern: "usb", NoReboot: true},
		"restart":   {Pattern: "usb"},
		"toggle":    {Pattern: "usb", Toggle: true},
	} {
		f := newFake()
		f.goos = "windows"
		if _, err := run(t, f, opts); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(f.loaders) != 1 || f.loaders[0] != windowsLoader {
			t.Errorf("%s: recorded default loaders %q", name, f.loaders)
		}
	}

	// Linux primary
	f := newFake()
	f.goos = "windows"
	f.state.Order = []string{"0000", "0003"}
	run(t, f, Options{Pattern: "windows", Toggle: true})
	if f.loaders[0] != ubuntuLoader {
		t.Errorf("Linux primary: recorded %q", f.loaders)
	}

	// No BootOrder, or a BootOrder entry that is not listed: unknown
	for _, order := range [][]string{nil, {"FFFF"}} {
		f = newFake()
		f.state.Order = order
		run(t, f, Options{Cancel: true})
		if f.loaders[0] != "" {
			t.Errorf("order %v: recorded %q", order, f.loaders)
		}
	}
}

// The toggle records the default as the firmware reports it after the change
func TestToggleRecordsDefaultAfterChange(t *testing.T) {
	f := newFake()
	f.goos = "windows"
	g := &reorderOnSecondRead{fake: f}
	var out bytes.Buffer
	if err := Run(Options{Pattern: "ubuntu", Toggle: true}, g, &out); err != nil {
		t.Fatal(err)
	}
	if len(f.loaders) != 1 || f.loaders[0] != ubuntuLoader {
		t.Errorf("recorded %q, want the reordered default", f.loaders)
	}
}

// Moves Ubuntu first in BootOrder before the second ReadState, the read-back after a toggle
type reorderOnSecondRead struct {
	*fake
	reads int
}

func (r *reorderOnSecondRead) ReadState() (uefi.State, error) {
	r.reads++
	if r.reads == 2 {
		r.fake.state.Order = []string{"0000", "0003"}
	}
	return r.fake.ReadState()
}

// A shortcut for the entry BootOrder already starts would arm nothing new
func TestInstallWarnsWhenTargetIsDefault(t *testing.T) {
	f := newFake()
	f.goos = "windows"
	f.state.Order = []string{"0000", "0003"} // Linux primary
	out, err := run(t, f, Options{Install: true, Shortcut: true, Pattern: "ubuntu"})
	if err != nil || len(f.installed) != 1 {
		t.Fatalf("the warning must not stop the install: %v", err)
	}
	for _, want := range []string{`Warning: "Ubuntu" is already first in BootOrder`, `matches "Windows Boot Manager"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if s := f.installed[0]; s.DefaultLoader != ubuntuLoader || s.TargetLoader != ubuntuLoader {
		t.Errorf("shortcut %+v", s)
	}

	// Only the target in BootOrder: warn, but there is nothing to suggest
	f = newFake()
	f.goos = "windows"
	f.state.Order = []string{"0000", "0000"}
	out, _ = run(t, f, Options{Install: true, Shortcut: true, Pattern: "ubuntu"})
	if !strings.Contains(out, "Warning:") || strings.Contains(out, "probably what you want") {
		t.Errorf("no other entry:\n%s", out)
	}

	// The usual case, a shortcut for the other system: no warning
	f = newFake()
	f.goos = "windows"
	out, _ = run(t, f, Options{Install: true, Shortcut: true, Pattern: "ubuntu"})
	if strings.Contains(out, "Warning") {
		t.Errorf("warned for a non-default target:\n%s", out)
	}
	f = newFake()
	f.goos = "windows"
	f.state.Order = []string{"0000", "0003"}
	out, _ = run(t, f, Options{Install: true, Shortcut: true, Pattern: "windows"})
	if strings.Contains(out, "Warning") {
		t.Errorf("warned for Windows on a Linux-primary machine:\n%s", out)
	}
}
