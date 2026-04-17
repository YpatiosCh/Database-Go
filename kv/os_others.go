//go:build !unix

// This file is compiled on every non-unix target (windows, plan9, js, wasip1, ...).
// On those platforms Go does not give us a portable way to fsync a directory,
// so createFileSync degrades to a plain OpenFile. The durability guarantee for
// the directory entry then falls back to whatever the host OS and filesystem
// provide on their own. The unix-specific counterpart lives in os_unix.go.

package kv

import "os"

// createFileSync opens `file` for read/write, creating it with mode 0644 if it
// does not exist. Unlike the unix build, this fallback does not perform a
// directory fsync — there is no corresponding portable syscall available here.
func createFileSync(file string) (*os.File, error) {
	return os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o644)
}
