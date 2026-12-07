package install

import (
	"os"
	"path/filepath"
	"testing"
)

func skipIfRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions do not stop root")
	}
}

// Makes dir read-only for the rest of the test
func readOnly(t *testing.T, dir string) {
	t.Helper()
	os.MkdirAll(dir, 0755)
	os.Chmod(dir, 0555)
	t.Cleanup(func() { os.Chmod(dir, 0755) })
}

func TestCopySelf(t *testing.T) {
	r, _ := setup(t)
	dest := filepath.Join(r, "bin", "tool")
	if copied, err := copySelf(dest); err != nil || !copied || read(dest) != "new binary" {
		t.Fatalf("first copy: %v, %v", copied, err)
	}
	// Replaced in place, without a leftover temporary file
	write(t, dest, "old")
	if copied, err := copySelf(dest); err != nil || !copied || read(dest) != "new binary" {
		t.Fatalf("replace: %v, %v", copied, err)
	}
	if _, err := os.Stat(dest + ".new"); err == nil {
		t.Error("temporary file left behind")
	}
}

func TestCopySelfErrors(t *testing.T) {
	skipIfRoot(t)
	r, _ := setup(t)

	// Unreadable source
	selfExecutable = func() (string, error) { return filepath.Join(r, "missing"), nil }
	if _, err := copySelf(filepath.Join(r, "out", "tool")); err == nil {
		t.Error("missing source accepted")
	}

	// Destination folder cannot be created or written
	_, _ = setup(t)
	locked := filepath.Join(t.TempDir(), "locked")
	readOnly(t, locked)
	if _, err := copySelf(filepath.Join(locked, "sub", "tool")); err == nil {
		t.Error("uncreatable folder accepted")
	}
	if _, err := copySelf(filepath.Join(locked, "tool")); err == nil {
		t.Error("unwritable folder accepted")
	}
}

func TestRemovalErrors(t *testing.T) {
	skipIfRoot(t)

	// The unit folder is read-only
	r, _ := setup(t)
	readOnly(t, filepath.Join(r, "etc"))
	if err := Install(nil); err == nil {
		t.Error("uncreatable unit folder ignored")
	}
	r, _ = setup(t)
	readOnly(t, filepath.Join(r, "etc/systemd/system"))
	if err := Install(nil); err == nil {
		t.Error("unwritable unit folder ignored")
	}

	// The copy fails
	r, _ = setup(t)
	readOnly(t, filepath.Join(r, "usr/local/bin"))
	if err := Install(nil); err == nil {
		t.Error("failed copy ignored")
	}

	// Uninstall cannot remove its files
	for _, p := range []string{unitPath, executablePath, "/run/bootnext/request"} {
		r, _ := setup(t)
		write(t, filepath.Join(r, p), "x")
		readOnly(t, filepath.Dir(filepath.Join(r, p)))
		if err := Uninstall(); err == nil {
			t.Errorf("%s: undeletable file ignored", p)
		}
	}
}

func TestCopySelfFailuresLeaveNoTemporaryFile(t *testing.T) {
	r, _ := setup(t)

	// Reading the source fails part-way (a folder opens but cannot be read)
	selfExecutable = func() (string, error) { return t.TempDir(), nil }
	dest := filepath.Join(r, "a", "tool")
	if _, err := copySelf(dest); err == nil {
		t.Error("unreadable source accepted")
	}
	if _, err := os.Stat(dest + ".new"); err == nil {
		t.Error("temporary file left after a failed read")
	}

	// The rename fails (the destination is a non-empty folder)
	_, _ = setup(t)
	dest = filepath.Join(r, "b", "tool")
	write(t, filepath.Join(dest, "inside"), "x")
	if _, err := copySelf(dest); err == nil {
		t.Error("failed rename accepted")
	}
	if _, err := os.Stat(dest + ".new"); err == nil {
		t.Error("temporary file left after a failed rename")
	}
}
