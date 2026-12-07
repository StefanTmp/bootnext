package reboot

import (
	"os/exec"

	"github.com/tensorworks/bootnext/internal/process"
)

// Attempts to reboot the system; force ignores inhibitors (applications that would delay or block it)
func Reboot(force bool) error {
	if _, err := exec.LookPath("systemctl"); err == nil {
		command := []string{"systemctl", "reboot"}
		if force {
			command = append(command, "--ignore-inhibitors")
		}
		_, err := process.CaptureOutput(command)
		return err
	}
	_, err := process.CaptureOutput([]string{"reboot"})
	return err
}
