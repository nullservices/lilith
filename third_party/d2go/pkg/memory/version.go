package memory

import (
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var versionOverride int // 0 = auto

// SetVersionOverride pins the build code used for table dispatch (the
// gameVersion setting). Pass 0 to restore auto-detection.
func SetVersionOverride(code int) {
	versionOverride = code
}

// resolveVersionCode returns the game build code to dispatch on: the last
// component of the version string (3.4.95032 -> 95032). When only the fixed
// version is readable, its 16-bit build field is widened back to a known code
// (29496 -> 95032).
func resolveVersionCode(exePath string) int {
	if versionOverride != 0 {
		return versionOverride
	}
	size, err := windows.GetFileVersionInfoSize(exePath, nil)
	if err != nil || size == 0 {
		return 0
	}
	buf := make([]byte, size)
	if err := windows.GetFileVersionInfo(exePath, 0, size, unsafe.Pointer(&buf[0])); err != nil {
		return 0
	}
	if code := versionStringBuild(buf); code != 0 {
		return code
	}
	var ptr unsafe.Pointer
	var l uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\`, unsafe.Pointer(&ptr), &l); err != nil {
		return 0
	}
	info := (*windows.VS_FIXEDFILEINFO)(ptr)
	return widenBuild(int(info.FileVersionLS >> 16))
}

func versionStringBuild(buf []byte) int {
	var trans unsafe.Pointer
	var tl uint32
	langs := []string{"040904b0", "040904e4", "000004b0"}
	if windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&trans), &tl) == nil && tl >= 4 {
		t := (*[2]uint16)(trans)
		langs = append([]string{strings.ToLower(hex4(t[0]) + hex4(t[1]))}, langs...)
	}
	for _, lang := range langs {
		for _, key := range []string{"FileVersion", "ProductVersion"} {
			var p unsafe.Pointer
			var n uint32
			if windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\StringFileInfo\`+lang+`\`+key, unsafe.Pointer(&p), &n) != nil || n == 0 {
				continue
			}
			s := windows.UTF16PtrToString((*uint16)(p))
			if code := parseBuild(s); code != 0 {
				return code
			}
		}
	}
	return 0
}

// parseBuild returns the last dotted component of a version string.
func parseBuild(s string) int {
	parts := strings.FieldsFunc(strings.TrimSpace(s), func(r rune) bool { return r == '.' || r == ',' || r == ' ' })
	for i := len(parts) - 1; i >= 0; i-- {
		if n, err := strconv.Atoi(parts[i]); err == nil && n > 0 {
			return n
		}
	}
	return 0
}

// widenBuild maps a 16-bit fixed-info build back to the full code.
func widenBuild(b int) int {
	for _, v := range knownVersions {
		if v&0xFFFF == b {
			return v
		}
	}
	return b
}

func hex4(v uint16) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[v>>12&0xF], digits[v>>8&0xF], digits[v>>4&0xF], digits[v&0xF]})
}

// ResolveVersionCodeForProcess exposes the resolved build code for probes.
func ResolveVersionCodeForProcess(p *Process) int {
	return resolveVersionCode(p.exePath)
}
