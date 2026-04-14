package kv

import (
	"encoding/binary"
	"io"
)

// Entry represents a single key-value pair in the store.
// Both key and value are raw byte slices to support arbitrary binary data.
type Entry struct {
	key []byte
	val []byte
}

// Encode serializes the Entry into a binary format suitable for storage or transmission.
// The wire format is:
//
// [4 bytes: key length][4 bytes: value lenght][key bytes][value bytes]
//
// All integers are encoded in little-endian byte order.
func (ent *Entry) Encode() []byte {
	data := make([]byte, 4+4+len(ent.key)+len(ent.val))
	binary.LittleEndian.PutUint32(data[0:4], uint32(len(ent.key)))
	binary.LittleEndian.PutUint32(data[4:8], uint32(len(ent.val)))
	copy(data[8:], ent.key)
	copy(data[8+len(ent.key):], ent.val)
	return data
}

// Decode deserializes an Entry from the given reader, reversing the Encode format.
// It first reads the 8-byte header to determine the key and value lengths, then reads
// exactly that many bytes for each. The reader is consumed sequetntially, so the
// caller does not need to know the total size od the entry in advance.
// Returns an error if the reader is exhausted prematurely or an IO erros occurs.
func (ent *Entry) Decode(r io.Reader) error {
	// read fixed-size header containing key and value lengths
	lengths := make([]byte, 8)
	if _, err := io.ReadFull(r, lengths); err != nil {
		return err
	}

	// parse key and value lengths
	keyLen := binary.LittleEndian.Uint32(lengths[0:4])
	valLen := binary.LittleEndian.Uint32(lengths[4:8])

	// read exactly keyLen bytes into the key field
	ent.key = make([]byte, keyLen)
	if _, err := io.ReadFull(r, ent.key); err != nil {
		return err
	}

	// read exactly valLen bytes into val field
	ent.val = make([]byte, valLen)
	if _, err := io.ReadFull(r, ent.val); err != nil {
		return err
	}

	return nil
}
