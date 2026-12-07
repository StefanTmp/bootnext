package uefi

import (
	"strings"

	"github.com/tensorworks/bootnext/internal/process"
)

// Determines whether the operating system has been booted in UEFI mode
func IsUEFIEnabled() (bool, error) {

	// Use PowerShell to query the system firmware type
	output, err := process.CaptureOutput([]string{
		"powershell.exe",
		"-ExecutionPolicy", "Bypass",
		"-Command", "Write-Host $env:firmware_type",
	})
	if err != nil {
		return false, err
	}

	// Determine whether the reported firmware type is legacy BIOS or UEFI
	return strings.TrimSpace(strings.ToUpper(output)) == "UEFI", nil
}

// Returns the list of system tools that we require in order to interact with UEFI NVRAM variables
func RequiredTools() []string {
	return []string{"bcdedit"}
}

// Reads the boot entries, BootNext and BootOrder (bcdedit does not report BootCurrent)
func ReadState() (State, error) {
	output, err := process.CaptureOutput([]string{"bcdedit", "/enum", "firmware"})
	if err != nil {
		return State{}, err
	}
	return parseBcdedit(output), nil
}

// Lists the UEFI boot entries for the host machine
func ListBootEntries() ([]BootEntry, error) {
	state, err := ReadState()
	return state.Entries, err
}

// Sets the value of the BootNext UEFI NVRAM variable
func SetBootNext(entry BootEntry) error {
	_, err := process.CaptureOutput([]string{"bcdedit", "/set", "{fwbootmgr}", "bootsequence", entry.ID})
	return err
}

// Deletes the BootNext UEFI NVRAM variable, if it is set
func ClearBootNext() error {
	state, err := ReadState()
	if err != nil || state.Next == "" {
		return err
	}
	_, err = process.CaptureOutput([]string{"bcdedit", "/deletevalue", "{fwbootmgr}", "bootsequence"})
	return err
}
