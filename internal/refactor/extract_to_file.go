package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
	"path"
	"strings"
)

// FileExtraction holds the replay of a move between Go files. A nil Source
// removes the original file.
type FileExtraction struct {
	Source, Destination []byte
	Finding             Refactoring
}

// ExtractToFile replays the move using the base declaration. Edits to that
// declaration in the new file remain in the second change.
func ExtractToFile(source, destination FileChange) FileExtraction {
	imports := acquireImportCache()
	defer releaseImportCache(imports)
	c := new(syntaxContext{path: source.Path, before: source.Before, after: source.After, imports: imports})
	if !c.parse() || !c.parseAfter() {
		return FileExtraction{}
	}
	target := new(syntaxContext{path: destination.Path, after: destination.After, imports: imports})
	if !target.parseAfter() || !comparableFileExtraction(c, target) {
		return FileExtraction{}
	}
	moved, ok := target.afterFile.Decls[0].(*ast.FuncDecl)
	switch {
	case !ok:
		return FileExtraction{}
	case moved.Name.Name == "init":
		// Go can run init functions in filename order.
		return FileExtraction{}
	case moved.Doc != nil:
		return FileExtraction{}
	}
	if collectFuncs(c.afterFile)[funcName(moved)] != nil {
		return FileExtraction{}
	}
	return replayFileExtraction(c, target, moved)
}

func comparableFileExtraction(source, target *syntaxContext) bool {
	switch {
	case !sameUnconstrainedDirectory(source.path, target.path):
		return false
	case isTestSource(source.path) != isTestSource(target.path):
		return false
	case source.file.Name.Name != target.afterFile.Name.Name:
		return false
	case source.afterFile.Name.Name != source.file.Name.Name:
		return false
	case len(target.afterFile.Decls) != 1:
		return false
	case len(source.file.Imports) != 0:
		return false
	case len(source.file.Comments) != 0:
		return false
	case len(target.afterFile.Comments) != 0:
		return false
	}
	return true
}

func isTestSource(path string) bool {
	return strings.HasSuffix(path, "_test.go")
}

func replayFileExtraction(source, target *syntaxContext, moved *ast.FuncDecl) FileExtraction {
	base := collectFuncs(source.file)[funcName(moved)]
	switch {
	case base == nil:
		return FileExtraction{}
	case base.Body == nil:
		return FileExtraction{}
	case moved.Body == nil:
		return FileExtraction{}
	case source.file.GoVersion != target.afterFile.GoVersion:
		return FileExtraction{}
	case !sameMovedFunction(source, target, base, moved):
		return FileExtraction{}
	}
	start, end := source.offset(base.Pos()), source.offset(base.End())
	previous := source.offset(previousDeclEnd(source.file, base))
	if len(bytes.TrimSpace(source.before[previous:start])) != 0 || !endsSourceLine(source.before[end:]) {
		return FileExtraction{}
	}
	targetStart, targetEnd := target.afterOffset(moved.Pos()), target.afterOffset(moved.End())
	content := bytes.Join([][]byte{target.after[:targetStart], source.before[start:end], target.after[targetEnd:]}, nil)
	finding := syntaxRewrite{target.path, posLine(target.afterPositions, moved.Pos()), "extract-to-file", "extract to file"}
	return FileExtraction{applySourceEdits(source.before, []sourceEdit{{previous, end, ""}}), content, finding}
}

func sameMovedFunction(source, target *syntaxContext, base, moved *ast.FuncDecl) bool {
	a := source.before[source.offset(base.Pos()):source.offset(base.Body.Pos())]
	b := target.after[target.afterOffset(moved.Pos()):target.afterOffset(moved.Body.Pos())]
	return bytes.Equal(a, b)
}

func previousDeclEnd(file *ast.File, decl ast.Decl) token.Pos {
	previous := file.Name.End()
	for _, node := range file.Decls {
		if node == decl {
			break
		}
		previous = node.End()
	}
	return previous
}

func sameUnconstrainedDirectory(source, target string) bool {
	if path.Dir(source) != path.Dir(target) {
		return false
	}
	return isUnconstrainedGoFile(source) && isUnconstrainedGoFile(target)
}

// Restrict moves to filenames without platform suffixes.
func isUnconstrainedGoFile(filename string) bool {
	stem := strings.TrimSuffix(path.Base(filename), ".go")
	stem = strings.TrimSuffix(stem, "_test")
	return !strings.ContainsRune(stem, '_') && !strings.HasPrefix(stem, ".")
}
