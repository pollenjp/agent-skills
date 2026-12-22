//go:build windows

package open

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	assocfNotruncate = 0x00000020
	assocfVerify     = 0x00000040
	assocstrCommand  = 1
	sOK              = 0
	sFalse           = 1

	detachedProcess = 0x00000008
	swShowNormal    = 1

	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	shlwapiDLL                 = syscall.NewLazyDLL("shlwapi.dll")
	procAssocQueryStringW      = shlwapiDLL.NewProc("AssocQueryStringW")
	shell32DLL                 = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW          = shell32DLL.NewProc("ShellExecuteW")
	kernel32DLL                = syscall.NewLazyDLL("kernel32.dll")
	procExpandEnvironmentStrsW = kernel32DLL.NewProc("ExpandEnvironmentStringsW")
	procGlobalAlloc            = kernel32DLL.NewProc("GlobalAlloc")
	procGlobalLock             = kernel32DLL.NewProc("GlobalLock")
	procGlobalUnlock           = kernel32DLL.NewProc("GlobalUnlock")
	procGlobalFree             = kernel32DLL.NewProc("GlobalFree")
	procRtlMoveMemory          = kernel32DLL.NewProc("RtlMoveMemory")
	user32DLL                  = syscall.NewLazyDLL("user32.dll")
	procOpenClipboard          = user32DLL.NewProc("OpenClipboard")
	procCloseClipboard         = user32DLL.NewProc("CloseClipboard")
	procEmptyClipboard         = user32DLL.NewProc("EmptyClipboard")
	procSetClipboardData       = user32DLL.NewProc("SetClipboardData")
)

func defaultLookPath(name string) (string, error) {
	return exec.LookPath(name)
}

func defaultIsWSL() bool {
	return false
}

func defaultWSLPathWin(string) (string, error) {
	return "", errors.New("wslpath is Unix-only")
}

func defaultWSLOpen(Options, string, io.Writer, io.Writer) int {
	return 1
}

func defaultOpenXDG(string) error {
	return errors.New("xdg-open is Unix-only")
}

func defaultOpenMac(string) error {
	return errors.New("open is macOS-only")
}

// GetAssocCommand は Win32 AssocQueryStringW で指定スキーム (http / https) の既定アプリコマンド行を引く。
func GetAssocCommand(scheme string) string {
	schemePtr, err := syscall.UTF16PtrFromString(scheme)
	if err != nil {
		return ""
	}
	verbPtr, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return ""
	}

	var length uint32
	flags := uintptr(assocfNotruncate | assocfVerify)
	r1, _, _ := procAssocQueryStringW.Call(
		flags,
		uintptr(assocstrCommand),
		uintptr(unsafe.Pointer(schemePtr)),
		uintptr(unsafe.Pointer(verbPtr)),
		0,
		uintptr(unsafe.Pointer(&length)),
	)
	hr := int32(r1)
	if (hr != sOK && hr != sFalse) || length == 0 {
		return ""
	}

	buf := make([]uint16, length)
	r1, _, _ = procAssocQueryStringW.Call(
		flags,
		uintptr(assocstrCommand),
		uintptr(unsafe.Pointer(schemePtr)),
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&length)),
	)
	runtime.KeepAlive(schemePtr)
	runtime.KeepAlive(verbPtr)
	if int32(r1) != sOK {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func defaultExpandWinEnv(s string) string {
	src, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return s
	}
	n, _, _ := procExpandEnvironmentStrsW.Call(
		uintptr(unsafe.Pointer(src)),
		0,
		0,
	)
	if n == 0 {
		return s
	}
	buf := make([]uint16, n)
	r1, _, _ := procExpandEnvironmentStrsW.Call(
		uintptr(unsafe.Pointer(src)),
		uintptr(unsafe.Pointer(&buf[0])),
		n,
	)
	runtime.KeepAlive(src)
	if r1 == 0 {
		return s
	}
	return syscall.UTF16ToString(buf)
}

func defaultBrowser(scheme string) *BrowserCommand {
	cmdLine := GetAssocCommand(scheme)
	return ResolveBrowserCommand(cmdLine, defaultExpandWinEnv, defaultStatRegularFile)
}

// defaultStartDetached はハンドル継承なし (inheritHandles = false) かつ DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP で起動する。
// ブラウザが初めて起きるときに呼んだ側 (Claude Code 等) のパイプを握ったままにならないようにするため。
func defaultStartDetached(exe, args string) error {
	appPtr, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	cmdPtr, err := syscall.UTF16PtrFromString(`"` + exe + `" ` + args)
	if err != nil {
		return err
	}
	var si syscall.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi syscall.ProcessInformation
	flags := uint32(detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP)
	if err := syscall.CreateProcess(appPtr, cmdPtr, nil, nil, false, flags, nil, nil, &si, &pi); err != nil {
		return fmt.Errorf("CreateProcess が落ちた (%w): %s", err, exe)
	}
	_ = syscall.CloseHandle(pi.Thread)
	_ = syscall.CloseHandle(pi.Process)
	return nil
}

func defaultOpenShell(targetURL string) error {
	verbPtr, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := syscall.UTF16PtrFromString(targetURL)
	if err != nil {
		return err
	}
	r1, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		0,
		0,
		uintptr(swShowNormal),
	)
	runtime.KeepAlive(verbPtr)
	runtime.KeepAlive(filePtr)
	if r1 <= 32 {
		return fmt.Errorf("ShellExecuteW が落ちた (code=%d, err=%v)", r1, callErr)
	}
	return nil
}

func defaultCopyClipboard(text string) bool {
	utf16, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	byteLen := uintptr(len(utf16) * 2)

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return false
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return false
	}
	_, _, _ = procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&utf16[0])), byteLen)
	runtime.KeepAlive(utf16)
	_, _, _ = procGlobalUnlock.Call(hMem)

	opened, _, _ := procOpenClipboard.Call(0)
	if opened == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return false
	}
	defer func() { _, _, _ = procCloseClipboard.Call() }()

	_, _, _ = procEmptyClipboard.Call()
	res, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem)
	if res == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return false
	}
	return true
}
