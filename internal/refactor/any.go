package refactor

import (
	"go/token"
	"go/types"
)

func anyEdit(c *syntaxContext, change tokenChange) (sourceEdit, syntaxRewrite, bool) {
	if len(change.before) != 3 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if len(change.after) != 1 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	start, open, close := change.before[0], change.before[1], change.before[2]
	kinds := [...]token.Token{start.kind, open.kind, close.kind}
	if kinds != [...]token.Token{token.INTERFACE, token.LBRACE, token.RBRACE} {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	alias := change.after[0]
	if alias.text != "any" || !c.usesGoVersion("go1.18") {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !resolvesToBuiltinAny(c, start.offset) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	return sourceEdit{start.offset, close.offset + 1, alias.text},
		syntaxRewrite{c.path, alias.line, KindUseAny, "analyzer any"}, true
}

func resolvesToBuiltinAny(c *syntaxContext, offset int) bool {
	pkg := c.localBindings().pkg
	if pkg == nil {
		return false
	}
	pos := c.positions.File(c.file.Pos()).Pos(offset)
	scope := pkg.Scope().Innermost(pos)
	if scope == nil {
		return false
	}
	_, object := scope.LookupParent("any", pos)
	return object == types.Universe.Lookup("any")
}
