package mtproto

import (
	"bytes"
	"fmt"
	"io"
)

// What one message off the wire may cost to decode (#315). Containers,
// copies and gzip_packed nest objects inside messages, each level a new
// DecodeBuf, and the decoder recursed and unpacked as far as the sender
// asked: a frame of nested containers ran it out of stack, and a 261 KB
// gzip_packed unpacked to gigabytes - fatal errors that no recover catches,
// from anybody, before any key. A nested buffer inherits its parent's depth
// and the bytes already unpacked under the same message.
const (
	// The deepest a client nests objects is a handful of levels (an
	// invokeWithLayer around initConnection around a request around its
	// media); JSON in initConnection adds a few more.
	maxObjectDepth = 64
	// The most gzip_packed may unpack under one message: the largest frame
	// the gateway accepts.
	maxUnpacked = 16 << 20
	// The most struct-heap bytes one message may decode into. Counting objects
	// does not bound memory: a four-byte object on the wire becomes a struct
	// many times larger on the heap (mtproto.Update is one 2344-byte struct for
	// every update constructor), so a vector of a million min-size objects that
	// passes maxVectorLen and vectorFits still allocates gigabytes. Each object
	// charges its own struct size as it decodes, and a message past this budget
	// is an amplification attempt. The budget leaves a single message's decode
	// inside the container's memory limit with the rest of the server (#340).
	maxHeapBytes = 512 << 20
	// The capacity a vector of objects starts with, before appending what it
	// actually decodes. Pre-sizing to the claimed count let a nested lie
	// allocate the backing array for millions of pointers at every level
	// before a single element was read, so the refusal came too late to stop
	// the memory. Growing from a small start keeps the allocation to what was
	// really decoded, which the heap budget bounds (#340).
	initialVectorCap = 64
)

// enter starts decoding one more level of objects, charging size for the
// struct this object will occupy on the heap, or refuses one too deep or past
// the heap budget. size is the object's own struct size (unsafe.Sizeof of the
// concrete type on the typed path); the dynamic Object() path passes 0, since
// the object it dispatches to charges its real size in its own Decode.
func (m *DecodeBuf) enter(size uintptr) bool {
	if m.err != nil {
		return false
	}
	if m.heapBytes == nil {
		m.heapBytes = new(int)
	}
	*m.heapBytes += int(size)
	if *m.heapBytes > maxHeapBytes {
		m.err = fmt.Errorf("more than %d bytes of objects decoded under one message", maxHeapBytes)
		return false
	}
	if m.depth >= maxObjectDepth {
		m.err = fmt.Errorf("objects nested deeper than %d", maxObjectDepth)
		return false
	}
	m.depth++
	return true
}

func (m *DecodeBuf) leave() {
	m.depth--
}

// vectorFits says whether a vector of n objects can fit in the bytes left:
// every element is at least a 4-byte constructor, so a count larger than a
// quarter of what remains is a lie that would allocate far beyond the frame
// (a 12-byte frame claimed a million elements and allocated 200 MB) (#340).
func (m *DecodeBuf) vectorFits(n int32) bool {
	return n >= 0 && int(n) <= (m.size-m.off)/4
}

// nested is a buffer for b, an object inside the one being decoded.
func (m *DecodeBuf) nested(b []byte) *DecodeBuf {
	if m.unpacked == nil {
		m.unpacked = new(int)
	}
	return &DecodeBuf{buf: b, size: len(b), depth: m.depth, unpacked: m.unpacked, heapBytes: m.heapBytes}
}

// unpack copies what gz holds into out, refusing to unpack more than is left
// of maxUnpacked under this message.
func (m *DecodeBuf) unpack(gz io.Reader, out *bytes.Buffer) error {
	if m.unpacked == nil {
		m.unpacked = new(int)
	}
	left := maxUnpacked - *m.unpacked
	n, err := io.Copy(out, io.LimitReader(gz, int64(left)+1))
	*m.unpacked += int(n)
	if err != nil {
		return err
	}
	if n > int64(left) {
		return fmt.Errorf("gzip_packed: more than %d bytes unpacked under one message", maxUnpacked)
	}
	return nil
}
