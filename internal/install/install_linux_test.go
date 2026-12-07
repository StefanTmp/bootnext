package install

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type recorder struct {
	commands []string
	fail     map[string]bool
}

// Points the package at a temporary root with a fake executable and a recording command runner
func setup(t *testing.T) (string, *recorder) {
	t.Helper()
	dir := t.TempDir()
	self := filepath.Join(dir, "build", "bootnext")
	os.MkdirAll(filepath.Dir(self), 0755)
	os.WriteFile(self, []byte("new binary"), 0755)

	rec := &recorder{fail: map[string]bool{}}
	oldRoot, oldRun, oldSelf := root, runCommand, selfExecutable
	root = filepath.Join(dir, "root")
	runCommand = func(command ...string) error {
		line := strings.Join(command, " ")
		rec.commands = append(rec.commands, line)
		if rec.fail[line] {
			return errors.New("failed: " + line)
		}
		return nil
	}
	selfExecutable = func() (string, error) { return self, nil }
	t.Cleanup(func() { root, runCommand, selfExecutable = oldRoot, oldRun, oldSelf })
	return root, rec
}

func write(t *testing.T, p, content string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0755)
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func read(p string) string {
	data, _ := os.ReadFile(p)
	return string(data)
}

func TestInstallFresh(t *testing.T) {
	r, rec := setup(t)
	if err := Install(nil); err != nil {
		t.Fatal(err)
	}
	if read(filepath.Join(r, executablePath)) != "new binary" {
		t.Error("executable not copied")
	}
	if info, _ := os.Stat(filepath.Join(r, executablePath)); info.Mode().Perm() != 0755 {
		t.Errorf("executable mode %v", info.Mode())
	}
	unit := read(filepath.Join(r, unitPath))
	if !strings.Contains(unit, "ExecStop=/usr/local/bin/bootnext --hook") || !strings.Contains(unit, "TimeoutStopSec=10s") {
		t.Errorf("unit file:\n%s", unit)
	}
	want := "systemctl daemon-reload|systemctl enable bootnext-hook.service|systemctl start bootnext-hook.service"
	if got := strings.Join(rec.commands, "|"); got != want {
		t.Errorf("commands %s", got)
	}
	for _, c := range rec.commands {
		if strings.Contains(c, "restart") {
			t.Error("the hook unit must never be restarted")
		}
	}
}

func TestInstallErrors(t *testing.T) {
	if err := Install(&Shortcut{Pattern: "x"}); err == nil {
		t.Error("accepted a shortcut under Linux")
	}
	for _, failing := range []string{"systemctl daemon-reload", "systemctl enable bootnext-hook.service", "systemctl start bootnext-hook.service"} {
		_, rec := setup(t)
		rec.fail[failing] = true
		if err := Install(nil); err == nil {
			t.Errorf("%s: failure ignored", failing)
		}
	}
	_, _ = setup(t)
	selfExecutable = func() (string, error) { return "", errors.New("no self") }
	if err := Install(nil); err == nil {
		t.Error("missing executable ignored")
	}
}

func TestInstallOverItself(t *testing.T) {
	r, _ := setup(t)
	installed := filepath.Join(r, executablePath)
	write(t, installed, "installed")
	selfExecutable = func() (string, error) { return installed, nil }
	if err := Install(nil); err != nil {
		t.Fatal(err)
	}
	if read(installed) != "installed" {
		t.Error("the running executable was rewritten")
	}
}

func TestUninstall(t *testing.T) {
	r, rec := setup(t)
	if err := Install(nil); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(r, "/run/bootnext/request"), "uptime=1\npattern=x\n")
	rec.commands = nil
	if err := Uninstall(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{executablePath, unitPath, "/run/bootnext/request"} {
		if _, err := os.Stat(filepath.Join(r, p)); err == nil {
			t.Errorf("%s still present", p)
		}
	}
	if got := strings.Join(rec.commands, "|"); got != "systemctl disable --now bootnext-hook.service|systemctl daemon-reload" {
		t.Errorf("commands %s", got)
	}

	// Nothing installed: nothing to do
	rec.commands = nil
	if err := Uninstall(); err != nil || len(rec.commands) != 0 {
		t.Errorf("second uninstall: %v, %v", err, rec.commands)
	}
}

func TestUninstallErrors(t *testing.T) {
	for _, failing := range []string{"systemctl disable --now bootnext-hook.service", "systemctl daemon-reload"} {
		r, rec := setup(t)
		write(t, filepath.Join(r, unitPath), "[Unit]")
		rec.fail[failing] = true
		if err := Uninstall(); err == nil {
			t.Errorf("%s: failure ignored", failing)
		}
	}
}

func TestHookActive(t *testing.T) {
	_, rec := setup(t)
	if !HookActive() {
		t.Error("active unit reported inactive")
	}
	rec.fail["systemctl is-active --quiet bootnext-hook.service"] = true
	if HookActive() {
		t.Error("inactive unit reported active")
	}
	if Executable() != "/usr/local/bin/bootnext" {
		t.Error("Executable()")
	}
}
