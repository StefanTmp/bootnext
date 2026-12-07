// Package request holds a pending boot request: the pattern a restart should boot into,
// recorded by `bootnext` and applied by the shutdown hook (Linux).
//
// BootNext has no expiry in UEFI. Set as soon as a restart is requested, a restart that gets
// cancelled leaves it in place, and a restart days later lands in the wrong OS. So the request is
// kept in tmpfs (emptied every boot) and turned into BootNext only late in shutdown, and only
// while it is at most MaxAge old by uptime: a request left behind by a restart that did not go
// through is dropped by the next ordinary shutdown instead of steering it.
package request

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The default directory for the request file (tmpfs under systemd)
const Dir = "/run/bootnext"

// How old a request may be, in seconds of uptime, and still be honoured
const MaxAge = 600

// A pending boot request
type Request struct {

	// The pattern selecting the target entry; the hook resolves it again, so the file holds no entry number
	Pattern string

	// The system uptime in seconds when the request was made
	Uptime int64
}

// Returns the path of the request file in the given directory
func File(dir string) string {
	return filepath.Join(dir, "request")
}

// Writes the request atomically into dir
func Write(dir string, req Request) error {
	if strings.ContainsAny(req.Pattern, "\r\n") {
		return fmt.Errorf("the pattern must be a single line")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	temp := File(dir) + ".tmp"
	content := fmt.Sprintf("uptime=%d\npattern=%s\n", req.Uptime, req.Pattern)
	if err := os.WriteFile(temp, []byte(content), 0644); err != nil {
		return err
	}
	return os.Rename(temp, File(dir))
}

// Reads the request in dir; returns nil without an error when there is none
func Read(dir string) (*Request, error) {
	data, err := os.ReadFile(File(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	req := &Request{Uptime: -1}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "uptime=") {
			if n, err := strconv.ParseInt(strings.TrimPrefix(line, "uptime="), 10, 64); err == nil && n >= 0 {
				req.Uptime = n
			}
		} else if strings.HasPrefix(line, "pattern=") {
			req.Pattern = strings.TrimPrefix(line, "pattern=")
		}
	}
	if req.Uptime < 0 || req.Pattern == "" {
		return nil, fmt.Errorf("malformed request in %s", File(dir))
	}
	return req, nil
}

// Deletes the request in dir, if any
func Remove(dir string) error {
	err := os.Remove(File(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Returns the age of the request at the given uptime, and whether it may still be honoured
func (r *Request) Age(now int64) (int64, bool) {
	age := now - r.Uptime
	return age, age >= 0 && age <= MaxAge
}

// Reads the system uptime in whole seconds from /proc/uptime (Linux)
func Uptime() (int64, error) {
	data, err := os.ReadFile(uptimeFile)
	if err != nil {
		return 0, err
	}
	return parseUptime(string(data))
}

var uptimeFile = "/proc/uptime"

func parseUptime(content string) (int64, error) {
	fields := strings.Fields(content)
	if len(fields) == 0 {
		return 0, fmt.Errorf("malformed uptime %q", content)
	}
	seconds, _, _ := strings.Cut(fields[0], ".")
	n, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("malformed uptime %q", content)
	}
	return n, nil
}
