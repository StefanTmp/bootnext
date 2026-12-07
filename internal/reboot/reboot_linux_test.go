package reboot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Puts fake commands first on PATH (and nothing else): each logs its name and arguments
func fakeCommands(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	for _, name := range names {
		script := "#!/bin/sh\necho \"" + name + " $*\" >>" + log + "\n"
		os.WriteFile(filepath.Join(dir, name), []byte(script), 0755)
	}
	t.Setenv("PATH", dir)
	return log
}

func logged(log string) string {
	data, _ := os.ReadFile(log)
	return strings.TrimSpace(string(data))
}

func TestRebootSystemctl(t *testing.T) {
	log := fakeCommands(t, "systemctl", "reboot")
	if err := Reboot(false); err != nil {
		t.Fatal(err)
	}
	if err := Reboot(true); err != nil {
		t.Fatal(err)
	}
	if got := logged(log); got != "systemctl reboot\nsystemctl reboot --ignore-inhibitors" {
		t.Errorf("calls:\n%s", got)
	}
}

func TestRebootWithoutSystemd(t *testing.T) {
	log := fakeCommands(t, "reboot")
	if err := Reboot(true); err != nil {
		t.Fatal(err)
	}
	if got := logged(log); got != "reboot" {
		t.Errorf("calls:\n%s", got)
	}
}

func TestRebootRefused(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "systemctl"), []byte("#!/bin/sh\necho inhibited >&2\nexit 1\n"), 0755)
	t.Setenv("PATH", dir)
	if err := Reboot(false); err == nil || !strings.Contains(err.Error(), "inhibited") {
		t.Errorf("Reboot: %v", err)
	}
}
