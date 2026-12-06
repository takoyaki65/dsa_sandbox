package main

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/exp/typeparams"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/unitchecker"
)

var analyzer = &analysis.Analyzer{
	Name: "structlint",
	Doc:  "require one field per line in struct literals with two or more fields",
	Run:  run,
}

func main() {
	unitchecker.Main(analyzer)
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}
		for node := range ast.Preorder(file) {
			lit, ok := node.(*ast.CompositeLit)
			if !ok || len(lit.Elts) < 2 || !isStruct(pass.TypesInfo.TypeOf(lit)) {
				continue
			}
			if !fieldsOnSeparateLines(pass.Fset.File(lit.Lbrace), lit) {
				pass.Reportf(lit.Lbrace, "put each field of this struct literal on its own line")
			}
		}
	}
	return nil, nil
}

func isStruct(typ types.Type) bool {
	if param, ok := types.Unalias(typ).(*types.TypeParam); ok {
		// Go requires a common underlying type for a valid type parameter literal.
		terms, err := typeparams.NormalTerms(param)
		if err != nil || len(terms) == 0 {
			return false
		}
		typ = terms[0].Type()
	}
	underlying := typ.Underlying()
	if ptr, ok := underlying.(*types.Pointer); ok {
		// An element in a slice or map may elide the pointer and struct type.
		return isStruct(ptr.Elem())
	}
	_, ok := underlying.(*types.Struct)
	return ok
}

func fieldsOnSeparateLines(file *token.File, lit *ast.CompositeLit) bool {
	line := func(pos token.Pos) int {
		return file.PositionFor(pos, false).Line
	}
	previous := lit.Lbrace
	for _, field := range lit.Elts {
		if line(previous) == line(field.Pos()) {
			return false
		}
		previous = field.End()
	}
	return line(previous) < line(lit.Rbrace)
}
