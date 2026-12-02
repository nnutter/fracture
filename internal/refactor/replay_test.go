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
	}{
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
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			const pkg = "package sample\n"
			source, findings, err := refactor.Replay(refactor.FileChange{
				Path: "sample.go", Before: []byte(pkg + tc.before), After: []byte(pkg + tc.after),
			})
			require.NoError(t, err)
			require.Len(t, findings, 1)
			assert.Equal(t, tc.kind, findings[0].Kind())
			assert.Equal(t, pkg+tc.intermediate, string(source))
		})
	}
}
