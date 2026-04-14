package kv

import "bytes"

// KV is a persistent key-value store backed by an append-only log on disk
// and an in-memory map for fast reads. The log is the source of truth —
// the in-memory map is reconstructed from it on every Open.
type KV struct {
	log Log               // append-only write-ahead log for durability
	mem map[string][]byte // in-memory cache of the current database state
}

// Open initializes the store by opening the log file and replaying all entries
// into memory to reconstruct the current state. Tombstone entries (deleted=true)
// remove keys from the map; live entries upsert them.
func (kv *KV) Open() error {
	if err := kv.log.Open(); err != nil {
		return err
	}

	kv.mem = map[string][]byte{}
	for {
		ent := Entry{}
		eof, err := kv.log.Read(&ent)
		if err != nil {
			return err
		}
		if eof {
			break
		}

		if ent.deleted {
			// tombstone entry: remove the key from the in-memory map
			delete(kv.mem, string(ent.key))
		} else {
			// live entry: upsert the key-value pair into the in-memory map
			kv.mem[string(ent.key)] = ent.val
		}
	}
	return nil
}

// Close flushes and releases the underlying log file.
func (kv *KV) Close() error { return kv.log.Close() }

// Get retrieves the value for the given key from the in-memory map.
// Returns (val, true, nil) if found, or (nil, false, nil) if the key does not exist.
func (kv *KV) Get(key []byte) (val []byte, ok bool, err error) {
	val, ok = kv.mem[string(key)]
	return
}

// Set writes the key-value pair to the log and updates the in-memory map.
// Returns updated=true if the database state changed (new key or different value).
// The log is written before memory to ensure durability — if the log write fails,
// the in-memory state is left unchanged.
func (kv *KV) Set(key []byte, val []byte) (updated bool, err error) {
	currentValue, ok := kv.mem[string(key)]

	if !ok || !bytes.Equal(currentValue, val) {
		ent := Entry{key: key, val: val}

		// write to log first — if this fails, memory is not updated
		if err = kv.log.Write(&ent); err != nil {
			return
		}
		kv.mem[string(key)] = val
		updated = true
	}
	return
}

// Del removes the key from the store by writing a tombstone entry to the log
// and deleting the key from the in-memory map.
// Returns deleted=true if the key existed and was removed.
// If the key does not exist, no log write is performed and deleted=false is returned.
// The log is written before memory to ensure durability — if the log write fails,
// the in-memory state is left unchanged.
func (kv *KV) Del(key []byte) (deleted bool, err error) {
	if _, deleted = kv.mem[string(key)]; deleted {
		ent := Entry{key: key, deleted: true}

		// write tombstone to log first — if this fails, memory is not updated
		if err = kv.log.Write(&ent); err != nil {
			return
		}
		delete(kv.mem, string(key))
	}
	return
}
