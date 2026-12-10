package winui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	unicodeUTF16 "unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"todo-desktop/internal/i18n"
)

var (
	commonDialogs     = windows.NewLazySystemDLL("comdlg32.dll")
	getOpenFileName   = commonDialogs.NewProc("GetOpenFileNameW")
	commonDialogError = commonDialogs.NewProc("CommDlgExtendedError")
)

// openFileName matches the Windows OPENFILENAMEW structure, including its
// trailing fields added in Windows 2000.
type openFileName struct {
	size          uint32
	owner         hwnd
	instance      uintptr
	filter        *uint16
	customFilter  *uint16
	maxFilter     uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defaultExt    *uint16
	customData    uintptr
	hook          uintptr
	templateName  *uint16
	reserved      uintptr
	reservedFlags uint32
	flagsEx       uint32
}

func chooseHolidayFiles(owner hwnd) ([]string, error) {
	const (
		hideReadOnly     = 0x00000004
		noChangeDir      = 0x00000008
		allowMultiselect = 0x00000200
		pathMustExist    = 0x00000800
		fileMustExist    = 0x00001000
		explorer         = 0x00080000
		dontAddToRecent  = 0x02000000
		bufferTooSmall   = 0x3003
	)
	filter := unicodeUTF16.Encode([]rune(tr("holiday.picker.filter") + " (*.json)\x00*.json\x00\x00"))
	file := make([]uint16, 32768)
	params := openFileName{
		owner: owner, filter: &filter[0], filterIndex: 1,
		file: &file[0], maxFile: uint32(len(file)),
		title: windows.StringToUTF16Ptr(tr("holiday.picker.title")),
		flags: hideReadOnly | noChangeDir | allowMultiselect | pathMustExist | fileMustExist | explorer | dontAddToRecent,
	}
	params.size = uint32(unsafe.Sizeof(params))
	ok, _, _ := getOpenFileName.Call(uintptr(unsafe.Pointer(&params)))
	runtime.KeepAlive(&params)
	if ok == 0 {
		code, _, _ := commonDialogError.Call()
		switch code {
		case 0:
			return nil, nil // The user closed the dialog without choosing a file.
		case bufferTooSmall:
			return nil, i18n.Error("holiday.picker.tooMany")
		default:
			return nil, i18n.Error("holiday.picker.failed", fmt.Sprintf("0x%X", code))
		}
	}
	return selectedHolidayFilePaths(file, int(params.fileOffset))
}

// Explorer-style results hold a full path for one file, or a directory
// followed by NUL-delimited filenames when multiple files were selected.
func selectedHolidayFilePaths(buffer []uint16, offset int) ([]string, error) {
	invalid := i18n.Error("holiday.picker.invalidPaths")
	end := slices.Index(buffer, 0)
	if end <= 0 {
		return nil, invalid
	}
	first := windows.UTF16ToString(buffer[:end])
	if offset < end {
		return []string{first}, nil
	}
	if offset != end+1 || offset >= len(buffer) || buffer[offset] == 0 {
		return nil, invalid
	}
	rest := buffer[offset:]
	var paths []string
	for len(rest) != 0 {
		end := slices.Index(rest, 0)
		if end == 0 {
			return paths, nil
		}
		if end < 0 {
			break
		}
		paths = append(paths, filepath.Join(first, windows.UTF16ToString(rest[:end])))
		rest = rest[end+1:]
	}
	return nil, invalid
}
