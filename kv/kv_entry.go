package kv

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
)

var ErrBadSum = errors.New("bad checksum")

// Entry represents a single key-value pair in the store.
// Both key and value are raw byte slices to support arbitrary binary data.
// Deleted entries act as tombstones — the key is retained so the log replay
// knows which key to remove when reconstructing state.
type Entry struct {
	key     []byte
	val     []byte
	deleted bool
}

// Encode serializes the Entry into a binary format suitable for on-disk storage.
// The wire format is:
//
//	[4 bytes: crc32 checksum][4 bytes: key length][4 bytes: val length][1 byte: deleted flag][key bytes][val bytes]
//
// The CRC32 (IEEE polynomial) is computed over every byte that follows it —
// key length, val length, deleted flag, key bytes, val bytes — and lets Decode
// detect partial writes (a crash mid-Write) and on-disk bit rot.
//
// For tombstone entries (deleted=true), val length is written as zero and no
// val bytes follow. The key is always written so log replay can identify which
// key was deleted.
//
// All integers are encoded in little-endian byte order.
func (ent *Entry) Encode() []byte {
	data := make([]byte, 4+4+4+1+len(ent.key)+len(ent.val))
	binary.LittleEndian.PutUint32(data[4:8], uint32(len(ent.key)))
	copy(data[13:], ent.key)

	if ent.deleted {
		data[12] = 1
	} else {
		binary.LittleEndian.PutUint32(data[8:12], uint32(len(ent.val)))
		copy(data[13+len(ent.key):], ent.val)
	}

	binary.LittleEndian.PutUint32(data[0:4], crc32.ChecksumIEEE(data[4:]))
	return data
}

// Decode deserializes an Entry from the given reader, reversing the Encode format.
// It reads the fixed 13-byte header (crc + key length + val length + deleted flag),
// then reads keyLen+valLen payload bytes in a single ReadFull, and finally verifies
// the stored CRC32 against one freshly computed over header[4:] and the payload.
// The key and (when not a tombstone) val slices on the returned Entry alias into
// that single payload buffer, so no extra allocation is needed for the data.
//
// Possible returns:
//   - nil on a successful decode
//   - io.EOF at a clean end of file (no header bytes available)
//   - io.ErrUnexpectedEOF if the stream ends mid-record (e.g. log truncated mid-Write)
//   - ErrBadSum if the checksum does not match the bytes that follow it
//   - any other IO error from the underlying reader
func (ent *Entry) Decode(r io.Reader) error {
	// read the fixed 13-byte header: [crc32 uint32][keyLen uint32][valLen uint32][deleted byte]
	header := make([]byte, 13)
	if _, err := io.ReadFull(r, header); err != nil {
		return err
	}

	// parse key and value lengths
	klen := binary.LittleEndian.Uint32(header[4:8])
	vlen := binary.LittleEndian.Uint32(header[8:12])

	deleted := header[12]

	data := make([]byte, klen+vlen)
	if _, err := io.ReadFull(r, data); err != nil {
		return err
	}

	h := crc32.NewIEEE()
	h.Write(header[4:])
	h.Write(data)
	if h.Sum32() != binary.LittleEndian.Uint32(header[0:4]) {
		return ErrBadSum
	}

	ent.key = data[:klen]
	if deleted != 0 {
		ent.deleted = true
	} else {
		ent.deleted = false
		ent.val = data[klen:]
	}
	return nil
}
