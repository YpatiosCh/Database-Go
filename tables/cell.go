// Package tables is the start of the typed-row layer that sits on top of the
// raw byte-oriented kv package. Where kv stores arbitrary []byte values, tables
// gives them structure: a row is a sequence of Cells, each Cell is one typed
// value (an int64, a string, ...), and the same on-disk encoding is used for
// both persistence and for the keys we will eventually build to support sorted
// access and indexing.
package tables

import (
	"encoding/binary"
	"errors"
	"slices"
)

// CellType is the one-byte tag that discriminates the variant stored in a Cell.
// The numeric values are part of the on-disk format, so existing constants must
// keep their assigned values forever — only new ones may be added.
type CellType uint8

const (
	// TypeI64 marks a Cell whose payload is a signed 64-bit integer in little-endian
	// two's complement (the same representation Go's int64 uses), encoded as 8 bytes.
	TypeI64 CellType = 1
	// TypeStr marks a Cell whose payload is a length-prefixed byte string:
	// a little-endian uint32 length followed by exactly that many raw bytes.
	// The payload is treated as opaque bytes — there is no UTF-8 validation.
	TypeStr CellType = 2
)

// Cell is a single typed value inside a row. It is a tagged union: only the
// field selected by Type is meaningful, the others are ignored on Encode and
// left at their zero values on Decode. Keeping all variants in one struct
// avoids interface boxing on the hot path at the cost of a few unused bytes
// per cell — fine because cells are short-lived and never held in bulk.
type Cell struct {
	Type CellType
	I64  int64
	Str  []byte
}

// Encode appends this cell's payload bytes to toAppend and returns the
// resulting slice. The Append-style API (rather than returning a fresh []byte)
// lets a row encoder pack many cells into one growing buffer with at most one
// allocation per growth, which matters when a row holds dozens of columns.
//
// Note that Encode does NOT write the Type tag — the caller (the row or page
// layer) is expected to know which CellType to expect at this position from
// the table schema, so storing the tag inline per cell would be redundant.
//
// Per-type wire format:
//
//	TypeI64: 8 bytes, little-endian uint64 reinterpretation of the int64.
//	         Casting through uint64 preserves the bit pattern, so negative
//	         values round-trip exactly (-2 becomes 0xfe ff ff ff ff ff ff ff).
//	TypeStr: 4 bytes little-endian length, followed by len(Str) raw bytes.
//
// Any other Type is a programmer bug — schema validation should have caught
// it long before — so the default arm panics rather than returning an error.
func (c *Cell) Encode(toAppend []byte) []byte {
	switch c.Type {
	case TypeI64:
		return binary.LittleEndian.AppendUint64(toAppend, uint64(c.I64))
	case TypeStr:
		toAppend = binary.LittleEndian.AppendUint32(toAppend, uint32(len(c.Str)))
		return append(toAppend, c.Str...)
	default:
		panic("unreachable")
	}
}

// Decode is the inverse of Encode. It consumes the bytes for one cell from the
// front of data, populates the appropriate field on the receiver (using
// cell.Type to know which variant to read), and returns the unconsumed tail
// together with any error.
//
// The caller is expected to have set cell.Type before calling — Decode does
// not read a type tag from the stream, just like Encode does not write one.
//
// Per-type behaviour:
//
//	TypeI64: requires 8 bytes; decodes them as a little-endian uint64 and
//	         stores the bit-equivalent int64 on cell.I64. Negative values
//	         round-trip correctly because int64↔uint64 is a no-op cast.
//	TypeStr: requires 4 bytes for the little-endian uint32 length, then that
//	         many payload bytes. The payload is copied into cell.Str via
//	         slices.Clone so the returned Cell owns its own backing array
//	         and does not pin the original data buffer in memory — important
//	         when data is a long-lived page or mmap region.
//
// On a successful decode, rest is data advanced past the bytes consumed
// (data[8:] for TypeI64, data[4+size:] for TypeStr) and err is nil. If data
// is too short to contain the cell, Decode returns the original data slice
// unchanged and an error reading "expect more data" so the caller can tell
// where decoding stopped. An unknown cell.Type is treated as a programmer
// error and panics, matching Encode.
func (cell *Cell) Decode(data []byte) (rest []byte, err error) {
	switch cell.Type {
	case TypeI64:
		if len(data) < 8 {
			return data, errors.New("expect more data")
		}
		cell.I64 = int64(binary.LittleEndian.Uint64(data[0:8]))
		return data[8:], nil
	case TypeStr:
		if len(data) < 4 {
			return data, errors.New("expect more data")
		}
		size := int(binary.LittleEndian.Uint32(data[0:4]))
		if len(data) < 4+size {
			return data, errors.New("expect more data")
		}
		cell.Str = slices.Clone(data[4 : 4+size])
		return data[4+size:], nil
	default:
		panic("unreachable")
	}
}
