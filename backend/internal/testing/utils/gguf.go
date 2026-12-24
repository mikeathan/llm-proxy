package utils

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// The value types of a GGUF header that tests write.
const (
	GGUFUint32  uint32 = 4
	GGUFInt32   uint32 = 5
	GGUFFloat32 uint32 = 6
	GGUFString  uint32 = 8
)

// GGUFKey is one key of a model file's header.
type GGUFKey struct {
	Key   string
	Type  uint32
	Value any
}

// WriteGGUF writes a model file with a header and no tensors: a llama with these keys added.
func WriteGGUF(t *testing.T, contextLength uint32, keys ...GGUFKey) string {
	t.Helper()
	all := append([]GGUFKey{
		{"general.architecture", GGUFString, "llama"},
		{"llama.context_length", GGUFUint32, contextLength},
		{"llama.block_count", GGUFUint32, uint32(1)},
	}, keys...)
	var b bytes.Buffer
	put := func(v any) {
		if err := binary.Write(&b, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	text := func(s string) { put(uint64(len(s))); b.WriteString(s) }
	b.WriteString("GGUF")
	put(uint32(3))
	put(uint64(0))
	put(uint64(len(all)))
	for _, kv := range all {
		text(kv.Key)
		put(kv.Type)
		if s, ok := kv.Value.(string); ok {
			text(s)
		} else {
			put(kv.Value)
		}
	}
	b.Write(make([]byte, 64))
	path := filepath.Join(t.TempDir(), "model.gguf")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
