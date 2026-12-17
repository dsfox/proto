package mtproto

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
)

// TestMain measures the heap cap once before any test runs, so its one-time
// walk of the registry is not charged to whichever test first decodes an object
// (the allocation-sensitive tests below measure per-decode bytes).
func TestMain(m *testing.M) {
	maxObjectHeapOnce.Do(measureMaxObjectHeap)
	os.Exit(m.Run())
}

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

// The review's amplification, end to end: updates#74ae4240 carries a
// Vector<Update>, and every element, whatever its constructor, decodes into
// one 2344-byte Update struct. A vector of updateConfig (four bytes each on
// the wire) passes maxVectorLen and vectorFits, yet enough of them would
// allocate past the container's memory limit. The heap budget refuses the
// vector partway, so the decode stays inside the budget rather than running
// the process out of memory (#340). A count-of-objects bound did not: 230000
// is well under maxObjects, so the old bound let this frame through.
func TestAFatStructVectorStaysWithinTheHeapBudget(t *testing.T) {
	const updateConfig = 0xa229dd06
	const count = 230000 // past maxHeapBytes/sizeof(Update), four wire bytes each
	frame := words(uint32(CRC32_vector), uint32(count))
	elem := words(uint32(updateConfig))
	for i := 0; i < count; i++ {
		frame = append(frame, elem...)
	}
	obj := MakeTLUpdates(&Updates{Constructor: 0x74ae4240})
	err := obj.Decode(NewDecodeBuf(frame))
	// The budget must stop the vector partway, not let it run to the claimed
	// count. len < count proves the loop stopped; a count bound or an infinite
	// budget would decode all of them and only then fail on the next field.
	if got := len(obj.GetUpdates()); got >= count {
		t.Fatalf("decoded all %d elements; the heap budget did not stop the vector", got)
	}
	if err == nil || !strings.Contains(err.Error(), "bytes decoded") {
		t.Errorf("want a heap-budget refusal, got %v", err)
	}
}

// The dynamic path amplifies the same way and must be bounded the same way. A
// msg_container of small bodies dispatches each through the class-id registry:
// NewTLObjectByClassID runs the factory, which allocates the fat union
// (MakeTLUpdateConfig(nil) builds a 2344-byte Update) before the thin wrapper's
// Decode runs, so charging that wrapper's size undercounted and a container of
// four-byte bodies ran to gigabytes. The flat per-object charge closes it
// whatever path allocated the object - this is the case the typed-vector test
// above did not cover (#340).
func TestAMsgContainerOfFatObjectsStaysWithinTheHeapBudget(t *testing.T) {
	const updateConfig = 0xa229dd06
	const count = 300000 // past maxHeapBytes/maxObjectHeap, a 20-byte message each
	frame := words(uint32(CRC32_msg_container), uint32(count))
	msg := message2(words(uint32(updateConfig)))
	for i := 0; i < count; i++ {
		frame = append(frame, msg...)
	}
	d := NewDecodeBuf(frame)
	// The container stops partway, not at the claimed count. A charge that
	// missed the dynamic path would dispatch all of them and only then fail.
	if container, ok := d.Object().(*TLMsgContainer); ok && container != nil {
		if got := len(container.Messages); got >= count {
			t.Fatalf("dispatched all %d messages; the heap budget did not stop the container", got)
		}
	}
	if d.GetError() == nil || !strings.Contains(d.GetError().Error(), "bytes decoded") {
		t.Errorf("want a heap-budget refusal, got %v", d.GetError())
	}
}

// A vector of primitives amplifies through its backing array, not the object
// path: VectorBytes pre-sizes make([][]byte, n) to a claimed count of up to a
// quarter of the bytes left, and a 24-byte slice header per element turns a
// 16 MiB frame into a 96 MiB allocation that no enter charges. charge() on the
// backing array refuses it before the make, so the primitive path is bounded
// like the object path (#340).
func TestAPrimitiveVectorBackingArrayChargesTheBudget(t *testing.T) {
	const count = 4 << 20 // 24 bytes each is past maxHeapBytes; count*4 wire bytes keep the count honest
	frame := words(uint32(CRC32_vector), uint32(count))
	frame = append(frame, make([]byte, count*4)...)
	d := NewDecodeBuf(frame)
	x := d.VectorBytes()
	if d.GetError() == nil || !strings.Contains(d.GetError().Error(), "bytes decoded") {
		t.Fatalf("want a heap-budget refusal of the backing array, got %v (len %d)", d.GetError(), len(x))
	}
}

// A count of objects does not bound memory: a four-byte object on the wire
// becomes a far larger struct on the heap (mtproto.Update is one 2344-byte
// struct for every update constructor), so a vector of a million min-size
// objects that passes maxVectorLen and vectorFits still allocates gigabytes.
// One message charges each object maxObjectHeap - the widest struct any type
// retains, measured from the registry - and decodes into no more than
// maxHeapBytes of them, across its nested buffers (#340). enter adds the charge
// and leave does not give it back, so a wide flat vector hits the budget as
// surely as deep nesting does.
func TestHeapBytesAreBoundedPerMessage(t *testing.T) {
	if maxObjectHeap <= 0 {
		t.Fatalf("maxObjectHeap must be measured positive from the registry, got %d", maxObjectHeap)
	}
	d := NewDecodeBuf(nil)
	allowed := maxHeapBytes / maxObjectHeap
	for i := 0; i < allowed; i++ {
		if !d.enter() {
			t.Fatalf("refused object %d at %d bytes, below the budget of %d", i, i*maxObjectHeap, maxHeapBytes)
		}
		d.leave() // keep depth low, so this tests the byte budget, not the depth bound
	}
	if d.enter() {
		t.Errorf("allowed an object past the budget of %d bytes", maxHeapBytes)
	}
	if d.GetError() == nil {
		t.Errorf("past the budget, no error was set")
	}
}
