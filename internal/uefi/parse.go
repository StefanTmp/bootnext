package uefi

import (
	"regexp"
	"strings"
)

// The parsers live outside the platform files so that both can be tested on any host.

var (
	efiEntryRegex  = regexp.MustCompile(`^Boot([0-9A-Fa-f]{4})\*?\s+(.*)$`)
	efiLoaderRegex = regexp.MustCompile(`(?i)(?:File\(|/)(\\[^()\t/]*?\.efi)`)
)

// Parses the output of `efibootmgr` (with or without `-v`)
//
// Each entry line holds the description, then a tab and the device path when the tool prints one;
// the loader path is the `\...\*.efi` element of that device path.
func parseEfibootmgr(output string) State {
	state := State{}
	for _, line := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "BootCurrent:"):
			state.Current = strings.TrimSpace(strings.TrimPrefix(line, "BootCurrent:"))
		case strings.HasPrefix(line, "BootNext:"):
			state.Next = strings.TrimSpace(strings.TrimPrefix(line, "BootNext:"))
		case strings.HasPrefix(line, "BootOrder:"):
			for _, id := range strings.Split(strings.TrimPrefix(line, "BootOrder:"), ",") {
				if id = strings.TrimSpace(id); id != "" {
					state.Order = append(state.Order, id)
				}
			}
		default:
			groups := efiEntryRegex.FindStringSubmatch(line)
			if groups == nil {
				continue
			}
			description, devicePath, _ := strings.Cut(groups[2], "\t")
			entry := BootEntry{ID: groups[1], Description: strings.TrimSpace(description)}
			if loader := efiLoaderRegex.FindStringSubmatch(devicePath); loader != nil {
				entry.Path = loader[1]
			}
			state.Entries = append(state.Entries, entry)
		}
	}
	return state
}

var (
	bcdSeparatorRegex    = regexp.MustCompile(`^-+$`)
	bcdFieldRegex        = regexp.MustCompile(`^(\S+)\s+(.*?)\s*$`)
	bcdContinuationRegex = regexp.MustCompile(`^\s+(\S.*?)\s*$`)
)

// Parses the output of `bcdedit /enum firmware`
//
// The `{fwbootmgr}` block holds BootOrder (`displayorder`) and BootNext (`bootsequence`); every other
// block is a boot entry. List values continue on indented lines. Note that bcdedit translates the
// field names on non-English Windows, which this parser does not handle.
func parseBcdedit(output string) State {
	type block map[string][]string
	blocks := []block{}
	lastKey := ""

	for _, line := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		if bcdSeparatorRegex.MatchString(line) {
			blocks = append(blocks, block{})
			lastKey = ""
			continue
		}
		if len(blocks) == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		current := blocks[len(blocks)-1]
		if match := bcdContinuationRegex.FindStringSubmatch(line); match != nil && line[0] == ' ' {
			if lastKey != "" {
				current[lastKey] = append(current[lastKey], match[1])
			}
		} else if match := bcdFieldRegex.FindStringSubmatch(line); match != nil {
			lastKey = strings.ToLower(match[1])
			current[lastKey] = append(current[lastKey], match[2])
		}
	}

	first := func(b block, key string) string {
		if values := b[key]; len(values) > 0 {
			return values[0]
		}
		return ""
	}

	state := State{}
	for _, b := range blocks {
		id := first(b, "identifier")
		if strings.EqualFold(id, "{fwbootmgr}") {
			state.Order = append(state.Order, b["displayorder"]...)
			state.Next = first(b, "bootsequence")
			continue
		}
		description := first(b, "description")
		if id == "" || description == "" {
			continue
		}
		state.Entries = append(state.Entries, BootEntry{ID: id, Description: description, Path: first(b, "path")})
	}
	return state
}
