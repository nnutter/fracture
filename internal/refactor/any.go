package refactor

import "go/token"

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
	pos := c.positions.File(c.file.Pos()).Pos(start.offset)
	if !c.resolvesToPredeclared("any", pos) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	return sourceEdit{start.offset, close.offset + 1, alias.text},
		syntaxRewrite{c.path, alias.line, KindUseAny, "analyzer any"}, true
}
