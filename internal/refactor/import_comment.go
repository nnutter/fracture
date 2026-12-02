package refactor

import (
	"go/token"
	"strconv"
	"strings"

	"golang.org/x/mod/module"
)

func importCommentEdit(c *syntaxContext, change tokenChange) (sourceEdit, syntaxRewrite, bool) {
	switch {
	case c.moduleGoVersion == "":
		return sourceEdit{}, syntaxRewrite{}, false
	case len(change.before) != 1:
		return sourceEdit{}, syntaxRewrite{}, false
	case len(change.after) != 0:
		return sourceEdit{}, syntaxRewrite{}, false
	case !c.parse():
		return sourceEdit{}, syntaxRewrite{}, false
	}
	comment := change.before[0]
	nameEnd := c.offset(c.file.Name.End())
	if !canonicalImportComment(comment) || !matchesSource(c.before, comment) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !followsPackageName(c, nameEnd, comment.offset) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	return sourceEdit{start: nameEnd, end: comment.offset + len(comment.text)},
		syntaxRewrite{c.path, change.prevAfter.line, "importcomment", "analyzer importcomment"}, true
}

func followsPackageName(c *syntaxContext, nameEnd, at int) bool {
	if at < nameEnd {
		return false
	}
	return strings.Trim(string(c.before[nameEnd:at]), " \t") == ""
}

func canonicalImportComment(comment sourceToken) bool {
	if comment.kind != token.COMMENT {
		return false
	}
	text := comment.text
	switch {
	case strings.HasPrefix(text, "//"):
		text = strings.TrimPrefix(text, "//")
	case strings.HasPrefix(text, "/*"):
		text = strings.TrimSuffix(strings.TrimPrefix(text, "/*"), "*/")
	}
	keyword, quoted, _ := strings.Cut(strings.TrimSpace(text), " ")
	if keyword != "import" {
		return false
	}
	path, err := strconv.Unquote(strings.TrimSpace(quoted))
	if err != nil {
		return false
	}
	return module.CheckImportPath(path) == nil
}
