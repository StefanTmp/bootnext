package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/tensorworks/bootnext/internal/icons"
	"golang.org/x/sys/windows"
)

var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	user32                = windows.NewLazySystemDLL("user32.dll")
	shell32               = windows.NewLazySystemDLL("shell32.dll")
	getConsoleWindow      = kernel32.NewProc("GetConsoleWindow")
	getConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	getTickCount64        = kernel32.NewProc("GetTickCount64")
	showWindow            = user32.NewProc("ShowWindow")
	messageBoxW           = user32.NewProc("MessageBoxW")
	shChangeNotify        = shell32.NewProc("SHChangeNotify")
)

// Hides the console window when this process is the only one attached to it, i.e. when it was
// started from a shortcut rather than from a terminal the user is typing in
func HideOwnConsole() {
	var ids [2]uint32
	count, _, _ := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	if count != 1 {
		return
	}
	if hwnd, _, _ := getConsoleWindow.Call(); hwnd != 0 {
		showWindow.Call(hwnd, 0) // SW_HIDE
	}
}

func messageBox(text string, flags uintptr) uintptr {
	textPtr, _ := windows.UTF16PtrFromString(text)
	titlePtr, _ := windows.UTF16PtrFromString("bootnext")
	result, _, _ := messageBoxW.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), flags)
	return result
}

const (
	mbOK            = 0x0
	mbYesNo         = 0x4
	mbIconError     = 0x10
	mbIconQuestion  = 0x20
	mbIconInfo      = 0x40
	mbDefButton2    = 0x100
	mbSetForeground = 0x10000
	idYes           = 6
)

// Shows an error dialog
func ShowError(err error) {
	messageBox(fmt.Sprintf("The action could not be completed:\n%v", err), mbOK|mbIconError|mbSetForeground)
}

// Shows an information dialog
func ShowInfo(text string) {
	messageBox(text, mbOK|mbIconInfo|mbSetForeground)
}

// Asks whether to restart now; No is the default button
func AskRestart(next string) bool {
	text := fmt.Sprintf("Attempt reboot to %s now?\n\nIf the restart fails or is cancelled, the next boot stays %s.", next, next)
	return messageBox(text, mbYesNo|mbIconQuestion|mbDefButton2|mbSetForeground) == idYes
}

func knownFolder(id *windows.KNOWNFOLDERID) (string, error) {
	return windows.KnownFolderPath(id, 0)
}

// Returns the path of the desktop shortcut
func ShortcutPath() (string, error) {
	desktop, err := knownFolder(windows.FOLDERID_Desktop)
	if err != nil {
		return "", err
	}
	return filepath.Join(desktop, ShortcutName), nil
}

// Returns the path of the sign-in reset shortcut
func LogonPath() (string, error) {
	startup, err := knownFolder(windows.FOLDERID_Startup)
	if err != nil {
		return "", err
	}
	return filepath.Join(startup, LogonName), nil
}

func markerDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "bootnext")
}

// Returns the directory that holds the marker, for removal on uninstall
func MarkerDir() string {
	return markerDir()
}

func markerPath() string {
	return filepath.Join(markerDir(), "armed.txt")
}

// Records an arm made now, or removes the record
func SetMarker(armed bool) error {
	if !armed {
		err := os.Remove(markerPath())
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(markerDir(), 0755); err != nil {
		return err
	}
	return os.WriteFile(markerPath(), []byte(formatMarker(time.Now())), 0644)
}

// Reports whether the marker shows an arm made since the current boot (unelevated, no firmware access)
func MarkerArmed() bool {
	data, err := os.ReadFile(markerPath())
	if err != nil {
		return false
	}
	ticks, _, _ := getTickCount64.Call()
	return markerArmed(string(data), time.Now().Add(-time.Duration(ticks)*time.Millisecond))
}

// Writes the two icons into dir, marked for the kinds of system the default and the armed boot start
func WriteIcons(dir string, defaultKind, armedKind icons.Kind) error {
	files, err := icons.Files(defaultKind, armedKind)
	if err != nil {
		return err
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
			return err
		}
	}
	return nil
}

