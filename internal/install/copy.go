package install

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Copies the running executable to dest, unless it already is dest; returns whether it copied
func copySelf(dest string) (bool, error) {
	self, err := selfExecutable()
	if err != nil {
		return false, err
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	if resolved, err := filepath.EvalSymlinks(dest); err == nil && strings.EqualFold(resolved, self) {
		return false, nil
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return false, err
	}
	source, err := os.Open(self)
	if err != nil {
		return false, err
	}
	defer source.Close()

	// Write beside the destination and rename over it, so a running copy is never half-written
	temp := dest + ".new"
	target, err := os.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
	if err != nil {
		return false, err
	}
	if _, err := io.Copy(target, source); err != nil {
		target.Close()
		os.Remove(temp)
		return false, err
	}
	if err := target.Close(); err != nil {
		os.Remove(temp)
		return false, err
	}
	if err := os.Rename(temp, dest); err != nil {
		os.Remove(temp)
		return false, err
	}
	return true, nil
}
