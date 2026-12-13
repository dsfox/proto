package mtproto

import (
	"encoding/binary"
	"runtime"
	"testing"
)

// FuzzObject feeds the decoder what a client could send under its key: the
// session service decodes every message through Object (#315). A panic, an
// allocation far beyond the input, or a stack overflow fails it.
//
//	go test ./mtproto/ -run '^$' -fuzz FuzzObject -fuzztime 10m
func FuzzObject(f *testing.F) {
	ping := words(uint32(CRC32_ping), 1, 2)
	f.Add(ping)
	f.Add(containers(3, 0))
	f.Add(append(words(uint32(CRC32_msg_container), 2), append(message2(ping), message2(ping)...)...))
	f.Add(gzipPackedBytes(ping))
	f.Add(words(uint32(CRC32_vector), 3, 1, 2, 3))
	f.Add(binary.LittleEndian.AppendUint32(nil, uint32(int32(CRC32_msg_copy))))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<16 {
			return
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		d := NewDecodeBuf(b)
		_ = d.Object()
		runtime.ReadMemStats(&after)
		if grew := after.TotalAlloc - before.TotalAlloc; grew > 8*maxUnpacked {
			t.Fatalf("%d bytes allocated for a %d-byte message", grew, len(b))
		}
	})
}
