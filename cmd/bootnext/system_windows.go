package main

import (
	"fmt"

	"github.com/tensorworks/bootnext/internal/desktop"
	"github.com/tensorworks/bootnext/internal/request"
)

// There is no shutdown hook under Windows, so there are never requests
func (system) Uptime() (int64, error)                 { return 0, fmt.Errorf("not supported under Windows") }
func (system) WriteRequest(r request.Request) error   { return fmt.Errorf("not supported under Windows") }
func (system) ReadRequest() (*request.Request, error) { return nil, nil }
func (system) RemoveRequest() error                   { return nil }

// Records the change in the desktop shortcut and its marker, when the shortcut is installed
func (system) RecordChange(armed bool, defaultLoader string) error {
	return desktop.Record(armed, defaultLoader)
}

func (system) AskRestart(next string) bool { return desktop.AskRestart(next) }

func prepareGUI()         { desktop.HideOwnConsole() }
func showError(err error) { desktop.ShowError(err) }

func runLogon() error {
	desktop.Logon()
	return nil
}
