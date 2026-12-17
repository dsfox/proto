package mtproto

import (
	"bytes"
	"fmt"
	"io"
	"reflect"
	"sync"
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
	// passes maxVectorLen and vectorFits still allocates gigabytes. Every object
	// charges maxObjectHeap as it decodes, whatever path allocated it, so a
	// message past this budget is an amplification attempt. The budget binds one
	// message, but the session decodes many at once (a goroutine per auth key,
	// and an auth key needs no login), so this cap times the concurrent decodes
	// must stay inside the container's memory limit (2 GiB), not just one decode.
	// 64 MiB is far above any honest message (a frame is capped at 16 MiB on the
	// wire, and an honest decode holds about what it reads - amplification is the
	// server-only fat unions a client never sends), and it holds tens of
	// concurrent amplification attempts under the limit where 512 MiB held three.
	// A process-wide budget that removes the dependence on concurrency is #349
	// (#340).
	maxHeapBytes = 64 << 20
	// The capacity a vector of objects starts with, before appending what it
	// actually decodes. Pre-sizing to the claimed count let a nested lie
	// allocate the backing array for millions of pointers at every level
	// before a single element was read, so the refusal came too late to stop
	// the memory. Growing from a small start keeps the allocation to what was
	// really decoded, which the heap budget bounds (#340).
	initialVectorCap = 64
)

// maxObjectHeap is the most heap one decoded object retains: the largest, over
// every registered type, of the concrete struct plus the bare union it points
// to (mtproto.Update and its kin are one wide struct holding every
// constructor's fields). It is measured from the registry, not guessed, so it
// tracks the schema. The charge is flat and per object because the size an
// object retains must not depend on which path decoded it: the typed vector
// loop, the dynamic Object() dispatch and the registry factory each allocate
// the same object, and charging unsafe.Sizeof of whichever struct that path
// happened to hold let the dynamic path (which allocates the fat union in the
// factory but runs only the thin wrapper's Decode) undercharge and amplify.
// Deeper objects decode through their own enter, so one level per charge is the
// whole footprint (#340).
//
// It is measured once on the first decode, not in init: the registry is filled
// by init functions across the package's files (mls.go, invite.go,
// mls_update.go register last), and a measurement in this file's init would run
// before theirs and miss their types.
var (
	maxObjectHeap     int
	maxObjectHeapOnce sync.Once
)

func measureMaxObjectHeap() {
	for _, newObject := range clazzIdRegisters2 {
		if newObject == nil {
			continue
		}
		if n := retainedHeap(newObject()); n > maxObjectHeap {
			maxObjectHeap = n
		}
	}
	if maxObjectHeap == 0 {
		// The registry is generated and never empty; a zero here would make the
		// budget count nothing. Fail loud rather than decode unbounded.
		panic("mtproto: maxObjectHeap is zero; the class-id registry is empty")
	}
}

// retainedHeap is the concrete struct's own size plus, if it points to a bare
// union through Data2, that union's size - the heap one such object holds at
// one level of decode.
func retainedHeap(o TLObject) int {
	v := reflect.ValueOf(o)
	if v.Kind() != reflect.Ptr || v.IsNil() {
		return 0
	}
	v = v.Elem()
	size := int(v.Type().Size())
	if data2 := v.FieldByName("Data2"); data2.IsValid() && data2.Kind() == reflect.Ptr {
		size += int(data2.Type().Elem().Size())
	}
	return size
}

// charge adds n bytes to this message's heap budget and reports whether it
// stayed within it. Every allocation the decoder makes charges here - an object
// in enter, and the backing array of a vector of primitives (VectorBytes and
// its kin pre-size that array to a claimed count, up to a quarter of the bytes
// left, so a 24-byte slice header per element amplifies the wire six-fold).
// Charging all of them, not only objects, is what bounds one message's heap
// whatever path the input took (#340).
func (m *DecodeBuf) charge(n int) bool {
	if m.err != nil {
		return false
	}
	if m.heapBytes == nil {
		m.heapBytes = new(int)
	}
	*m.heapBytes += n
	if *m.heapBytes > maxHeapBytes {
		m.err = fmt.Errorf("more than %d bytes decoded under one message", maxHeapBytes)
		return false
	}
	return true
}

// enter starts decoding one more object, charging maxObjectHeap for the heap it
// will retain, or refuses one too deep or past the heap budget. The charge is
// flat so no decode path can undercharge (see maxObjectHeap) (#340).
func (m *DecodeBuf) enter() bool {
	if m.err != nil {
		return false
	}
	maxObjectHeapOnce.Do(measureMaxObjectHeap)
	if !m.charge(maxObjectHeap) {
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

// nested is a buffer for b, an object inside the one being decoded. The child
// shares the parent's unpacked and heap counters, so the budget covers the
// whole message. Both are allocated here if the parent has not entered yet (a
// container decoded straight onto a fresh buffer), so a child never starts its
// own counter and escapes the shared budget.
func (m *DecodeBuf) nested(b []byte) *DecodeBuf {
	if m.unpacked == nil {
		m.unpacked = new(int)
	}
	if m.heapBytes == nil {
		m.heapBytes = new(int)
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
