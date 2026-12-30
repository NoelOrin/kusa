//go:build windows

package platform

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfUnicodeText     = 13
	gmemMoveable      = 0x0002
	cryptUIForbid     = 0x00000001
	foDelete          = 0x0003
	fofSilent         = 0x0004
	fofNoConfirmation = 0x0010
	fofAllowUndo      = 0x0040
	fofNoErrorUI      = 0x0400
)

var (
	user32DLL                = windows.NewLazySystemDLL("user32.dll")
	kernel32DLL              = windows.NewLazySystemDLL("kernel32.dll")
	crypt32DLL               = windows.NewLazySystemDLL("crypt32.dll")
	shell32DLL               = windows.NewLazySystemDLL("shell32.dll")
	procOpenClipboard        = user32DLL.NewProc("OpenClipboard")
	procCloseClipboard       = user32DLL.NewProc("CloseClipboard")
	procEmptyClipboard       = user32DLL.NewProc("EmptyClipboard")
	procGetClipboardData     = user32DLL.NewProc("GetClipboardData")
	procSetClipboardData     = user32DLL.NewProc("SetClipboardData")
	procGlobalAlloc          = kernel32DLL.NewProc("GlobalAlloc")
	procGlobalLock           = kernel32DLL.NewProc("GlobalLock")
	procGlobalUnlock         = kernel32DLL.NewProc("GlobalUnlock")
	procGlobalFree           = kernel32DLL.NewProc("GlobalFree")
	procLocalFree            = kernel32DLL.NewProc("LocalFree")
	procCryptProtectData     = crypt32DLL.NewProc("CryptProtectData")
	procCryptUnprotectData   = crypt32DLL.NewProc("CryptUnprotectData")
	procSHFileOperation      = shell32DLL.NewProc("SHFileOperationW")
	procGlobalMemoryStatusEx = kernel32DLL.NewProc("GlobalMemoryStatusEx")
)

// memoryStatusEx 对应 Win32 MEMORYSTATUSEX。
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// winMemoryInfo 通过 GlobalMemoryStatusEx 轻量读取物理内存，避免启动 PowerShell。
func winMemoryInfo() (MemoryInfo, error) {
	if err := guardOS("windows"); err != nil {
		return MemoryInfo{}, err
	}
	var status memoryStatusEx
	status.Length = uint32(unsafe.Sizeof(status))
	if ok, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status))); ok == 0 {
		return MemoryInfo{}, fmt.Errorf("platform: GlobalMemoryStatusEx 失败: %w", err)
	}
	return MemoryInfo{TotalBytes: status.TotalPhys, AvailableBytes: status.AvailPhys}, nil
}

// winDetachSysProcAttr 为 Windows 子进程设置隐藏窗口标志。
func winDetachSysProcAttr(hide bool) *syscall.SysProcAttr {
	if !hide {
		return nil
	}
	return &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

// winClipboardGet 读取 CF_UNICODETEXT 剪贴板文本。
func winClipboardGet() (string, error) {
	if r, _, _ := procOpenClipboard.Call(0); r == 0 {
		return "", fmt.Errorf("platform: 打开剪贴板: %w", windows.GetLastError())
	}
	defer procCloseClipboard.Call()

	handle, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if handle == 0 {
		return "", fmt.Errorf("platform: 读取剪贴板文本: %w", windows.GetLastError())
	}
	ptr, _, _ := procGlobalLock.Call(handle)
	if ptr == 0 {
		return "", fmt.Errorf("platform: 锁定剪贴板内存: %w", windows.GetLastError())
	}
	defer procGlobalUnlock.Call(handle)

	var units []uint16
	for i := uintptr(0); ; i++ {
		v := *(*uint16)(unsafe.Add(unsafe.Pointer(ptr), i*2))
		if v == 0 {
			break
		}
		units = append(units, v)
	}
	return string(utf16.Decode(units)), nil
}

// winClipboardSet 写入 CF_UNICODETEXT 剪贴板文本。
func winClipboardSet(text string) error {
	units := append(utf16.Encode([]rune(text)), 0)
	size := uintptr(len(units)) * 2
	handle, _, _ := procGlobalAlloc.Call(gmemMoveable, size)
	if handle == 0 {
		return fmt.Errorf("platform: 分配剪贴板内存: %w", windows.GetLastError())
	}
	ptr, _, _ := procGlobalLock.Call(handle)
	if ptr == 0 {
		procGlobalFree.Call(handle)
		return fmt.Errorf("platform: 锁定剪贴板内存: %w", windows.GetLastError())
	}
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(units)), units)
	procGlobalUnlock.Call(handle)

	if r, _, _ := procOpenClipboard.Call(0); r == 0 {
		procGlobalFree.Call(handle)
		return fmt.Errorf("platform: 打开剪贴板: %w", windows.GetLastError())
	}
	defer procCloseClipboard.Call()
	if r, _, _ := procEmptyClipboard.Call(); r == 0 {
		procGlobalFree.Call(handle)
		return fmt.Errorf("platform: 清空剪贴板: %w", windows.GetLastError())
	}
	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, handle); r == 0 {
		procGlobalFree.Call(handle)
		return fmt.Errorf("platform: 设置剪贴板: %w", windows.GetLastError())
	}
	return nil
}

