package utils

import "d2rm.local/lilith/internal/utils/winproc"

func init() {
    winproc.SetProcessDpiAware.Call()
}
