package kv

import (
	"encoding/binary"
	"io"
)

// Entry represents a single key-value pair in the store.
// Both key and value are raw byte slices to support arbitrary binary data.
// Deleted entries act as tombstones — the key is retained so the log replay
// knows which key to remove when reconstructing state.
type Entry struct {
	key     []byte
	val     []byte
	deleted bool
}

// Encode serializes the Entry into a binary format suitable for storage or transmission.
// The wire format is:
//
//	[4 bytes: key length][4 bytes: val length][1 byte: deleted flag][key bytes][val bytes]
//
// For tombstone entries (deleted=true), val length is omitted and no val bytes are written.
// The key is always written so the log replay can identify which key was deleted.
// All integers are encoded in little-endian byte order.
func (ent *Entry) Encode() []byte {
	data := make([]byte, 4+4+1+len(ent.key)+len(ent.val))
	binary.LittleEndian.PutUint32(data[0:4], uint32(len(ent.key)))
	copy(data[9:], ent.key)

	if ent.deleted {
		data[8] = 1
	} else {
		binary.LittleEndian.PutUint32(data[4:8], uint32(len(ent.val)))
		copy(data[9+len(ent.key):], ent.val)
	}

	return data
}

// Decode deserializes an Entry from the given reader, reversing the Encode format.
// It reads the fixed 9-byte header to determine key length, val length, and deleted flag,
// then reads the key and (if not a tombstone) the val from the stream sequentially.
// The caller does not need to know the total size of the entry in advance.
// Returns an error if the reader is exhausted prematurely or an IO error occurs.
func (ent *Entry) Decode(r io.Reader) error {
	// read the fixed 9-byte header: [keyLen uint32][valLen uint32][deleted byte]
	header := make([]byte, 9)
	if _, err := io.ReadFull(r, header); err != nil {
		return err
	}

	// parse key and value lengths
	keyLen := binary.LittleEndian.Uint32(header[0:4])
	valLen := binary.LittleEndian.Uint32(header[4:8])

	deleted := header[8]

	// always read the key — tombstones retain the key to identify which entry was deleted
	ent.key = make([]byte, keyLen)
	if _, err := io.ReadFull(r, ent.key); err != nil {
		return err
	}

	if deleted != 0 {
		// tombstone entry: mark as deleted, val is not stored
		ent.deleted = true
	} else {
		// read exactly valLen bytes into val field
		ent.val = make([]byte, valLen)
		if _, err := io.ReadFull(r, ent.val); err != nil {
			return err
		}
	}
	return nil
}
