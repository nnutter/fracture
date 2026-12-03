package refactor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nnutter/fracture/internal/refactor"
)

func TestReplayPreservesSameLineChanges(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, before, after, intermediate string
		kind                              refactor.Kind
		goVersion                         string
	}{
		{
			name:         "retain the slice and loop body when ranging backward",
			before:       "import \"slices\"; func f(a, b []int) { for i := len(a)-1; i >= 0; i-- { println(a[i]) }; _ = slices.Clone(b) }",
			after:        "import \"slices\"; func f(a, b []int) { for _, v := range slices.Backward(b) { println(v, 2) }; _ = slices.Clone(b) }",
			intermediate: "import \"slices\"; func f(a, b []int) { for _, v := range slices.Backward(a) { println(v) }; _ = slices.Clone(b) }",
			kind:         "slicesbackward",
			goVersion:    "go1.23",
		},
		{
			name:         "retain an edited boolean operand when removing two negations",
			before:       "func f(a, b bool) bool { return !!a }",
			after:        "func f(a, b bool) bool { return b }",
			intermediate: "func f(a, b bool) bool { return a }",
			kind:         "analyzer-sa4013",
		},
		{
			name:         "retain the edited duration when replacing a timer receive",
			before:       "import \"time\"; func f(a, b time.Duration) { select { case <-time.After(a): } }",
			after:        "import \"time\"; func f(a, b time.Duration) { time.Sleep(b) }",
			intermediate: "import \"time\"; func f(a, b time.Duration) { time.Sleep(a) }",
			kind:         "analyzer-s1037",
		},
		{
			name:         "retain a changed map and index when removing a map increment guard",
			before:       "func f(a, b map[string]int, x, y string) { if _, ok := a[x]; ok { a[x]++ } else { a[x] = 1 } }",
			after:        "func f(a, b map[string]int, x, y string) { b[y]++ }",
			intermediate: "func f(a, b map[string]int, x, y string) { a[x]++ }",
			kind:         "analyzer-s1036",
		},
		{
			name:         "retain an edited type switch operand and return expression",
			before:       "func f(a, b any) int { switch a.(type) { case int: return a.(int) + 1 }; return 0 }",
			after:        "func f(a, b any) int { switch a := b.(type) { case int: return a + 2 }; return 3 }",
			intermediate: "func f(a, b any) int { switch a := a.(type) { case int: return a + 1 }; return 0 }",
			kind:         "analyzer-s1034",
		},
		{
			name:         "retain the map and key when removing a delete guard",
			before:       "func f(a, b map[string]int, x, y string) { if _, ok := a[x]; ok { delete(a,x) } }",
			after:        "func f(a, b map[string]int, x, y string) { delete(b, y) }",
			intermediate: "func f(a, b map[string]int, x, y string) { delete(a, x) }",
			kind:         "analyzer-s1033",
		},
		{
			name:         "retain the buffer receiver when removing a byte-to-string conversion",
			before:       "import \"bytes\"; func f(a, b bytes.Buffer) string { return string(a.Bytes()) }",
			after:        "import \"bytes\"; func f(a, b bytes.Buffer) string { return b.String() }",
			intermediate: "import \"bytes\"; func f(a, b bytes.Buffer) string { return a.String() }",
			kind:         "analyzer-s1030",
		},
		{
			name:         "retain the edited format and argument when using fmt.Errorf",
			before:       "import (\"errors\"; \"fmt\"); func f(a, b int) error { return errors.New(fmt.Sprintf(\"old %d\", a)) }",
			after:        "import \"fmt\"; func f(a, b int) error { return fmt.Errorf(\"new %d\", b) }",
			intermediate: "import (\"errors\"; \"fmt\"); func f(a, b int) error { return fmt.Errorf(\"old %d\", a) }",
			kind:         "analyzer-s1028",
		},
		{
			name:         "retain edited operands of a struct conversion",
			before:       "type A struct { X, Y int }; type B A; type C A; func f(a, b A) any { return B{Y: a.Y, X: a.X} }",
			after:        "type A struct { X, Y int }; type B A; type C A; func f(a, b A) any { return C(b) }",
			intermediate: "type A struct { X, Y int }; type B A; type C A; func f(a, b A) any { return B(a) }",
			kind:         "analyzer-s1016",
		},
		{
			name:         "retain edits to the receiver and low bound when omitting a slice high bound",
			before:       "func f(s, t []int) []int { return s[1:len(s)] }",
			after:        "func f(s, t []int) []int { return t[2:] }",
			intermediate: "func f(s, t []int) []int { return s[1:] }",
			kind:         "simplifyslice",
		},
		{
			name:         "retain changed append operands when replaying a slice append loop",
			before:       "func f(s, other []int) []int { var dst []int; for _, v := range s { dst = append(dst, v) }; return dst }",
			after:        "func f(s, other []int) []int { var dst []int; other = append(other, other...); return dst }",
			intermediate: "func f(s, other []int) []int { var dst []int; dst = append(dst, s...); return dst }",
			kind:         "analyzer-s1011",
		},
		{
			name:         "retain edited copy operands when replacing an indexed slice loop",
			before:       "func f(s, other []int) []int { dst := make([]int, len(s)); for i, v := range s { dst[i] = v }; return dst }",
			after:        "func f(s, other []int) []int { dst := make([]int, len(s)); copy(other, other); return dst }",
			intermediate: "func f(s, other []int) []int { dst := make([]int, len(s)); copy(dst, s); return dst }",
			kind:         "analyzer-s1001",
		},
		{
			name:         "retain a changed range limit and body when replacing an integer loop",
			before:       "func f(n, m int) { for i := 0; i < n; i++ { println(i, 1) } }",
			after:        "func f(n, m int) { for i := range m { println(i, 2) } }",
			intermediate: "func f(n, m int) { for i := range n { println(i, 1) } }",
			kind:         "rangeint",
			goVersion:    "go1.22",
		},
		{
			name:         "retain the writer and format arguments when converting to Fprintf",
			before:       "import (\"fmt\"; \"io\"); func f(a, b io.Writer) { a.Write([]byte(fmt.Sprintf(\"n=%d\", 1))) }",
			after:        "import (\"fmt\"; \"io\"); func f(a, b io.Writer) { fmt.Fprintf(b, \"m=%d\", 2) }",
			intermediate: "import (\"fmt\"; \"io\"); func f(a, b io.Writer) { fmt.Fprintf(a, \"n=%d\", 1) }",
			kind:         "analyzer-qf1012",
		},
		{
			name:         "retain changed receiver and member when removing an embedded selector",
			before:       "type point struct { X, Y int }; type shape struct { point }; func f(a, b shape) int { return a.point.X }",
			after:        "type point struct { X, Y int }; type shape struct { point }; func f(a, b shape) int { return b.Y }",
			intermediate: "type point struct { X, Y int }; type shape struct { point }; func f(a, b shape) int { return a.X }",
			kind:         "analyzer-qf1008",
		},
		{
			name:         "retain an edited boolean expression when folding a conditional assignment",
			before:       "func f(n int) bool { ok := false; if n > 1 { ok = true }; return ok }",
			after:        "func f(n int) bool { ok := n > 2; return ok }",
			intermediate: "func f(n int) bool { ok := n > 1; return ok }",
			kind:         "analyzer-qf1007",
		},
		{
			name:         "retain a changed loop condition and body when lifting a break guard",
			before:       "func f(a, b func() bool) { for { if !a() { break }; println(1) } }",
			after:        "func f(a, b func() bool) { for b() { println(2) } }",
			intermediate: "func f(a, b func() bool) { for a() { println(1) } }",
			kind:         "analyzer-qf1006",
		},
		{
			name:         "retain a changed case and branch when rewriting an if chain",
			before:       "func f(n int) { if n == 1 { println(2) } else if n == 3 { println(4) } }",
			after:        "func f(n int) { switch n { case 5: println(6); case 3: println(4) } }",
			intermediate: "func f(n int) { switch n { case 1: println(2); case 3: println(4) } }",
			kind:         "analyzer-qf1003",
		},
		{
			name:         "retain an edited case value and body when tagging a switch",
			before:       "func f(n int) { switch { case n == 1: println(2) } }",
			after:        "func f(n int) { switch n { case 3: println(4) } }",
			intermediate: "func f(n int) { switch n { case 1: println(2) } }",
			kind:         "analyzer-qf1002",
		},
		{
			name:         "retain the changed bound of a merged max",
			before:       "func f(n int) int { result := n; if n < 3 { result = 3 }; return result }",
			after:        "func f(n int) int { result := max(n, 4); return result }",
			intermediate: "func f(n int) int { result := max(n, 3); return result }",
			kind:         "analyzer-minmax",
			goVersion:    "go1.27",
		},
		{
			name:         "retain a changed header and key when removing canonicalization",
			before:       "import \"net/http\"; func f(a, b http.Header) string { return a.Get(http.CanonicalHeaderKey(\"Content-Type\")) }",
			after:        "import \"net/http\"; func f(a, b http.Header) string { return b.Get(\"Accept\") }",
			intermediate: "import \"net/http\"; func f(a, b http.Header) string { return a.Get(\"Content-Type\") }",
			kind:         "analyzer-s1035",
		},
		{
			name:         "retain an assigned value when merging an initializer",
			before:       "func f() int { var n int; n = 3; return n }",
			after:        "func f() int { var n int = 4; return n }",
			intermediate: "func f() int { var n int = 3; return n }",
			kind:         "analyzer-s1021",
		},
		{
			name:         "retain a duration value when making units explicit",
			before:       "import \"time\"; func f() { time.Sleep(5) }",
			after:        "import \"time\"; func f() { time.Sleep(7 * time.Nanosecond) }",
			intermediate: "import \"time\"; func f() { time.Sleep(5 * time.Nanosecond) }",
			kind:         "analyzer-sa1004-nanoseconds",
		},
		{
			name:         "retain edits to the input and body of a string range",
			before:       "import \"strings\"; func f(s, t string) { for _, word := range strings.Fields(s) { println(word, 1) } }",
			after:        "import \"strings\"; func f(s, t string) { for word := range strings.FieldsSeq(t) { println(word, 2) } }",
			intermediate: "import \"strings\"; func f(s, t string) { for word := range strings.FieldsSeq(s) { println(word, 1) } }",
			kind:         "stringsseq",
			goVersion:    "go1.27",
		},
		{
			name:         "retain both operands when reflection reverses them",
			before:       "import \"reflect\"; func f(a, b reflect.Value) { _, _ = a.Interface().(int) }",
			after:        "import \"reflect\"; func f(a, b reflect.Value) { _, _ = reflect.TypeAssert[string](b) }",
			intermediate: "import \"reflect\"; func f(a, b reflect.Value) { _, _ = reflect.TypeAssert[int](a) }",
			kind:         "reflecttypeassert",
			goVersion:    "go1.27",
		},
		{
			name:         "retain a changed replacement string",
			before:       "import \"strings\"; var word = strings.Replace(\"a\", \"a\", \"b\", -1)",
			after:        "import \"strings\"; var word = strings.ReplaceAll(\"a\", \"a\", \"c\", )",
			intermediate: "import \"strings\"; var word = strings.ReplaceAll(\"a\", \"a\", \"b\", )",
			kind:         "analyzer-qf1004",
			goVersion:    "go1.27",
		},
		{
			name:         "swap comparison operands",
			before:       "func f(n int) (bool, int) { return 0 == n, 1 }",
			after:        "func f(n int) (bool, int) { return n == 0, 2 }",
			intermediate: "func f(n int) (bool, int) { return n == 0, 1 }",
			kind:         refactor.KindSwapComparisonOperands,
		},
		{
			name:         "remove unreachable return",
			before:       "func f() int { return 1; return 2 }",
			after:        "func f() int { return 3 }",
			intermediate: "func f() int { return 1 }",
			kind:         refactor.KindRemoveUnreachableReturn,
		},
		{
			name:         "extract constant",
			before:       "func f() int { _ = 1; return 3 + 5 }",
			after:        "func f() int { _ = 2; const total = 3 + 5; return total }",
			intermediate: "func f() int { _ = 1; const total = 3 + 5; return total }",
			kind:         refactor.KindExtractConstant,
		},
		{
			name:         "extract variable",
			before:       "func f(n int) int { _ = 1; return n + 3 }",
			after:        "func f(n int) int { _ = 2; total := n + 3; return total }",
			intermediate: "func f(n int) int { _ = 1; total := n + 3; return total }",
			kind:         refactor.KindExtractVariable,
		},
		{
			name:         "remove an import alias amid a same-line argument edit",
			before:       "import old \"fmt\"; var value = old.Sprint(1); func f(old int) int { return old }",
			after:        "import \"fmt\"; var value = fmt.Sprint(2); func f(old int) int { return old }",
			intermediate: "import \"fmt\"; var value = fmt.Sprint(1); func f(old int) int { return old }",
			kind:         "rename-import-alias",
		},
		{
			name:         "rename a function amid edits to its body and caller",
			before:       "func twice(n int) int { return n * 2 }; var value = twice(1)",
			after:        "func double(n int) int { return n * 3 }; var value = double(2)",
			intermediate: "func double(n int) int { return n * 2 }; var value = double(1)",
			kind:         "rename-function",
		},
		{
			name:         "rename only bound field keys and selectors",
			before:       "type point struct{ old int }; type other struct{ old int }; var value = point{old: 1}.old + other{old: 2}.old",
			after:        "type point struct{ x int }; type other struct{ old int }; var value = point{x: 3}.x + other{old: 2}.old",
			intermediate: "type point struct{ x int }; type other struct{ old int }; var value = point{x: 1}.x + other{old: 2}.old",
			kind:         "rename-field",
		},
		{
			name:         "remove an argument next to a same-line value edit",
			before:       "func count(n int, unused bool) int { return n + 1 }; var value = count(1, true)",
			after:        "func count(n int) int { return n + 1 }; var value = count(2)",
			intermediate: "func count(n int) int { return n + 1 }; var value = count(1)",
			kind:         "unusedparams",
		},
		{
			name:         "reorder arguments around a same-line value edit",
			before:       "func label(n int, prefix string) string { return prefix + string(rune(n)) }; var example = label(65, \"x\")",
			after:        "func label(prefix string, n int) string { return prefix + string(rune(n)) }; var example = label(\"x\", 66)",
			intermediate: "func label(prefix string, n int) string { return prefix + string(rune(n)) }; var example = label(\"x\", 65)",
			kind:         "move-parameter-left",
		},
		{
			name:         "fill struct next to edited initializer",
			before:       "type Point struct{ X, Y int }; var origin, scale = Point{}, 1",
			after:        "type Point struct{ X, Y int }; var origin, scale = Point{X: 0, Y: 0}, 2",
			intermediate: "type Point struct{ X, Y int }; var origin, scale = Point{X: 0, Y: 0}, 1",
			kind:         refactor.KindFillStruct,
		},
		{
			name:         "leave a changed field value in the same literal",
			before:       "type Point struct{ X, Y int }; var origin = Point{}",
			after:        "type Point struct{ X, Y int }; var origin = Point{X: 1, Y: 0}",
			intermediate: "type Point struct{ X, Y int }; var origin = Point{Y: 0}",
			kind:         refactor.KindFillStruct,
		},
		{
			name:         "fill struct with type-specific zeros",
			before:       "type Fields struct{ X any; Y bool; Z *int }; var value = Fields{}",
			after:        "type Fields struct{ X any; Y bool; Z *int }; var value = Fields{X: 0, Y: false, Z: nil}",
			intermediate: "type Fields struct{ X any; Y bool; Z *int }; var value = Fields{Y: false, Z: nil}",
			kind:         refactor.KindFillStruct,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			const pkg = "package sample\n"
			source, findings, err := refactor.Replay(refactor.FileChange{
				Path: "sample.go", Before: []byte(pkg + tc.before), After: []byte(pkg + tc.after),
				ModuleGoVersion: tc.goVersion,
			})
			require.NoError(t, err)
			require.Len(t, findings, 1)
			assert.Equal(t, tc.kind, findings[0].Kind())
			assert.Equal(t, pkg+tc.intermediate, string(source))
		})
	}
}

