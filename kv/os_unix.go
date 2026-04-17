//go:build unix

// This file is compiled only on unix-like platforms (linux, darwin, bsd, etc.).
// A sibling file, os_others.go, provides a fallback for everything else.
// The split exists because fsyncing a directory requires the O_DIRECTORY flag
// and a raw fd, which Go only exposes portably on unix via the syscall package.

package kv

import (
	"os"
	"path"
	"syscall"
)

// createFileSync opens `file` for read/write (creating it with mode 0644 if it
// does not already exist) and then fsyncs the containing directory so the
// file's directory entry is guaranteed to be on stable storage.
//
// Why this matters: on unix, creating a file allocates an inode and writes a
// new directory entry, but the directory entry lives in the parent directory's
// own data — which may still be buffered in the kernel page cache. If the
// machine loses power between OpenFile returning and any later fsync on the
// file itself, the file's bytes can be durable while its directory entry is
// not, making the file effectively invisible after reboot. Fsyncing the parent
// directory forces that metadata out to disk.
//
// If syncDir fails we close the just-opened file before returning the error so
// we don't leak a descriptor.
func createFileSync(file string) (*os.File, error) {
	fp, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	if err = syncDir(path.Base(file)); err != nil {
		_ = fp.Close()
		return nil, err
	}
	return fp, err
}

// syncDir opens the directory portion of `file` read-only and calls fsync on
// its file descriptor. syscall is used instead of os.Open because we need
// O_DIRECTORY (which asks the kernel to fail fast if the path is not actually
// a directory) and because opening a directory with os.Open and calling Sync
// is not reliably supported across platforms.
//
// Note: the path.Dir(file) call derives the directory to sync from whatever
// was passed in. If `file` has no directory component (e.g. just a basename),
// path.Dir returns "." — meaning the process's current working directory is
// fsynced rather than some other location.
func syncDir(file string) error {
	flags := os.O_RDONLY | syscall.O_DIRECTORY
	dirfd, err := syscall.Open(path.Dir(file), flags, 0o644)
	if err != nil {
		return err
	}
	defer syscall.Close(dirfd)
	return syscall.Fsync(dirfd)
}