// Runs a PowerShell script that edits a shortcut through WScript.Shell; values pass through the environment
func runShortcutScript(script string, values map[string]string) error {
	command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
		"$ErrorActionPreference = 'Stop'; $s = (New-Object -ComObject WScript.Shell).CreateShortcut($env:BOOTNEXT_LNK); "+script+"; $s.Save()")
	command.Env = os.Environ()
	for key, value := range values {
		command.Env = append(command.Env, "BOOTNEXT_"+key+"="+value)
	}
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("could not write shortcut %s: %v %s", values["LNK"], err, strings.TrimSpace(string(output)))
	}
	return nil
}

// Tells Explorer the item changed so it redraws the icon
func notifyChanged(path string) {
	pathPtr, _ := windows.UTF16PtrFromString(path)
	shChangeNotify.Call(0x2000, 0x0005, uintptr(unsafe.Pointer(pathPtr)), 0) // SHCNE_UPDATEITEM, SHCNF_PATHW
}

// Creates or rewrites a shortcut that runs the executable; it is rewritten in place, never renamed,
// because Explorer shows a rename as a new item, duplicated until F5, and moves it on the desktop
func WriteShortcut(lnk, executable, arguments, icon, description string) error {
	err := runShortcutScript(
		"$s.TargetPath = $env:BOOTNEXT_TARGET; $s.Arguments = $env:BOOTNEXT_ARGS; "+
			"$s.WorkingDirectory = $env:BOOTNEXT_DIR; $s.WindowStyle = 7; "+
			"$s.IconLocation = $env:BOOTNEXT_ICON; $s.Description = $env:BOOTNEXT_DESC",
		map[string]string{
			"LNK": lnk, "TARGET": executable, "ARGS": arguments,
			"DIR": filepath.Dir(executable), "ICON": icon, "DESC": description,
		})
	if err == nil {
		notifyChanged(lnk)
	}
	return err
}

// Creates the desktop shortcut that toggles the next boot between the pattern's entry and the
// default, showing the given state, and the sign-in reset that runs `--logon`. The loader paths of
// the entry and of the default pick the letters on the icons.
func CreateShortcuts(executable, pattern, target string, armed bool, targetLoader, defaultLoader string) error {
	lnk, err := ShortcutPath()
	if err != nil {
		return err
	}
	logon, err := LogonPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(executable)
	if err := WriteIcons(dir, icons.KindOf(defaultLoader), icons.KindOf(targetLoader)); err != nil {
		return err
	}
	if err := SetMarker(armed); err != nil {
		return err
	}
	if err := WriteShortcut(lnk, executable, toggleArguments(pattern), iconFor(dir, armed), toggleDescription(target)); err != nil {
		return err
	}
	return WriteShortcut(logon, executable, "--logon", iconFor(dir, false), "Resets the Next boot desktop shortcut after a restart (bootnext)")
}

// Points the desktop shortcut's icon at the given state; does nothing when there is no shortcut
func UpdateShortcut(armed bool) error {
	lnk, err := ShortcutPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(lnk); err != nil {
		return nil
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	err = runShortcutScript("$s.IconLocation = $env:BOOTNEXT_ICON",
		map[string]string{"LNK": lnk, "ICON": iconFor(filepath.Dir(executable), armed)})
	if err == nil {
		notifyChanged(lnk)
	}
	return err
}

// Records a change of the next boot: the marker first, then the icon. Without the optional
// shortcut it does nothing, so plain use of bootnext leaves no files behind.
func Record(armed bool) error {
	lnk, err := ShortcutPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(lnk); err != nil {
		return nil
	}
	if err := SetMarker(armed); err != nil {
		return err
	}
	return UpdateShortcut(armed)
}

// Resets the shortcut after sign-in (`--logon`)
func Logon() {
	resetLoop(MarkerArmed, UpdateShortcut, func() { time.Sleep(200 * time.Millisecond) })
}
