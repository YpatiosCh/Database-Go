package kv

import (
	"io"
	"os"
)

// Log is an append-only write-ahead log backed by a single file on disk.
// It stores a sequential series of encoded Entry records.
type Log struct {
	FileName string
	file     *os.File
}

// Open opens the log file for reading and writing, creating it if it does not exist.
// The file is opened with permissions 0644 (owner read/write, others read-only).
func (l *Log) Open() (err error) {
	l.file, err = os.OpenFile(l.FileName, os.O_RDWR|os.O_CREATE, 0o644)
	return
}

// Close releases the file handle. Should always be called when the log is no longer needed.
func (l *Log) Close() error {
	return l.file.Close()
}

// Write encodes the given Entry and appends it to the log file.
func (l *Log) Write(ent *Entry) (err error) {
	_, err = l.file.Write(ent.Encode())
	return
}

// Read decodes the next Entry from current file position into ent.
// Returns a bool for EOF and and an error (if any).
func (l *Log) Read(ent *Entry) (eof bool, err error) {
	err = ent.Decode(l.file)
	if err == io.EOF {
		return true, nil
	} else if err != nil {
		return false, err
	} else {
		return false, nil
	}
}
