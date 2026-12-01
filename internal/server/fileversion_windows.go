package server

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// fileVersionString returns an exe's FileVersion string (e.g. "3.4.95032").
func fileVersionString(path string) (string, error) {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || size == 0 {
		return "", errors.New("no version info")
	}
	buf := make([]byte, size)
	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&buf[0])); err != nil {
		return "", err
	}
	for _, lang := range []string{"040904b0", "040904e4", "000004b0"} {
		var p unsafe.Pointer
		var n uint32
		if windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\StringFileInfo\`+lang+`\FileVersion`, unsafe.Pointer(&p), &n) == nil && n > 0 {
			return strings.TrimSpace(windows.UTF16PtrToString((*uint16)(p))), nil
		}
	}
	return "", errors.New("no FileVersion")
}
