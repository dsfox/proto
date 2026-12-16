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
// fat struct it allocated; the dynamic Vector made its slice before any bound.
// This gate makes "a Decode that does not charge the budget" a test failure
// here, not the next review's finding (#340).
func TestEveryDecodeChargesTheBudget(t *testing.T) {
	const file = "codec_schema.tl.pb.go"
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "Decode" || fn.Recv == nil || fn.Body == nil {
			continue
		}
		if !decodesABuffer(fn) {
			continue
		}
		seen++
		if !callsEnter(fn.Body) {
			t.Errorf("(*%s).Decode does not call dBuf.enter; it decodes untrusted input without charging the budget (#340)", receiverName(fn))
		}
	}
	if seen == 0 {
		t.Fatalf("no Decode(dBuf *DecodeBuf) methods found in %s; did the generated file move or change shape?", file)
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

func callsEnter(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "enter" {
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