func TestReplaySharesRequiredImport(t *testing.T) {
	t.Parallel()

	const before = "package sample\n\nfunc f(a, b []int) ([]int, []int) { return a[:len(a):len(a)], b[:len(b):len(b)] }\n"
	const after = "package sample\n\nimport \"slices\"\n\nfunc f(a, b []int) ([]int, []int) { return slices.Clip(a), slices.Clip(a) }\n"
	const intermediate = "package sample\n\nimport \"slices\"\n\nfunc f(a, b []int) ([]int, []int) { return slices.Clip(a), slices.Clip(b) }\n"
	source, findings, err := refactor.Replay(refactor.FileChange{
		Path: "sample.go", Before: []byte(before), After: []byte(after), ModuleGoVersion: "go1.27",
	})
	require.NoError(t, err)
	require.Len(t, findings, 2)
	assert.Equal(t, "slicesclip", string(findings[0].Kind()))
	assert.Equal(t, "slicesclip", string(findings[1].Kind()))
	assert.Equal(t, intermediate, string(source))
}

func TestReplayLeavesCanonicalizationWhenOnlyTheKeyChanges(t *testing.T) {
	t.Parallel()

	const before = "package sample\nimport \"net/http\"; func f(h http.Header) string { return h.Get(http.CanonicalHeaderKey(\"Content-Type\")) }"
	const after = "package sample\nimport \"net/http\"; func f(h http.Header) string { return h.Get(http.CanonicalHeaderKey(\"Accept\")) }"
	source, findings, err := refactor.Replay(refactor.FileChange{
		Path: "sample.go", Before: []byte(before), After: []byte(after),
	})
	require.NoError(t, err)
	assert.Empty(t, findings)
	assert.Equal(t, before, string(source))
}

func TestReplayLeavesExtractionThatNeedsNewReturnType(t *testing.T) {
	t.Parallel()

	before := []byte("package sample; func f() float64 { return 1 }")
	after := []byte("package sample; func f() int { value := 1; return value }")
	source, findings, err := refactor.Replay(refactor.FileChange{
		Path: "sample.go", Before: before, After: after,
	})
	require.NoError(t, err)
	assert.Empty(t, findings)
	assert.Equal(t, before, source)
}
