package main

import (
	"fmt"

	"github.com/tensorworks/bootnext/internal/request"
)

func (system) Uptime() (int64, error)                 { return request.Uptime() }
func (system) WriteRequest(r request.Request) error   { return request.Write(request.Dir, r) }
func (system) ReadRequest() (*request.Request, error) { return request.Read(request.Dir) }
func (system) RemoveRequest() error                   { return request.Remove(request.Dir) }

// Nothing outside firmware records the next boot under Linux
func (system) RecordChange(armed bool, defaultLoader string) error { return nil }

// There is no GUI mode under Linux (Validate rejects --gui)
func (system) AskRestart(next string) bool { return false }

func prepareGUI()         {}
func showError(err error) {}

func runLogon() error {
	return fmt.Errorf("--logon is only supported under Windows")
}
