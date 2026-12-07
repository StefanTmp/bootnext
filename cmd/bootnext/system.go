package main

import (
	"os/exec"
	"runtime"

	"github.com/tensorworks/bootnext/internal/elevate"
	"github.com/tensorworks/bootnext/internal/install"
	"github.com/tensorworks/bootnext/internal/reboot"
	"github.com/tensorworks/bootnext/internal/uefi"
)

// The real System: the parts both platforms share; the rest is in system_<os>.go
type system struct{}

func (system) GOOS() string                       { return runtime.GOOS }
func (system) UEFIEnabled() (bool, error)         { return uefi.IsUEFIEnabled() }
func (system) RequiredTools() []string            { return uefi.RequiredTools() }
func (system) IsElevated() bool                   { return elevate.IsElevated() }
func (system) RunElevated() (int, error)          { return elevate.RunElevated() }
func (system) ReadState() (uefi.State, error)     { return uefi.ReadState() }
func (system) SetBootNext(e uefi.BootEntry) error { return uefi.SetBootNext(e) }
func (system) ClearBootNext() error               { return uefi.ClearBootNext() }
func (system) Reboot(force bool) error            { return reboot.Reboot(force) }
func (system) HookActive() bool                   { return install.HookActive() }
func (system) Install(s *install.Shortcut) error  { return install.Install(s) }
func (system) Uninstall() error                   { return install.Uninstall() }

func (system) HasTool(tool string) bool {
	_, err := exec.LookPath(tool)
	return err == nil
}
