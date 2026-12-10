package mtproto

import (
	"encoding/binary"
	"runtime"
	"testing"
)

// A count or a length read off the wire is believed only as far as the bytes
// that follow it can hold (#315). The gateway decodes handshake messages from
// anybody; a negative length panicked it, and a count of 2^31-1 in a 28-byte
// frame asked for gigabytes and ended it with "out of memory", which no
// recover can catch.

func words(values ...uint32) []byte {
	b := make([]byte, 0, 4*len(values))
	for _, v := range values {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	return b
}

// lying runs decode on b and fails if it panics, lets the lie through, or
// allocates as if the lie were true.
func lying(t *testing.T, name string, b []byte, decode func(*DecodeBuf) error) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("%s: panicked: %v", name, r)
			}
		}()
		return decode(NewDecodeBuf(b))
	}()
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Errorf("%s: decoded without an error", name)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Errorf("%s: allocated %d bytes for a %d-byte input", name, grew, len(b))
	}
}

func TestACountOrLengthIsBelievedOnlyAsFarAsTheBytesGo(t *testing.T) {
	const huge = 0x7fffffff
	vector := uint32(CRC32_vector)
	for name, decode := range map[string]func(*DecodeBuf){
		"VectorInt":    func(d *DecodeBuf) { d.VectorInt() },
		"VectorLong":   func(d *DecodeBuf) { d.VectorLong() },
		"VectorString": func(d *DecodeBuf) { d.VectorString() },
		"VectorBytes":  func(d *DecodeBuf) { d.VectorBytes() },
	} {
		lying(t, name+" of 2^31-1", words(vector, huge, 1), func(d *DecodeBuf) error { decode(d); return d.GetError() })
	}
	for name, read := range map[string]func(*DecodeBuf, int) []byte{
		"Bytes":       (*DecodeBuf).Bytes,
		"BytesNoCopy": (*DecodeBuf).BytesNoCopy,
	} {
		lying(t, name+"(-1)", words(1, 2, 3, 4), func(d *DecodeBuf) error { read(d, -1); return d.GetError() })
	}
	lying(t, "msg_container of 2^31-1", words(huge, 1, 2, 3), func(d *DecodeBuf) error {
		return new(TLMsgContainer).Decode(d)
	})
	lying(t, "a message of -1 bytes", words(1, 1, 0, 0xffffffff, 1, 2), func(d *DecodeBuf) error {
		return new(TLMessage2).Decode(d)
	})
}
