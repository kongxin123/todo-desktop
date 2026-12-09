package winui

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	instanceMutex      = "Local\\GoTaskCalendar.Instance"
	wmActivateInstance = 0x8001 // WM_APP + 1
)

var (
	pCreateMutexEx      = kernel.NewProc("CreateMutexExW")
	pCloseHandle        = kernel.NewProc("CloseHandle")
	pFindWindow         = user.NewProc("FindWindowW")
	pPostMessage        = user.NewProc("PostMessageW")
	pAllowSetForeground = user.NewProc("AllowSetForegroundWindow")
	pWindowProcessID    = user.NewProc("GetWindowThreadProcessId")
)

// lockInstance returns a nil release and nil error if a running instance was
// notified. A fixed name excludes other launches before they open any data.
func lockInstance() (func(), error) {
	release, err := reserveMutex(instanceMutex)
	if release != nil {
		return release, nil
	}
	if err != nil && !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		return nil, fmt.Errorf("无法锁定任务日程实例：%w", err)
	}
	if notifyRunningInstance() {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("无法锁定任务日程实例：%w", err)
	}
	return nil, errors.New("任务日程已在当前 Windows 会话中运行，暂时无法唤回窗口。请从托盘打开或稍后重试。")
}

func notifyRunningInstance() bool {
	// A concurrent launch may see the mutex before the first window exists.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if h, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(utf16(windowClass))), 0); h != 0 {
			var pid uint32
			pWindowProcessID.Call(h, uintptr(unsafe.Pointer(&pid)))
			if pid != 0 {
				pAllowSetForeground.Call(uintptr(pid))
			}
			if ok, _, err := pPostMessage.Call(h, wmActivateInstance, 0, 0); ok != 0 {
				return true
			} else if errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
				return false
			}
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(40 * time.Millisecond)
	}
}

func lockData(path string) (func(), error) {
	// Preserve the original per-file mutex so earlier builds using this data
	// directory cannot write at the same time as this version.
	sum := sha256.Sum256([]byte(strings.ToLower(path)))
	release, err := reserveMutex(fmt.Sprintf("Local\\GoTaskCalendar-%x", sum[:16]))
	if err != nil {
		return nil, fmt.Errorf("无法锁定本地数据：%w", err)
	}
	if release == nil {
		return nil, errors.New("该数据目录已被另一个任务日程窗口使用")
	}
	return release, nil
}

// The first process keeps the named object alive; duplicates never wait for
// or take ownership of it. Windows releases the handle on process exit too.
func reserveMutex(name string) (func(), error) {
	const synchronize = 0x00100000
	h, _, err := pCreateMutexEx.Call(0, uintptr(unsafe.Pointer(utf16(name))), 0, synchronize)
	if h == 0 {
		return nil, err
	}
	if errors.Is(err, syscall.ERROR_ALREADY_EXISTS) {
		pCloseHandle.Call(h)
		return nil, nil
	}
	return func() { pCloseHandle.Call(h) }, nil
}
