package mtproto

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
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
	lyingWithin(t, name, b, 1<<20, decode)
}

// lyingWithin is lying with room for limit bytes of allocation.
func lyingWithin(t *testing.T, name string, b []byte, limit uint64, decode func(*DecodeBuf) error) {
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
	if grew := after.TotalAlloc - before.TotalAlloc; grew > limit {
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

// message2 is a msg_container's or msg_copy's message holding body.
func message2(body []byte) []byte {
	b := binary.LittleEndian.AppendUint64(nil, 1)
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(body)))
	return append(b, body...)
}

// containers is levels msg_containers, each holding the next, around a ping
// padded to pad bytes.
func containers(levels, pad int) []byte {
	body := words(uint32(CRC32_ping), 1, 2)
	body = append(body, make([]byte, pad)...)
	for i := 0; i < levels; i++ {
		body = append(words(uint32(CRC32_msg_container), 1), message2(body)...)
	}
	return body
}

func gzipPacked(t *testing.T, plain []byte) []byte {
	t.Helper()
	return gzipPackedBytes(plain)
}

// gzipPackedBytes is plain packed as gzip_packed.
func gzipPackedBytes(plain []byte) []byte {
	var packed bytes.Buffer
	gz := gzip.NewWriter(&packed)
	_, _ = gz.Write(plain)
	_ = gz.Close()
	x := NewEncodeBuf(packed.Len() + 16)
	x.Int(int32(CRC32_gzip_packed))
	x.StringBytes(packed.Bytes())
	return x.GetBuf()
}

func decodeObject(d *DecodeBuf) error {
	if d.Object() == nil && d.GetError() == nil {
		return errors.New("nothing decoded")
	}
	return d.GetError()
}

// Nesting is bounded, so a frame of msg_container in msg_container cannot
// run the decoder out of stack ("fatal error: stack overflow", beyond any
// recover); and a nested message is read where it lies, not copied once per
// level, so a deep one cannot run it out of memory either (#315).
func TestNestingIsBoundedAndNotCopiedPerLevel(t *testing.T) {
	lying(t, "1000 nested containers", containers(1000, 0), decodeObject)
	lying(t, "60 nested containers around 1 MB", containers(60, 1<<20), func(d *DecodeBuf) error {
		if err := decodeObject(d); err != nil {
			t.Errorf("60 nested containers: %v", err)
		}
		return errors.New("decoded, as it should be")
	})
}

// gzip_packed unpacks no more than a message can honestly hold (#315).
func TestAGzipBombIsRefused(t *testing.T) {
	// Up to maxUnpacked is unpacked before the refusal, and the buffer
	// grows by doubling on the way.
	lyingWithin(t, "256 MB of zeros", gzipPacked(t, make([]byte, 256<<20)), 8*maxUnpacked, decodeObject)
}

// What clients really send still decodes: a container of messages, and a
// packed object.
func TestHonestNestingStillDecodes(t *testing.T) {
	if err := decodeObject(NewDecodeBuf(containers(3, 0))); err != nil {
		t.Errorf("3 nested containers: %v", err)
	}
	packed := NewDecodeBuf(gzipPacked(t, append(words(uint32(CRC32_ping), 1, 2), make([]byte, 1<<20)...)))
	if err := decodeObject(packed); err != nil {
		t.Errorf("a packed ping: %v", err)
	}
}

// A boxed type can recurse into itself through the typed decode path, which
// never goes through Object: jsonArray holds Vector<JSONValue>, and a
// JSONValue is a jsonArray again. #315 bounded only Object, so a gzip_packed
// frame of a few KB unpacking to millions of these levels ran the decoder out
// of stack on the typed path - "fatal error: stack overflow", beyond any
// recover, from anybody before any key (#339).
func nestedJSONArray(levels int) []byte {
	const jsonArray, jsonNull = 0xf7444763, 0x3f6d7b68
	b := words(jsonArray) // Object reads this first classId
	for i := 0; i < levels; i++ {
		next := uint32(jsonArray)
		if i == levels-1 {
			next = jsonNull // innermost element has no fields: terminates
		}
		b = append(b, words(uint32(CRC32_vector), 1, next)...)
	}
	return b
}