// winDiskFree 通过 GetDiskFreeSpaceEx 查询磁盘可用字节。
func winDiskFree(path string) (uint64, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, fmt.Errorf("platform: 磁盘路径 %q: %w", path, err)
	}
	var free uint64
	if err := windows.GetDiskFreeSpaceEx(name, &free, nil, nil); err != nil {
		return 0, fmt.Errorf("platform: 查询磁盘空间 %q: %w", path, err)
	}
	return free, nil
}

// winRegQueryString 读取注册表中的字符串值。
func winRegQueryString(root, subkey, value string) (string, error) {
	var primary windows.Handle
	switch root {
	case "HKCU":
		primary = windows.HKEY_CURRENT_USER
	case "HKLM":
		primary = windows.HKEY_LOCAL_MACHINE
	default:
		return "", fmt.Errorf("platform: 未知注册表根 %q", root)
	}
	keyPath, err := windows.UTF16PtrFromString(subkey)
	if err != nil {
		return "", fmt.Errorf("platform: 注册表路径: %w", err)
	}
	var key windows.Handle
	if err := windows.RegOpenKeyEx(primary, keyPath, 0, windows.KEY_READ, &key); err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return "", fmt.Errorf("platform: 打开注册表 %s\\%s: %w", root, subkey, errRegistryNotFound)
		}
		return "", fmt.Errorf("platform: 打开注册表 %s\\%s: %w", root, subkey, err)
	}
	defer windows.RegCloseKey(key)

	valName, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return "", fmt.Errorf("platform: 注册表值名: %w", err)
	}
	var buf [1024]uint16
	var typ uint32
	size := uint32(len(buf)) * 2
	if err := windows.RegQueryValueEx(key, valName, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size); err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return "", fmt.Errorf("platform: 读取注册表值 %s: %w", value, errRegistryNotFound)
		}
		return "", fmt.Errorf("platform: 读取注册表值 %s: %w", value, err)
	}
	if typ != windows.REG_SZ && typ != windows.REG_EXPAND_SZ {
		return "", fmt.Errorf("platform: 注册表值 %s 类型 %d 不是字符串", value, typ)
	}
	return strings.TrimRight(windows.UTF16ToString(buf[:size/2]), "\x00"), nil
}

// winRegSubkeys 枚举注册表键下的直接子键名。
func winRegSubkeys(root, subkey string) ([]string, error) {
	var primary windows.Handle
	switch root {
	case "HKCU":
		primary = windows.HKEY_CURRENT_USER
	case "HKLM":
		primary = windows.HKEY_LOCAL_MACHINE
	default:
		return nil, fmt.Errorf("platform: 未知注册表根 %q", root)
	}
	keyPath, err := windows.UTF16PtrFromString(subkey)
	if err != nil {
		return nil, fmt.Errorf("platform: 注册表路径: %w", err)
	}
	var key windows.Handle
	if err := windows.RegOpenKeyEx(primary, keyPath, 0, windows.KEY_READ, &key); err != nil {
		return nil, fmt.Errorf("platform: 打开注册表 %s\\%s: %w", root, subkey, err)
	}
	defer windows.RegCloseKey(key)

	var names []string
	var buf [256]uint16
	for i := uint32(0); ; i++ {
		size := uint32(len(buf))
		err := windows.RegEnumKeyEx(key, i, &buf[0], &size, nil, nil, nil, nil)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			return names, nil
		}
		if err != nil {
			return nil, fmt.Errorf("platform: 枚举注册表子键 %s\\%s: %w", root, subkey, err)
		}
		names = append(names, windows.UTF16ToString(buf[:size]))
	}
}

type winDataBlob struct {
	cbData uint32
	pbData *byte
}

// winDPAPIProtect 使用当前用户 DPAPI 加密数据。
func winDPAPIProtect(plaintext []byte) ([]byte, error) {
	var in, out winDataBlob
	if len(plaintext) > 0 {
		in.cbData = uint32(len(plaintext))
		in.pbData = &plaintext[0]
	}
	r, _, _ := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, cryptUIForbid, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, fmt.Errorf("platform: DPAPI 加密失败: %w", windows.GetLastError())
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return append([]byte(nil), unsafe.Slice(out.pbData, out.cbData)...), nil
}

// winDPAPIUnprotect 使用当前用户 DPAPI 解密数据。
func winDPAPIUnprotect(blob []byte) ([]byte, error) {
	var in, out winDataBlob
	if len(blob) > 0 {
		in.cbData = uint32(len(blob))
		in.pbData = &blob[0]
	}
	r, _, _ := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, cryptUIForbid, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, fmt.Errorf("platform: DPAPI 解密失败: %w", windows.GetLastError())
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return append([]byte(nil), unsafe.Slice(out.pbData, out.cbData)...), nil
}

type winShFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// winRecycle 调用 SHFileOperationW 将文件移入回收站。
func winRecycle(path string) error {
	abs, err := windows.UTF16PtrFromString(path + "\x00")
	if err != nil {
		return fmt.Errorf("platform: 回收站路径: %w", err)
	}
	op := winShFileOpStruct{
		wFunc:  foDelete,
		pFrom:  abs,
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI,
	}
	r, _, _ := procSHFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	if r != 0 || op.fAnyOperationsAborted != 0 {
		return fmt.Errorf("platform: 移入回收站失败（SHFileOperation 返回 %d）", r)
	}
	return nil
}

// winAcquireMutex 使用命名互斥体保证单实例。
func winAcquireMutex(name string) (func() error, error) {
	if err := validateInstanceName(name); err != nil {
		return nil, err
	}
	fullName, err := windows.UTF16PtrFromString("Local\\kusa-" + name)
	if err != nil {
		return nil, fmt.Errorf("platform: 互斥体名称: %w", err)
	}
	handle, err := windows.CreateMutex(nil, false, fullName)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, fmt.Errorf("platform: 创建互斥体失败: %w", err)
	}
	wait, err := windows.WaitForSingleObject(handle, 0)
	if err != nil {
		_ = windows.CloseHandle(handle)
		return nil, fmt.Errorf("platform: 获取互斥体失败: %w", err)
	}
	if wait == uint32(windows.WAIT_TIMEOUT) {
		_ = windows.CloseHandle(handle)
		return nil, ErrAlreadyRunning
	}
	if wait != windows.WAIT_OBJECT_0 && wait != windows.WAIT_ABANDONED {
		_ = windows.CloseHandle(handle)
		return nil, fmt.Errorf("platform: 获取互斥体返回 %d", wait)
	}
	return func() error {
		if err := windows.ReleaseMutex(handle); err != nil {
			return fmt.Errorf("platform: 释放互斥体失败: %w", err)
		}
		if err := windows.CloseHandle(handle); err != nil {
			return fmt.Errorf("platform: 关闭互斥体失败: %w", err)
		}
		return nil
	}, nil
}

type winProcessBasicInfo struct {
	reserved1                    uintptr
	pebBaseAddress               uintptr
	reserved2                    [2]uintptr
	uniqueProcessID              uintptr
	inheritedFromUniqueProcessID uintptr
}

type winUnicodeString struct {
	length        uint16
	maximumLength uint16
	buffer        *uint16
}

type winPEB struct {
	inheritedAddressSpace    byte
	readImageFileExecOptions byte
	beingDebugged            byte
	bitField                 byte
	mutant                   uintptr
	imageBaseAddress         uintptr
	ldr                      uintptr
	processParameters        uintptr
}

type winRTLUserProcessParameters struct {
	maximumLength    uint32
	length           uint32
	flags            uint32
	debugFlags       uint32
	consoleHandle    uintptr
	consoleFlags     uint32
	standardInput    uintptr
	standardOutput   uintptr
	standardError    uintptr
	currentDirectory winUnicodeString
	dllPath          winUnicodeString
	imagePathName    winUnicodeString
	commandLine      winUnicodeString
	environment      *uint16
}

// winProcessEnvironment 通过 PEB 读取目标进程的环境块。
func winProcessEnvironment(pid int) ([]string, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
	if err != nil {
		return nil, fmt.Errorf("platform: 打开进程 %d: %w", pid, err)
	}
	defer windows.CloseHandle(handle)

	var pbi winProcessBasicInfo
	if err := windows.NtQueryInformationProcess(handle, 0, unsafe.Pointer(&pbi), uint32(unsafe.Sizeof(pbi)), nil); err != nil {
		return nil, fmt.Errorf("platform: 查询进程 %d 信息: %w", pid, err)
	}
	var peb winPEB
	if err := windows.ReadProcessMemory(handle, pbi.pebBaseAddress, (*byte)(unsafe.Pointer(&peb)), unsafe.Sizeof(peb), nil); err != nil {
		return nil, fmt.Errorf("platform: 读取进程 %d PEB: %w", pid, err)
	}
	var params winRTLUserProcessParameters
	if err := windows.ReadProcessMemory(handle, peb.processParameters, (*byte)(unsafe.Pointer(&params)), unsafe.Sizeof(params), nil); err != nil {
		return nil, fmt.Errorf("platform: 读取进程 %d 参数块: %w", pid, err)
	}
	const maxEnvChars = 32768
	raw := make([]uint16, maxEnvChars)
	var read uintptr
	if err := windows.ReadProcessMemory(handle, uintptr(unsafe.Pointer(params.environment)), (*byte)(unsafe.Pointer(&raw[0])), uintptr(len(raw))*2, &read); err != nil {
		return nil, fmt.Errorf("platform: 读取进程 %d 环境块: %w", pid, err)
	}
	raw = raw[:read/2]
	var entries []string
	var current []uint16
	for _, u := range raw {
		if u == 0 {
			if len(current) == 0 {
				break
			}
			entries = append(entries, string(utf16.Decode(current)))
			current = current[:0]
			continue
		}
		current = append(current, u)
	}
	return entries, nil
}
