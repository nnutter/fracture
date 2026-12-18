package refactor_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nnutter/fracture/internal/refactor"
)

func TestDetectRenameVariable(t *testing.T) {
	t.Parallel()
	before := []byte(`package p
import "fmt"
func greet() {
	name := "bob"
	fmt.Println(name)
}
`)
	after := []byte(`package p
import "fmt"
func greet() {
	user := "bob"
	fmt.Println(user)
}
`)
	got, err := refactor.Detect("a.go", before, after)
	require.NoError(t, err)
	require.Len(t, got, 1)
	r, ok := got[0].(refactor.RenameVariable)
	require.True(t, ok)
	require.Equal(t, "a.go", r.Path())
	require.Equal(t, "greet", r.Function)
	require.Equal(t, "name", r.BeforeName)
	require.Equal(t, "user", r.AfterName)
	require.Equal(t, 4, r.Line())
}

func TestDetectRenameParam(t *testing.T) {
	t.Parallel()
	before := []byte("package p\nfunc f(foo int) int { return foo + 1 }\n")
	after := []byte("package p\nfunc f(bar int) int { return bar + 1 }\n")
	got, err := refactor.Detect("a.go", before, after)
	require.NoError(t, err)
	require.Len(t, got, 1)
	r, ok := got[0].(refactor.RenameVariable)
	require.True(t, ok)
	require.Equal(t, "foo", r.BeforeName)
	require.Equal(t, "bar", r.AfterName)
	require.Equal(t, 2, r.Line())
}

func TestDetectNoRenameWhenIdentical(t *testing.T) {
	t.Parallel()
	src := []byte("package p\nfunc f() { x := 1; _ = x }\n")
	got, err := refactor.Detect("a.go", src, src)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestDetectNoRenameOnTypeChange(t *testing.T) {
	t.Parallel()
	before := []byte("package p\nfunc f() { x := 1; _ = x }\n")
	after := []byte("package p\nfunc f() { y := \"hi\"; _ = y }\n")
	got, err := refactor.Detect("a.go", before, after)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestDetectNoRenameWithMultipleEditedInitializers(t *testing.T) {
	t.Parallel()
	before := []byte("package p\nfunc f() int { x := 1; y := 2; return x + 10*y }\n")
	after := []byte("package p\nfunc f() int { a := 3; b := 4; return b + 10*a }\n")
	got, err := refactor.Detect("a.go", before, after)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestDetectRenameMixedWithOtherEdits(t *testing.T) {
	t.Parallel()
	before := []byte(`package p
import "fmt"
func f() {
	x := 1
	fmt.Println(x)
}
`)
	after := []byte(`package p
import "fmt"
func f() {
	y := 1
	fmt.Println(y)
	fmt.Println("extra")
}
`)
	got, err := refactor.Detect("a.go", before, after)
	require.NoError(t, err)
	require.Len(t, got, 1)
	r, ok := got[0].(refactor.RenameVariable)
	require.True(t, ok)
	require.Equal(t, "x", r.BeforeName)
	require.Equal(t, "y", r.AfterName)
}
