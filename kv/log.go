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
//
// createFileSync is used (rather than a plain os.OpenFile) so that on unix the
// containing directory is fsynced after the file is created. Without this, a crash
// immediately after creating a brand-new log file could leave the directory entry
// unflushed — the file would appear not to exist on restart even if its inode was
// allocated. On non-unix platforms createFileSync falls back to plain OpenFile.
func (log *Log) Open() (err error) {
	log.file, err = createFileSync(log.FileName)
	return err
}

// Close releases the file handle. Should always be called when the log is no longer needed.
func (l *Log) Close() error {
	return l.file.Close()
}

// Write encodes the given Entry and appends it to the log file.
// After the bytes are written, file.Sync() is called so the entry is flushed
// to stable storage before Write returns — this is what makes the log a true
// write-ahead log: KV.Set / KV.Del only update in-memory state after a
// successful Write, so a crash can never leave memory ahead of the log.
func (log *Log) Write(ent *Entry) error {
	if _, err := log.file.Write(ent.Encode()); err != nil {
		return err
	}
	return log.file.Sync()
}

// Read decodes the next Entry from the current file position into ent.
//
// eof=true is returned in three situations, all of which mean "stop replaying":
//   - io.EOF: clean end of file at a record boundary.
//   - io.ErrUnexpectedEOF: the file ends partway through a record. This happens
//     when a previous Write was interrupted (process killed, power loss) after
//     some bytes hit the disk but before the entry was complete.
//   - ErrBadSum: the record's bytes are all there but its CRC32 does not match.
//     The bytes were corrupted on disk, or — more commonly — the OS reordered
//     a partial write so the header looks intact but the payload is garbage.
//
// Collapsing those three cases into "end of log" is what gives KV.Open its
// recovery behaviour: replay every valid entry, then drop everything from the
// first damaged byte onward. Any other IO error is propagated to the caller.
func (l *Log) Read(ent *Entry) (eof bool, err error) {
	err = ent.Decode(l.file)
	if err == io.EOF || err == io.ErrUnexpectedEOF || err == ErrBadSum {
		return true, nil
	} else if err != nil {
		return false, err
	} else {
		return false, nil
	}
}
