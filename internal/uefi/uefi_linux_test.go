package uefi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Puts a fake efibootmgr first on PATH: it logs its arguments and prints the given output
func fakeEfibootmgr(t *testing.T, output string, exitCode int) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	out := filepath.Join(dir, "out")
	os.WriteFile(out, []byte(output), 0644)
	script := "#!/bin/sh\necho \"$*\" >>" + log + "\ncat " + out + "\nexit " + string(rune('0'+exitCode)) + "\n"
	os.WriteFile(filepath.Join(dir, "efibootmgr"), []byte(script), 0755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return log
}

func logged(log string) string {
	data, _ := os.ReadFile(log)
	return strings.TrimSpace(string(data))
}

func TestLinuxCommands(t *testing.T) {
	log := fakeEfibootmgr(t, efibootmgrOutput, 0)
	state, err := ReadState()
	if err != nil || state.Next != "000A" || len(state.Entries) != 4 {
		t.Fatalf("ReadState: %+v, %v", state, err)
	}
	if err := SetBootNext(BootEntry{ID: "0003"}); err != nil {
		t.Fatal(err)
	}
	if err := ClearBootNext(); err != nil {
		t.Fatal(err)
	}
	if got := logged(log); got != "-v\n--quiet --bootnext 0003\n-v\n--quiet --delete-bootnext" {
		t.Errorf("calls:\n%s", got)
	}
	if tools := RequiredTools(); len(tools) != 1 || tools[0] != "efibootmgr" {
		t.Errorf("RequiredTools() = %v", tools)
	}
}

func TestClearBootNextWhenUnset(t *testing.T) {
	log := fakeEfibootmgr(t, strings.Replace(efibootmgrOutput, "BootNext: 000A\n", "", 1), 0)
	if err := ClearBootNext(); err != nil {
		t.Fatal(err)
	}
	if got := logged(log); got != "-v" {
		t.Errorf("cleared an unset BootNext: %s", got)
	}
}

func TestLinuxCommandFailures(t *testing.T) {
	fakeEfibootmgr(t, "EFI variables are not supported on this system.\n", 2)
	if _, err := ReadState(); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Errorf("ReadState: %v", err)
	}
	if err := SetBootNext(BootEntry{ID: "0003"}); err == nil {
		t.Error("SetBootNext ignored the failure")
	}
	if err := ClearBootNext(); err == nil {
		t.Error("ClearBootNext ignored the failure")
	}
}

func TestIsUEFIEnabled(t *testing.T) {
	_, statErr := os.Stat("/sys/firmware/efi")
	enabled, err := IsUEFIEnabled()
	if err != nil || enabled != (statErr == nil) {
		t.Errorf("IsUEFIEnabled() = %v, %v", enabled, err)
	}
}
