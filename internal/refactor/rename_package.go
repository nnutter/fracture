package refactor

import (
	"go/token"
	"path"
	"slices"
)

// RenameMovedPackage replays the package identifier in a relocated base file.
// Directory membership and importers are checked by the caller.
func RenameMovedPackage(source, destination FileChange) FileExtraction {
	imports := acquireImportCache()
	defer releaseImportCache(imports)
	c := new(syntaxContext{path: source.Path, before: source.Before, after: destination.After, imports: imports})
	if !c.parse() || !c.parseAfter() {
		return FileExtraction{}
	}
	from, to := c.file.Name, c.afterFile.Name
	switch {
	case from.Name == to.Name:
		return FileExtraction{}
	case from.Name == "main":
		return FileExtraction{}
	case to.Name == "main":
		return FileExtraction{}
	case path.Base(path.Dir(source.Path)) != from.Name:
		return FileExtraction{}
	case path.Base(path.Dir(destination.Path)) != to.Name:
		return FileExtraction{}
	}
	edit := renameIdentifier(c, from, to.Name)
	relocated := applySourceEdits(c.before, []sourceEdit{edit})
	if !samePackageTokens(source.Path, relocated, destination.After) {
		return FileExtraction{}
	}
	finding := syntaxRewrite{destination.Path, posLine(c.afterPositions, to.Pos()), "rename-package", "rename package"}
	return FileExtraction{Destination: relocated, Finding: finding}
}

func samePackageTokens(name string, before, after []byte) bool {
	left := slices.DeleteFunc(scanSource(name, before), isCommentToken)
	right := slices.DeleteFunc(scanSource(name, after), isCommentToken)
	return slices.EqualFunc(left, right, func(a, b sourceToken) bool {
		if a.kind != b.kind {
			return false
		}
		return a.text == b.text
	})
}

func isCommentToken(tok sourceToken) bool {
	return tok.kind == token.COMMENT
}
