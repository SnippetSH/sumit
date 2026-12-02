//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const caseInsensitiveFS = true

func exeName() string { return "sumit.exe" }

// installDir is %LOCALAPPDATA%\Programs\sumit, the per-user program folder
// Windows itself uses for user-scope installs. No admin rights needed.
func installDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "", errors.New("LOCALAPPDATA is not set")
	}
	return filepath.Join(base, "Programs", "sumit"), nil
}

// expandEntry expands %VAR% references in a PATH entry for comparison.
func expandEntry(p string) string {
	if s, err := registry.ExpandString(p); err == nil {
		return s
	}
	return p
}

// readUserPath returns the user PATH from HKCU\Environment and its value type
// (REG_EXPAND_SZ or REG_SZ), so it can be written back the same way.
func readUserPath() (string, uint32, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE)
	if err != nil {
		return "", 0, err
	}
	defer k.Close()
	v, typ, err := k.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		return "", registry.EXPAND_SZ, nil
	}
	return v, typ, err
}

// writeUserPath stores the user PATH directly in the registry. (setx is
// avoided on purpose: it truncates values longer than 1024 characters.)
func writeUserPath(v string, typ uint32) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if typ == registry.SZ {
		err = k.SetStringValue("Path", v)
	} else {
		err = k.SetExpandStringValue("Path", v)
	}
	if err != nil {
		return err
	}
	broadcastEnvChange()
	return nil
}

// broadcastEnvChange tells Explorer the environment changed, so terminals
// opened from now on see the new PATH without signing out.
func broadcastEnvChange() {
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001A
		smtoAbortIfHung = 0x0002
	)
	env, err := syscall.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	proc := syscall.NewLazyDLL("user32.dll").NewProc("SendMessageTimeoutW")
	var result uintptr
	proc.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)),
		smtoAbortIfHung, 5000, uintptr(unsafe.Pointer(&result)))
}

// addToPath adds dir to the user PATH after asking. Reports whether PATH
// was changed.
func addToPath(dir string) (bool, error) {
	cur, typ, err := readUserPath()
	if err != nil {
		return false, fmt.Errorf("read user PATH: %w", err)
	}
	if pathListHas(cur, dir, ';', expandEntry) {
		fmt.Fprintf(os.Stderr, "%s is already on your PATH.\n", dir)
		return false, nil
	}
	if !askYes(fmt.Sprintf("Add %s to your user PATH?", dir)) {
		fmt.Fprintf(os.Stderr, "PATH not changed. To run sumit from anywhere, add %s to your user PATH yourself.\n", dir)
		return false, nil
	}
	if err := writeUserPath(pathListAdd(cur, dir, ';', expandEntry), typ); err != nil {
		return false, fmt.Errorf("update user PATH: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Added %s to your user PATH.\n", dir)
	return true, nil
}

func removeFromPath(dir string) error {
	cur, typ, err := readUserPath()
	if err != nil {
		return fmt.Errorf("read user PATH: %w", err)
	}
	next, found := pathListRemove(cur, dir, ';', expandEntry)
	if !found {
		return nil
	}
	if err := writeUserPath(next, typ); err != nil {
		return fmt.Errorf("update user PATH: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Removed %s from your user PATH.\n", dir)
	return nil
}

// removeExecutable deletes the installed sumit.exe and its folder. Windows
// will not delete a running .exe, so when this very process is the installed
// copy, a hidden cmd waits for it to exit and deletes the file then.
func removeExecutable(dest string) error {
	dir := filepath.Dir(dest)
	if err := os.Remove(dest); err == nil {
		_ = os.Remove(dir) // only succeeds if empty
		return nil
	}
	self, err := os.Executable()
	if err != nil || !samePath(self, dest) {
		return os.Remove(dest) // not us: report the real error
	}
	cmd := exec.Command("cmd.exe")
	// Fixed paths only; rmdir without /s removes the folder only if empty.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       fmt.Sprintf(`cmd.exe /c ping -n 3 127.0.0.1 >nul & del /f /q "%s" & rmdir "%s"`, dest, dir),
		HideWindow:    true,
		CreationFlags: 0x00000008, // DETACHED_PROCESS
	}
	return cmd.Start()
}
