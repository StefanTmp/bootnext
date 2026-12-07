package uefi

import (
	"reflect"
	"testing"
)

// Output of efibootmgr 18 on a dual-boot machine, with a duplicate Windows entry added
const efibootmgrOutput = "BootCurrent: 0000\n" +
	"Timeout: 1 seconds\n" +
	"BootNext: 000A\n" +
	"BootOrder: 0003,0000,000A\n" +
	"Boot0000* Ubuntu\tHD(1,GPT,f937e62b-3f31-4c0a-acb9-9f92c1cd626c,0x800,0x219800)/\\EFI\\ubuntu\\shimx64.efi\n" +
	"Boot0003* Windows Boot Manager\tHD(1,GPT,6932e4a2-2713-48df-b525-242a8c573f44,0x800,0x64000)/\\EFI\\Microsoft\\Boot\\bootmgfw.efi57494e444f5753000100\n" +
	"Boot0007  Windows Boot Manager\tHD(2,GPT,aaaa,0x800,0x64000)/File(\\EFI\\Microsoft\\Boot\\bootmgfw.efi)\n" +
	"Boot000A* UEFI:  USB, Partition 1\tPciRoot(0x0)/Pci(0x14,0x0)/USB(16,0)/HD(1,MBR,0x1,0x800,0x1000)..BO\n"

func TestParseEfibootmgr(t *testing.T) {
	state := parseEfibootmgr(efibootmgrOutput)
	want := State{
		Entries: []BootEntry{
			{ID: "0000", Description: "Ubuntu", Path: `\EFI\ubuntu\shimx64.efi`},
			{ID: "0003", Description: "Windows Boot Manager", Path: `\EFI\Microsoft\Boot\bootmgfw.efi`},
			{ID: "0007", Description: "Windows Boot Manager", Path: `\EFI\Microsoft\Boot\bootmgfw.efi`},
			{ID: "000A", Description: "UEFI:  USB, Partition 1"},
		},
		Current: "0000",
		Next:    "000A",
		Order:   []string{"0003", "0000", "000A"},
	}
	if !reflect.DeepEqual(state, want) {
		t.Fatalf("got %+v\nwant %+v", state, want)
	}
}

// Output of `bcdedit /enum firmware`, abridged
const bcdeditOutput = "\r\nFirmware Boot Manager\r\n" +
	"---------------------\r\n" +
	"identifier              {fwbootmgr}\r\n" +
	"displayorder            {bootmgr}\r\n" +
	"                        {7c3f0d4e-1111-11ee-a000-000000000001}\r\n" +
	"timeout                 1\r\n" +
	"bootsequence            {7c3f0d4e-1111-11ee-a000-000000000001}\r\n" +
	"\r\n" +
	"Windows Boot Manager\r\n" +
	"--------------------\r\n" +
	"identifier              {bootmgr}\r\n" +
	"device                  partition=\\Device\\HarddiskVolume1\r\n" +
	"path                    \\EFI\\Microsoft\\Boot\\bootmgfw.efi\r\n" +
	"description             Windows Boot Manager\r\n" +
	"locale                  en-US\r\n" +
	"\r\n" +
	"Firmware Application (101fffff)\r\n" +
	"-------------------------------\r\n" +
	"identifier              {7c3f0d4e-1111-11ee-a000-000000000001}\r\n" +
	"device                  partition=\\Device\\HarddiskVolume5\r\n" +
	"path                    \\EFI\\ubuntu\\shimx64.efi\r\n" +
	"description             Ubuntu\r\n"

func TestParseBcdedit(t *testing.T) {
	state := parseBcdedit(bcdeditOutput)
	ubuntu := "{7c3f0d4e-1111-11ee-a000-000000000001}"
	want := State{
		Entries: []BootEntry{
			{ID: "{bootmgr}", Description: "Windows Boot Manager", Path: `\EFI\Microsoft\Boot\bootmgfw.efi`},
			{ID: ubuntu, Description: "Ubuntu", Path: `\EFI\ubuntu\shimx64.efi`},
		},
		Next:  ubuntu,
		Order: []string{"{bootmgr}", ubuntu},
	}
	if !reflect.DeepEqual(state, want) {
		t.Fatalf("got %+v\nwant %+v", state, want)
	}
}

func TestSelect(t *testing.T) {
	state := parseEfibootmgr(efibootmgrOutput)
	cases := map[string]string{
		"windows":    "0003", // 0003 and 0007 are duplicates; 0003 is in BootOrder
		"ubuntu":     "0000",
		`\\EFI\\ubu`: "0000", // no description matches, so the loader path does
		"bootmgfw":   "0003", // loader path; the duplicate rule still applies
		"usb":        "000A",
		"u":          "0000", // the first listed match, as the README describes
		"Boot Manag": "0003",
		"efi":        "000A", // descriptions win over loader paths: only "UEFI:  USB" matches by description
	}
	for pattern, want := range cases {
		entry, err := state.Select(pattern)
		if err != nil || entry.ID != want {
			t.Errorf("Select(%q) = %q, %v; want %q", pattern, entry.ID, err, want)
		}
	}
	if _, err := state.Select("macos"); err == nil {
		t.Error("Select(\"macos\") matched an entry")
	}
	if _, err := state.Select("("); err == nil {
		t.Error("Select(\"(\") accepted an invalid pattern")
	}
}

// The README's example list and the entry each documented pattern selects
func TestSelectReadmeExamples(t *testing.T) {
	state := State{Entries: []BootEntry{
		{ID: "0000", Description: "ubuntu"},
		{ID: "0002", Description: "Linux"},
		{ID: "0003", Description: "Windows Boot Manager"},
		{ID: "0005", Description: "UEFI: HTTP IPv4 Intel(R) I211 Gigabit  Network Connection"},
		{ID: "0006", Description: "UEFI: PXE IPv4 Intel(R) I211 Gigabit  Network Connection"},
		{ID: "0007", Description: "UEFI: HTTP IPv6 Intel(R) I211 Gigabit  Network Connection"},
		{ID: "0008", Description: "UEFI: PXE IPv6 Intel(R) I211 Gigabit  Network Connection"},
		{ID: "0009", Description: "UEFI:  USB, Partition 1"},
	}, Order: []string{"0009", "0008", "0003", "0000"}}
	for pattern, want := range map[string]string{
		"ubuntu": "0000", "windows": "0003", "usb": "0009", "network": "0005", "uefi": "0005", "u": "0000",
	} {
		entry, err := state.Select(pattern)
		if err != nil || entry.ID != want {
			t.Errorf("Select(%q) = %q, %v; want %q", pattern, entry.ID, err, want)
		}
	}
}

func TestStateHelpers(t *testing.T) {
	state := parseEfibootmgr(efibootmgrOutput)
	if entry, ok := state.Entry("0000"); !ok || entry.Description != "Ubuntu" {
		t.Errorf("Entry(0000) = %+v, %v", entry, ok)
	}
	if _, ok := state.Entry("FFFF"); ok {
		t.Error("Entry(FFFF) found an entry")
	}
	if state.OrderPosition("0003") != 1 || state.OrderPosition("000A") != 3 || state.OrderPosition("0007") != 0 {
		t.Error("OrderPosition is wrong")
	}
}
