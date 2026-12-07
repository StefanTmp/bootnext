package uefi

import (
	"errors"
	"os"

	"github.com/tensorworks/bootnext/internal/process"
)

// Determines whether the operating system has been booted in UEFI mode
func IsUEFIEnabled() (bool, error) {

	// Determine whether `/sys/firmware/efi` exists
	_, err := os.Stat("/sys/firmware/efi")
	notExist := errors.Is(err, os.ErrNotExist)

	// If the query failed then propagate the error
	if err != nil && !notExist {
		return false, err
	} else {
		return !notExist, nil
	}
}

// Returns the list of system tools that we require in order to interact with UEFI NVRAM variables
func RequiredTools() []string {
	return []string{"efibootmgr"}
}

// Reads the boot entries, BootCurrent, BootNext and BootOrder
func ReadState() (State, error) {

	// `-v` makes efibootmgr releases older than 18 print the device path, which holds the loader path
	output, err := process.CaptureOutput([]string{"efibootmgr", "-v"})
	if err != nil {
		return State{}, err
	}
	return parseEfibootmgr(output), nil
}

// Lists the UEFI boot entries for the host machine
func ListBootEntries() ([]BootEntry, error) {
	state, err := ReadState()
	return state.Entries, err
}

// Sets the value of the BootNext UEFI NVRAM variable
func SetBootNext(entry BootEntry) error {
	_, err := process.CaptureOutput([]string{"efibootmgr", "--quiet", "--bootnext", entry.ID})
	return err
}

// Deletes the BootNext UEFI NVRAM variable, if it is set
func ClearBootNext() error {
	state, err := ReadState()
	if err != nil || state.Next == "" {
		return err
	}
	_, err = process.CaptureOutput([]string{"efibootmgr", "--quiet", "--delete-bootnext"})
	return err
}
