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
	// The most objects one message may decode into. maxUnpacked bounds the
	// bytes, but a four-byte object on the wire becomes a struct many times
	// larger on the heap, so 16 MB of min-size objects inside gzip_packed
	// allocated hundreds of megabytes. No real message holds anywhere near a
	// million objects; a count past this is an amplification attempt (#340).
	maxObjects = 1 << 20
	// The capacity a vector of objects starts with, before appending what it
	// actually decodes. Pre-sizing to the claimed count let a nested lie
	// allocate the backing array for millions of pointers at every level
	// before a single element was read, so the refusal came too late to stop
	// the memory. Growing from a small start keeps the allocation to what was
	// really decoded, which maxObjects bounds (#340).
	initialVectorCap = 64
)

// enter starts decoding one more level of objects, or refuses one too deep.
func (m *DecodeBuf) enter() bool {
	if m.err != nil {
		return false
	}
	if m.objects == nil {
		m.objects = new(int)
	}
	*m.objects++
	if *m.objects > maxObjects {
		m.err = fmt.Errorf("more than %d objects decoded under one message", maxObjects)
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
	return &DecodeBuf{buf: b, size: len(b), depth: m.depth, unpacked: m.unpacked, objects: m.objects}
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
