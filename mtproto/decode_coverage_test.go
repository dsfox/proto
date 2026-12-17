package mtproto

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// Every Decode funnels untrusted input through the decode budget, and the only
// way a type's Decode can escape the budget is to not call DecodeBuf.enter.
// Bounds were added one dimension at a time, and each new attack found a path
// that skipped one - the abstract dispatcher charged the thin wrapper, not the
// fat struct it allocated; the dynamic Object() path let the registry factory
// allocate the fat union while only the wrapper's Decode ran. The charge is now
// flat per object, so "this Decode calls enter on its buffer" is exactly "this
// Decode charges the budget" - for the files below. The list is not the whole
// package: a new hand-written decoder file would go unchecked until added here,
// the same class of gap that once hid mls.go. Making the gate discover decoders
// package-wide is tracked in #349; it needs to tell a leaf decoder (must enter)
// from a delegating wrapper (must not - see below) before it can require enter
// everywhere (#340).
func TestEveryDecodeChargesTheBudget(t *testing.T) {
	// Every decoder that allocates a bare struct must charge: the generated
	// codec and our hand-written MLS and invite methods. parsed_manually_types
	// is out of scope on purpose. Its reachable containers (msg_container,
	// message - registered, decoded from the wire) bound their element count
	// against the bytes left (#315) and decode each element through Object() or
	// a typed Decode, which charge; entering them too would double-count the
	// nesting depth Object() already bounds per level. msg_raw_data and its
	// element are encode-only (not registered, no decode caller), so their
	// Decode is on no untrusted path - its unbounded make is latent, tracked in
	// #349, not a live budget escape.
	files := []string{
		"codec_schema.tl.pb.go",
		"mls.go",
		"invite.go",
		"mls_update.go",
	}
	seen := 0
	for _, file := range files {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "Decode" || fn.Recv == nil || fn.Body == nil {
				continue
			}
			if !decodesABuffer(fn) {
				continue
			}
			seen++
			if !callsEnterOn(fn.Body, bufferParamName(fn)) {
				t.Errorf("(*%s).Decode in %s does not call <buffer>.enter; it decodes untrusted input without charging the budget (#340)", receiverName(fn), file)
			}
		}
	}
	if seen == 0 {
		t.Fatalf("no Decode(dBuf *DecodeBuf) methods found; did the generated file move or change shape?")
	}
}

// decodesABuffer reports whether fn is Decode(dBuf *DecodeBuf) error.
func decodesABuffer(fn *ast.FuncDecl) bool {
	if fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		return false
	}
	star, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	id, ok := star.X.(*ast.Ident)
	return ok && id.Name == "DecodeBuf"
}

// bufferParamName is the name of the Decode's *DecodeBuf parameter, or "" if it
// is unnamed. callsEnterOn requires enter to be called on exactly this receiver,
// so a Decode cannot pass the gate by calling some other value's enter.
func bufferParamName(fn *ast.FuncDecl) string {
	if fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		return ""
	}
	if names := fn.Type.Params.List[0].Names; len(names) == 1 {
		return names[0].Name
	}
	return ""
}

func callsEnterOn(body *ast.BlockStmt, buffer string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "enter" {
			return true
		}
		// The call must be on the buffer parameter itself (dBuf.enter), not on
		// some helper that happens to have an enter method.
		if id, ok := sel.X.(*ast.Ident); ok && (buffer == "" || id.Name == buffer) {
			found = true
			return false
		}
		return true
	})
	return found
}

// TestEveryWireSizedMakeCharges guards the hand-written decoders, where the
// amplification kept hiding: a make([]T, 0, n) whose n is a count read from the
// wire allocates a backing array the flat object charge does not cover (a
// vector of 1000 empty strings is 24000 bytes for 4000 on the wire). Three
// reviews each found one more such make. Here the rule is structural: a
// function in these files that makes a slice sized by anything but a constant
// must also call charge, so a fourth that forgets is a failure here, not the
// next review's finding (#340).
func TestEveryWireSizedMakeCharges(t *testing.T) {
	files := []string{"mls.go", "invite.go", "mls_update.go"}
	checked := 0
	for _, file := range files {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if !makesAWireSizedSlice(fn.Body) {
				continue
			}
			checked++
			if !callsCharge(fn.Body) {
				t.Errorf("%s in %s makes a slice sized from the wire but never calls charge; its backing array escapes the heap budget (#340)", fn.Name.Name, file)
			}
		}
	}
	if checked == 0 {
		t.Fatalf("no wire-sized make found in the hand-written decoders; did they move or change shape?")
	}
}

// makesAWireSizedSlice reports whether body contains make([]T, ...) whose last
// argument is not a constant literal - i.e. a length or capacity taken from the
// input rather than fixed in the code.
func makesAWireSizedSlice(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); !ok || id.Name != "make" || len(call.Args) < 2 {
			return true
		}
		if _, ok := call.Args[0].(*ast.ArrayType); !ok {
			return true
		}
		if _, ok := call.Args[len(call.Args)-1].(*ast.BasicLit); ok {
			return true // a fixed size is bounded by the code, not the wire
		}
		found = true
		return false
	})
	return found
}

func callsCharge(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "charge" {
			found = true
			return false
		}
		return true
	})
	return found
}

func receiverName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return "?"
	}
	switch e := fn.Recv.List[0].Type.(type) {
	case *ast.StarExpr:
		if id, ok := e.X.(*ast.Ident); ok {
			return id.Name
		}
	case *ast.Ident:
		return e.Name
	}
	return "?"
}
