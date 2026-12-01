package nohd

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const unsafeSizeofProcessEntry = unsafe.Sizeof(windows.ProcessEntry32{})
