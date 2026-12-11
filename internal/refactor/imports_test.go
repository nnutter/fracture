package refactor_test

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nnutter/fracture/internal/refactor"
)

// Imported packages carry lazily expanded instantiations of generic types.
// Independent replays share no imported state, so they must be able to run
// concurrently without racing on that lazy state.
func TestReplayConcurrentImports(t *testing.T) {
	t.Parallel()

	const before = `package sample

import "go/types"

func Print(tuple *types.Tuple) {
	for n := 0; n < tuple.Len(); n++ {
		item := tuple.At(n)
		println(item.Name())
	}
}
`
	const after = `package sample

import "go/types"

func Print(tuple *types.Tuple) {
	for item := range tuple.Variables() {
		item := item
		println(item.Name())
	}
}
`
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				_, findings, err := refactor.Replay(refactor.FileChange{
					Path: "sample.go", Before: []byte(before), After: []byte(after), ModuleGoVersion: "go1.27",
				})
				assert.NoError(t, err)
				assert.NotEmpty(t, findings)
			}
		})
	}
	wg.Wait()
}
