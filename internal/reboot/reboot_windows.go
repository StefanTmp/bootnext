package reboot

import "github.com/tensorworks/bootnext/internal/process"

// Attempts to reboot the system; force closes applications without letting them object
func Reboot(force bool) error {
	command := []string{"shutdown", "/r", "/t", "0"}
	if force {
		command = append(command, "/f")
	}
	_, err := process.CaptureOutput(command)
	return err
}
