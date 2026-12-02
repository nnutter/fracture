package refactor

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
)

func fillStructEdit(c *syntaxContext, change tokenChange) (sourceEdit, syntaxRewrite, bool) {
	if len(change.before) != 0 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if len(change.after) == 0 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if change.prevAfter.kind != token.LBRACE {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if change.nextAfter.kind != token.RBRACE {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !c.parse() || !c.parseAfter() {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	before := literalAtBrace(c.file, c.offset, change.prevBefore.offset)
	after := literalAtBrace(c.afterFile, c.afterOffset, change.prevAfter.offset)
	if before == nil {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if after == nil {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if len(before.Elts) != 0 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	return filledLiteral(c, before, after)
}

func literalAtBrace(file *ast.File, offset func(token.Pos) int, brace int) *ast.CompositeLit {
	for node := range ast.Preorder(file) {
		literal, ok := node.(*ast.CompositeLit)
		if !ok {
			continue
		}
		if offset(literal.Lbrace) == brace {
			return literal
		}
	}
	return nil
}

func filledLiteral(c *syntaxContext, before, after *ast.CompositeLit) (sourceEdit, syntaxRewrite, bool) {
	typ := c.localBindings().info.TypeOf(before)
	if typ == nil {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	fields, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	start, end := c.offset(before.Lbrace)+1, c.offset(before.Rbrace)
	replacement := c.after[c.afterOffset(after.Lbrace)+1 : c.afterOffset(after.Rbrace)]
	if hasComment(c.before[start:end]) || hasComment(replacement) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	zeros := zeroFieldEntries(c, before.Rbrace, fields, after.Elts)
	if len(zeros) == 0 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if len(zeros) != len(after.Elts) {
		replacement = []byte(strings.Join(zeros, ", "))
	}
	line := posLine(c.afterPositions, after.Pos())
	return sourceEdit{start, end, string(replacement)}, syntaxRewrite{c.path, line, KindFillStruct, "fill struct"}, true
}

func zeroFieldEntries(c *syntaxContext, pos token.Pos, structure *types.Struct, entries []ast.Expr) []string {
	fields := make(map[string]types.Type, structure.NumFields())
	for field := range structure.Fields() {
		if field.Name() != "_" {
			fields[field.Name()] = field.Type()
		}
	}
	var zeros []string
	for _, entry := range entries {
		pair, ok := entry.(*ast.KeyValueExpr)
		if !ok {
			return nil
		}
		key, ok := pair.Key.(*ast.Ident)
		if !ok {
			return nil
		}
		if isZeroFieldValue(c, pos, fields[key.Name], ast.Unparen(pair.Value)) {
			zeros = append(zeros, string(c.after[c.afterOffset(pair.Pos()):c.afterOffset(pair.End())]))
		}
		// A repeated field cannot be replayed twice.
		delete(fields, key.Name)
	}
	return zeros
}

func isZeroFieldValue(c *syntaxContext, pos token.Pos, typ types.Type, expr ast.Expr) bool {
	if typ == nil {
		return false
	}
	if _, generic := types.Unalias(typ).(*types.TypeParam); generic {
		return false
	}
	switch expr := expr.(type) {
	case *ast.BasicLit:
		basic, ok := typ.Underlying().(*types.Basic)
		return ok && isZeroBasicLiteral(basic, expr)
	case *ast.Ident:
		return isZeroIdent(c, pos, typ.Underlying(), expr.Name)
	default:
		return false
	}
}

func isZeroBasicLiteral(typ *types.Basic, literal *ast.BasicLit) bool {
	value := constant.MakeFromLiteral(literal.Value, literal.Kind, 0)
	switch value.Kind() {
	case constant.String:
		if typ.Info()&types.IsString == 0 {
			return false
		}
		return constant.StringVal(value) == ""
	case constant.Int, constant.Float, constant.Complex:
		if typ.Info()&types.IsNumeric == 0 {
			return false
		}
		return constant.Sign(value) == 0
	default:
		return false
	}
}

func isZeroIdent(c *syntaxContext, pos token.Pos, typ types.Type, name string) bool {
	switch name {
	case "false":
		basic, ok := typ.(*types.Basic)
		if !ok {
			return false
		}
		return basic.Kind() == types.Bool && c.resolvesToPredeclared(name, pos)
	case "nil":
		return acceptsNil(typ) && c.resolvesToPredeclared(name, pos)
	default:
		return false
	}
}

func acceptsNil(typ types.Type) bool {
	switch value := typ.(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan, *types.Signature, *types.Interface:
		return true
	case *types.Basic:
		return value.Kind() == types.UnsafePointer
	default:
		return false
	}
}
