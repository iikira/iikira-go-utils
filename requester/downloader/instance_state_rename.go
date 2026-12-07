//go:build !windows
// +build !windows

package downloader

import "os"

func replaceFile(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}
