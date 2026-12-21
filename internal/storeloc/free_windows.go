//go:build windows

package storeloc

import "golang.org/x/sys/windows"

// freeBytes is the space the caller can still write on the volume holding
// dir; ok is false when it cannot be read.
func freeBytes(dir string) (int64, bool) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, false
	}
	var avail, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &total, &free); err != nil {
		return 0, false
	}
	return int64(avail), true
}
