// Package refactor detects Go refactorings between before and after sources.
//
// Detect proposes syntactic candidates. Replay applies supported refactorings
// to the before source so callers can identify the remaining edits.
package refactor

// Kind identifies the kind of refactoring that was detected.
type Kind string

// Supported refactoring kinds.
const (
	KindRenameVariable           Kind = "rename-variable"
	KindChangeQuote              Kind = "change-quote"
	KindDeMorgan                 Kind = "analyzer-qf1001"
	KindRemoveUnreachableReturn  Kind = "unreachable"
	KindSwapComparisonOperands   Kind = "analyzer-st1017"
	KindSimplifyBoolComparison   Kind = "analyzer-s1002"
	KindSimplifySlice            Kind = "simplifyslice"
	KindUseAny                   Kind = "any"
	KindRemoveLegacyBuildTag     Kind = "plusbuild"
	KindDeleteSelfAssignment     Kind = "delete-self-assignment"
	KindRemoveRangeVariableCopy  Kind = "forvar"
	KindSimplifyRange            Kind = "simplifyrange"
	KindRemoveBlankReceive       Kind = "analyzer-s1005"
	KindSimplifyCompositeLiteral Kind = "simplifycompositelit"
	KindFillStruct               Kind = "fill-struct"
	KindExtractConstant          Kind = "extract-constant"
	KindExtractVariable          Kind = "extract-variable"
	KindInlineVariable           Kind = "inline-variable"
	KindExtractFunction          Kind = "extract-function"
	KindInlineFunction           Kind = "inline-function"
)

// Refactoring is a single detected refactoring in one file.
//
// It is sealed: only the structs declared in this package implement it.
// Switch over concrete types with go-check-sumtype exhaustiveness.
type Refactoring interface {
	// Kind returns the refactoring kind.
	Kind() Kind
	// Path returns the file path the refactoring was found in.
	Path() string
	// Line returns a 1-based line in the after source, or 0 if unknown.
	Line() int
	// Describe returns a short human-readable description.
	Describe() string

	sealedRefactoring()
}

// FileChange holds the before and after contents of one changed Go file.
// A nil Before means the file was added, a nil After means it was deleted.
type FileChange struct {
	Path   string
	Before []byte
	After  []byte
	// ModuleGoVersion is the base module's Go version, such as "go1.22".
	ModuleGoVersion string
	// BaseDeclares checks for package declarations in the base snapshot.
	// A nil function means Before is the only available source.
	BaseDeclares func(packageName, name string) bool
	// BaseSiblingReference checks for mentions of a name in other base Go files.
	BaseSiblingReference func(packageName, name string) bool
	// BaseImport supplies package files for an import in the base module.
	BaseImport func(importPath string) []PackageFile
	// BasePackage supplies the Go files in the base directory.
	BasePackage func() []PackageFile
}

// PackageFile is a Go source file from an imported base package.
type PackageFile struct {
	Name   string
	Source []byte
}

// RenameVariable records a local variable renamed within one function.
type RenameVariable struct {
	File       string
	Function   string
	BeforeName string
	AfterName  string
	// AfterLine is the 1-based line of the renamed name in the after source.
	AfterLine int
}

// Describe returns a human-readable description.
func (r RenameVariable) Describe() string {
	return "rename variable " + r.BeforeName + " to " + r.AfterName + " in " + r.Function
}

// Kind returns KindRenameVariable.
func (r RenameVariable) Kind() Kind { return KindRenameVariable }

// Line returns the after-source line of the renamed name.
func (r RenameVariable) Line() int { return r.AfterLine }

// Path returns the file path.
func (r RenameVariable) Path() string { return r.File }

func (RenameVariable) sealedRefactoring() {}

// ExtractVariable records an expression extracted into a new variable.
type ExtractVariable struct {
	File     string
	Function string
	VarName  string
	// AfterLine is the 1-based line of the new variable in the after source.
	AfterLine int
}

// Describe returns a human-readable description.
func (r ExtractVariable) Describe() string {
	return "extract variable " + r.VarName + " in " + r.Function
}

// Kind returns KindExtractVariable.
func (r ExtractVariable) Kind() Kind { return KindExtractVariable }

// Line returns the after-source line of the new variable.
func (r ExtractVariable) Line() int { return r.AfterLine }

// Path returns the file path.
func (r ExtractVariable) Path() string { return r.File }

func (ExtractVariable) sealedRefactoring() {}

// InlineVariable records a variable inlined back into its use sites.
type InlineVariable struct {
	File     string
	Function string
	VarName  string
	// AfterLine is the 1-based line of a remaining use of the inlined
	// expression in the after source.
	AfterLine int
}

// Describe returns a human-readable description.
func (r InlineVariable) Describe() string {
	return "inline variable " + r.VarName + " in " + r.Function
}

// Kind returns KindInlineVariable.
func (r InlineVariable) Kind() Kind { return KindInlineVariable }

// Line returns the after-source line of an inlined use.
func (r InlineVariable) Line() int { return r.AfterLine }

// Path returns the file path.
func (r InlineVariable) Path() string { return r.File }

func (InlineVariable) sealedRefactoring() {}

// ExtractFunction records statements extracted into a new function.
type ExtractFunction struct {
	File           string
	SourceFunction string
	NewFunction    string
	// AfterLine is the 1-based line of the new function in the after source.
	AfterLine int
}

// Describe returns a human-readable description.
func (r ExtractFunction) Describe() string {
	return "extract function " + r.NewFunction + " from " + r.SourceFunction
}

// Kind returns KindExtractFunction.
func (r ExtractFunction) Kind() Kind { return KindExtractFunction }

// Line returns the after-source line of the new function.
func (r ExtractFunction) Line() int { return r.AfterLine }

// Path returns the file path.
func (r ExtractFunction) Path() string { return r.File }

func (ExtractFunction) sealedRefactoring() {}

// InlineFunction records a function inlined back into its caller.
type InlineFunction struct {
	File            string
	TargetFunction  string
	InlinedFunction string
	// AfterLine is the 1-based line of the inlined statement run in the after source.
	AfterLine int
}

// Describe returns a human-readable description.
func (r InlineFunction) Describe() string {
	return "inline function " + r.InlinedFunction + " into " + r.TargetFunction
}

// Kind returns KindInlineFunction.
func (r InlineFunction) Kind() Kind { return KindInlineFunction }

// Line returns the after-source line of the inlined statements.
func (r InlineFunction) Line() int { return r.AfterLine }

// Path returns the file path.
func (r InlineFunction) Path() string { return r.File }

func (InlineFunction) sealedRefactoring() {}
