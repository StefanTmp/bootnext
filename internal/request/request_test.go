package request

import (
	"os"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if req, err := Read(dir); req != nil || err != nil {
		t.Fatalf("empty dir: got %v, %v", req, err)
	}
	if err := Write(dir, Request{Pattern: `windows|\\EFI\\Microsoft`, Uptime: 1234}); err != nil {
		t.Fatal(err)
	}
	req, err := Read(dir)
	if err != nil || req.Pattern != `windows|\\EFI\\Microsoft` || req.Uptime != 1234 {
		t.Fatalf("got %+v, %v", req, err)
	}
	if err := Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := Remove(dir); err != nil {
		t.Fatal("removing a missing request failed:", err)
	}
}

func TestRejects(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, Request{Pattern: "a\nb"}); err == nil {
		t.Fatal("accepted a multi-line pattern")
	}
	os.WriteFile(File(dir), []byte("pattern=x\nuptime=soon\n"), 0644)
	if req, err := Read(dir); err == nil {
		t.Fatalf("accepted a malformed request: %+v", req)
	}
}

func TestAge(t *testing.T) {
	req := &Request{Pattern: "x", Uptime: 1000}
	for now, want := range map[int64]bool{999: false, 1000: true, 1000 + MaxAge: true, 1001 + MaxAge: false} {
		if _, ok := req.Age(now); ok != want {
			t.Errorf("Age(%d) honoured = %v, want %v", now, ok, want)
		}
	}
}

func TestUptime(t *testing.T) {
	for content, want := range map[string]int64{"12345.67 98765.43\n": 12345, "7 1": 7} {
		if got, err := parseUptime(content); err != nil || got != want {
			t.Errorf("parseUptime(%q) = %d, %v", content, got, err)
		}
	}
	for _, bad := range []string{"", "x.5 1", "-3.0 1"} {
		if _, err := parseUptime(bad); err == nil {
			t.Errorf("parseUptime(%q) accepted", bad)
		}
	}

	dir := t.TempDir()
	old := uptimeFile
	t.Cleanup(func() { uptimeFile = old })
	uptimeFile = dir + "/uptime"
	if _, err := Uptime(); err == nil {
		t.Error("missing file accepted")
	}
	os.WriteFile(uptimeFile, []byte("42.00 1.00\n"), 0644)
	if n, err := Uptime(); err != nil || n != 42 {
		t.Errorf("Uptime() = %d, %v", n, err)
	}
}

func TestReadErrors(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(File(dir), 0755) // a folder where the file should be
	if _, err := Read(dir); err == nil {
		t.Error("unreadable request accepted")
	}
	if err := Remove(t.TempDir() + "/missing/x"); err != nil {
		t.Error(err)
	}
	blocker := t.TempDir() + "/file"
	os.WriteFile(blocker, []byte("x"), 0644)
	if err := Write(blocker+"/sub", Request{Pattern: "p"}); err == nil {
		t.Error("write under a file accepted")
	}
	if err := Write(dir, Request{Pattern: "p"}); err == nil {
		t.Error("rename over a folder accepted")
	}
	os.WriteFile(File(dir)+"/inside", []byte("x"), 0644)
	if err := Remove(dir); err == nil {
		t.Error("removing a non-empty folder in place of the request succeeded")
	}
}