func TestTypedNestingIsBounded(t *testing.T) {
	lying(t, "300 nested jsonArrays", nestedJSONArray(300), decodeObject)
}

// A Vector<Object> count is believed only as far as the bytes left can hold:
// each element is at least a 4-byte constructor, so a count of a million in a
// few-byte frame is a lie that allocated a million pointers before the first
// element was read (#340).
func TestTypedVectorCountIsBoundedByBytesLeft(t *testing.T) {
	const jsonArray = 0xf7444763
	frame := append(words(jsonArray), words(uint32(CRC32_vector), 1000000)...)
	lying(t, "jsonArray claiming a million elements", frame, decodeObject)
}

// The vector-length refusal has to set dBuf.err, not only return it: a
// constructor's Decode is called as v.Decode(dBuf) with the return discarded,
// so a lie one level below the top - which Object does not guard - would
// otherwise pass as an empty vector and the parent read on from a shifted
// offset (#339, found reviewing #340).
func TestANestedVectorLieIsRefused(t *testing.T) {
	const jsonArray = 0xf7444763
	inner := append(words(jsonArray), words(uint32(CRC32_vector), 1000000)...)
	frame := append(words(jsonArray), words(uint32(CRC32_vector), 1)...)
	frame = append(frame, inner...)
	lying(t, "a jsonArray holding a jsonArray that claims a million", frame, decodeObject)
}

// A vector of objects stops at the first element that will not decode, and the
// refusal reaches the caller. An element's Decode is called with its return
// discarded, so an invalid constructor that only returned an error - as the
// generated default did - left dBuf.err nil: the loop walked the whole claimed
// count allocating an element each time, and the frame decoded "successfully"
// into a vector of broken elements. The default now sets dBuf.err and the loop
// stops on it, so a count of a thousand backed by zeros is refused at element
// zero, not walked to the end (#340, found reviewing the bound).
func TestAVectorOfBadElementsIsRefusedNotWalked(t *testing.T) {
	const jsonArray = 0xf7444763
	const count = 1000
	frame := append(words(jsonArray), words(uint32(CRC32_vector), count)...)
	frame = append(frame, make([]byte, 4*count+64)...) // zeros: enough to pass vectorFits, every element invalid
	v := &JSONValue{}
	err := v.Decode(NewDecodeBuf(frame))
	if err == nil {
		t.Fatalf("a vector of %d invalid elements decoded without an error", count)
	}
	if got := len(v.To_JsonArray().GetValue_VECTORJSONVALUE()); got > initialVectorCap {
		t.Errorf("decoded %d elements before stopping; the loop did not stop at the first bad one (want <= %d)",
			got, initialVectorCap)
	}
}

// Bytes bound the count of one vector, but a four-byte object on the wire
// becomes a far larger struct on the heap, so gzip_packed full of honest,
// min-size objects still amplified. One message decodes into no more than
// maxObjects objects, across its nested buffers (#340). enter counts every
// object and leave does not give the count back, so a wide flat vector hits
// the bound as surely as deep nesting does.
func TestObjectCountIsBoundedPerMessage(t *testing.T) {
	d := NewDecodeBuf(nil)
	for i := 0; i < maxObjects; i++ {
		if !d.enter() {
			t.Fatalf("refused object %d, below the bound of %d", i, maxObjects)
		}
		d.leave() // keep depth low, so this tests the object bound, not the depth bound
	}
	if d.enter() {
		t.Errorf("allowed object %d, past the bound of %d", maxObjects+1, maxObjects)
	}
	if d.GetError() == nil {
		t.Errorf("past the bound, no error was set")
	}
}
