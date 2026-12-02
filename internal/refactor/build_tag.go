package refactor

import (
	"bytes"
	"go/build/constraint"
	"go/version"
)

func legacyBuildTagEdit(c *syntaxContext, change tokenChange) (sourceEdit, syntaxRewrite, bool) {
	if len(change.before) != 1 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if len(change.after) != 0 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	legacy, modern := change.before[0], change.prevBefore
	if !equivalentBuildTags(legacy.text, modern.text) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	// The module must already use a toolchain that honors //go:build.
	if version.Compare(c.moduleGoVersion, "go1.18") < 0 || !c.parse() {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !isBuildHeaderPair(c, modern, legacy) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	finding := syntaxRewrite{c.path, change.prevAfter.line + 1, KindRemoveLegacyBuildTag, "analyzer plusbuild"}
	return sourceEdit{start: legacy.offset, end: legacy.offset + len(legacy.text)}, finding, true
}

func isBuildHeaderPair(c *syntaxContext, modern, legacy sourceToken) bool {
	if legacy.offset >= c.offset(c.file.Package) {
		return false
	}
	if legacy.line != modern.line+1 {
		return false
	}
	lineStart := bytes.LastIndexByte(c.before[:modern.offset], '\n') + 1
	if len(bytes.TrimSpace(c.before[lineStart:modern.offset])) != 0 {
		return false
	}
	return matchesSource(c.before, legacy)
}

func equivalentBuildTags(legacy, modern string) bool {
	if !constraint.IsPlusBuild(legacy) || !constraint.IsGoBuild(modern) {
		return false
	}
	oldExpr, err := constraint.Parse(legacy)
	if err != nil {
		return false
	}
	newExpr, err := constraint.Parse(modern)
	if err != nil {
		return false
	}
	return oldExpr.String() == newExpr.String()
}
