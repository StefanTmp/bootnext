package desktop

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tensorworks/bootnext/internal/icons"
)

func TestMarker(t *testing.T) {
	boot := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	cases := map[string]bool{
		formatMarker(boot.Add(-time.Hour)):                                false, // armed before this boot: spent by it
		formatMarker(boot):                                                true,
		formatMarker(boot.Add(3 * time.Second)):                           true, // a click right after startup stands
		formatMarker(boot.In(time.FixedZone("X", 3600)).Add(time.Minute)): true,
		"":                  false,
		"armed=yesterday\n": false,
	}
	for content, want := range cases {
		if got := markerArmed(content, boot); got != want {
			t.Errorf("markerArmed(%q) = %v, want %v", content, got, want)
		}
	}
	if !strings.HasPrefix(formatMarker(boot), "armed=2026-12-07T08:00:00Z") {
		t.Errorf("formatMarker = %q", formatMarker(boot))
	}
}

func TestIconAndShortcutText(t *testing.T) {
	k := Kinds{Default: icons.Linux, Armed: icons.Windows}
	if got := iconFor(`dir`, true, k); !strings.HasSuffix(got, "armed-windows.ico,0") {
		t.Errorf("armed icon %q", got)
	}
	if got := iconFor(`dir`, false, k); !strings.HasSuffix(got, "default-linux.ico,0") {
		t.Errorf("default icon %q", got)
	}
	if got := toggleArguments("ubuntu"); got != "ubuntu --toggle --gui" {
		t.Errorf("arguments %q", got)
	}
	if got := toggleArguments("Boot Manager"); got != `"Boot Manager" --toggle --gui` {
		t.Errorf("arguments %q", got)
	}
	if !strings.Contains(toggleDescription("Ubuntu"), "Ubuntu (once)") {
		t.Error("description lacks the target")
	}
}

func TestQuoteArg(t *testing.T) {
	cases := map[string]string{
		"":             `""`,
		"ubuntu":       "ubuntu",
		`\\EFI\\ubu`:   `\\EFI\\ubu`,
		"a b":          `"a b"`,
		`say "hi"`:     `"say \"hi\""`,
		`tab	x`:        "\"tab\tx\"",
		`trailing\ x\`: `"trailing\ x\\"`,
		`a\"b c`:       `"a\\\"b c"`,
	}
	for in, want := range cases {
		if got := quoteArg(in); got != want {
			t.Errorf("quoteArg(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResetLoop(t *testing.T) {
	// Settles after one write when the marker does not change
	writes, pauses := []bool{}, 0
	resetLoop(func() bool { return true }, func(a bool) error { writes = append(writes, a); return nil }, func() { pauses++ })
	if len(writes) != 1 || !writes[0] || pauses != 0 {
		t.Errorf("stable: writes %v, pauses %d", writes, pauses)
	}

	// A click lands during the first write: the icon is written again to match
	reads := []bool{false, true, true, true}
	i := 0
	writes = nil
	resetLoop(func() bool { r := reads[i]; i++; return r }, func(a bool) error { writes = append(writes, a); return nil }, func() {})
	if len(writes) != 2 || writes[0] || !writes[1] {
		t.Errorf("click during reset: writes %v", writes)
	}

	// A failing write is retried after a pause, at most five times
	attempts, pauses := 0, 0
	resetLoop(func() bool { return false }, func(bool) error { attempts++; return errors.New("busy") }, func() { pauses++ })
	if attempts != 5 || pauses != 5 {
		t.Errorf("failing writes: %d attempts, %d pauses", attempts, pauses)
	}
}

func TestKinds(t *testing.T) {
	k := Kinds{Default: icons.Windows, Armed: icons.Linux}
	if got := formatKinds(k); got != "default=windows\narmed=linux\n" {
		t.Errorf("formatKinds = %q", got)
	}
	if got := parseKinds(formatKinds(k)); got != k {
		t.Errorf("round trip = %+v", got)
	}
	if got := parseKinds("armed=linux\r\ndefault=windows\r\n"); got != k {
		t.Errorf("CRLF, reordered = %+v", got)
	}
	// A missing or damaged file gives the neutral icons, never an error
	for _, content := range []string{"", "garbage", "default=macos\n"} {
		if got := parseKinds(content); got != (Kinds{}) {
			t.Errorf("parseKinds(%q) = %+v", content, got)
		}
	}
}

// After a Windows update moves Windows Boot Manager first, the next change redraws the default as W
func TestWithDefaultLoader(t *testing.T) {
	k := Kinds{Default: icons.Linux, Armed: icons.Windows}
	got := k.withDefaultLoader(`\EFI\Microsoft\Boot\bootmgfw.efi`)
	if got != (Kinds{Default: icons.Windows, Armed: icons.Windows}) {
		t.Errorf("got %+v", got)
	}
	if k.withDefaultLoader("").Default != icons.Other {
		t.Error("an unknown default must give the neutral icon")
	}
}

func TestShortcutNamesNameTheTool(t *testing.T) {
	for _, name := range []string{ShortcutName, LogonName} {
		if !strings.HasPrefix(name, "bootnext ") || !strings.HasSuffix(name, ".lnk") {
			t.Errorf("%q should start with \"bootnext \" and end with .lnk", name)
		}
	}
	if ShortcutName == "Next boot.lnk" {
		t.Error("the shortcut must not use the generic name Next boot.lnk")
	}
}
