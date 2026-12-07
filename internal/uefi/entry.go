package uefi

import (
	"fmt"
	"regexp"
	"strings"
)

// Represents an individual UEFI boot entry
type BootEntry struct {

	// The system-specific identifier for the boot entry
	// (Under Linux this is a hexadecimal number, under Windows it is a GUID)
	ID string

	// The human-readable description for the boot entry
	Description string

	// The path of the EFI loader the entry starts (e.g. `\EFI\ubuntu\shimx64.efi`), if known
	Path string
}

// The firmware boot manager's state: its entries and the variables that steer it
type State struct {

	// The boot entries, in the order the platform tool lists them
	Entries []BootEntry

	// The entry the running system was booted from (BootCurrent), if known
	Current string

	// The one-shot override for the next boot (BootNext), or empty when unset
	Next string

	// The default boot order (BootOrder)
	Order []string
}

// Returns the entry with the given identifier, if present
func (s *State) Entry(id string) (BootEntry, bool) {
	for _, entry := range s.Entries {
		if entry.ID == id {
			return entry, true
		}
	}
	return BootEntry{}, false
}

// Returns the 1-based position of the entry in BootOrder, or 0 when it is not in BootOrder
func (s *State) OrderPosition(id string) int {
	for index, order := range s.Order {
		if order == id {
			return index + 1
		}
	}
	return 0
}

// Compiles a user-supplied pattern into the case-insensitive regular expression used for matching
func CompilePattern(pattern string) (*regexp.Regexp, error) {
	regex, err := regexp.Compile(fmt.Sprintf("(?i)%s", pattern))
	if err != nil {
		return nil, fmt.Errorf("failed to compile regular expression \"%s\": %v", pattern, err)
	}
	return regex, nil
}

// Selects the boot entry matching the pattern
//
// The first entry, in the order the platform tool lists them, whose description matches is
// selected. Only when no description matches is the pattern matched against loader paths
// (e.g. `\EFI\ubuntu\`) instead. When the selected entry has duplicates (the same description
// and loader path, as some firmware adds for Windows), the one earliest in BootOrder wins.
func (s *State) Select(pattern string) (BootEntry, error) {
	regex, err := CompilePattern(pattern)
	if err != nil {
		return BootEntry{}, err
	}

	matches := func(field func(BootEntry) string) (BootEntry, bool) {
		for _, entry := range s.Entries {
			if value := field(entry); value != "" && regex.MatchString(value) {
				return entry, true
			}
		}
		return BootEntry{}, false
	}
	selected, found := matches(func(e BootEntry) string { return e.Description })
	if !found {
		selected, found = matches(func(e BootEntry) string { return e.Path })
	}
	if !found {
		return BootEntry{}, fmt.Errorf("could not find any UEFI boot entries matching the pattern \"%s\"", pattern)
	}

	// Prefer the duplicate earliest in BootOrder; entries outside BootOrder rank last
	rank := func(id string) int {
		if position := s.OrderPosition(id); position > 0 {
			return position
		}
		return len(s.Order) + 1
	}
	for _, entry := range s.Entries {
		if strings.EqualFold(entry.Description, selected.Description) &&
			strings.EqualFold(entry.Path, selected.Path) &&
			rank(entry.ID) < rank(selected.ID) {
			selected = entry
		}
	}
	return selected, nil
}
