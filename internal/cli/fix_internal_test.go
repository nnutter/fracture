package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFixSplitsHeadAndPreservesItsTree(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required to update the branch")
	}
	repo, dir := newRepo(t)
	const path = "nested/a.go"
	require.NoError(t, os.Mkdir(filepath.Join(dir, "nested"), 0o755))
	write(t, repo, path, originalSource)
	base := commit(t, repo, "first")
	write(t, repo, path, mixedSource)
	require.NoError(t, os.Chmod(filepath.Join(dir, path), 0o755))
	write(t, repo, "README", "notes\n")
	original := commit(t, repo, "Change behavior")
	originalCommit, err := repo.CommitObject(original)
	require.NoError(t, err)

	stdout, stderr, code := run(t, "fix", "--dry-run", "--repo", dir)
	require.Zero(t, code, stderr)
	assert.Contains(t, stdout, "Would split "+original.String())
	tip, err := repo.Head()
	require.NoError(t, err)
	assert.Equal(t, original, tip.Hash())

	stdout, stderr, code = run(t, "fix", "--repo", dir)
	require.Zero(t, code, stderr)
	assert.Contains(t, stdout, "Split "+original.String())

	tip, err = repo.Head()
	require.NoError(t, err)
	remainder, err := repo.CommitObject(tip.Hash())
	require.NoError(t, err)
	assert.Equal(t, originalCommit.TreeHash, remainder.TreeHash)
	assert.Equal(t, originalCommit.Message, remainder.Message)
	refactor, err := remainder.Parent(0)
	require.NoError(t, err)
	require.Len(t, refactor.ParentHashes, 1)
	assert.Equal(t, base, refactor.ParentHashes[0])
	assert.True(t, strings.HasPrefix(refactor.Message, "Refactor:"))
	file, err := refactor.File(path)
	require.NoError(t, err)
	source, err := file.Contents()
	require.NoError(t, err)
	assert.Equal(t, renamedSource, source)
	assert.Equal(t, filemode.Regular, file.Mode)
	assert.Empty(t, runGit(t, dir, "status", "--porcelain"))
	assert.Equal(t, original.String(), runGit(t, dir, "rev-parse", "HEAD@{1}"))
}

func TestFixRefusesDirtyWorktreeWithoutChangingHead(t *testing.T) {
	t.Parallel()
	repo, dir := newRepo(t)
	write(t, repo, "a.go", originalSource)
	commit(t, repo, "first")
	write(t, repo, "a.go", mixedSource)
	original := commit(t, repo, "mixed")
	write(t, repo, "a.go", renamedSource)

	stdout, stderr, code := run(t, "fix", "--repo", dir)
	assert.Equal(t, 2, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "clean index and worktree")
	tip, err := repo.Head()
	require.NoError(t, err)
	assert.Equal(t, original, tip.Hash())
	source, err := os.ReadFile(filepath.Join(dir, "a.go"))
	require.NoError(t, err)
	assert.Equal(t, renamedSource, string(source))
}

func TestFixPreservesSameLineEdits(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required to update the branch")
	}
	const prefix = "package sample\n\n"
	cases := []struct {
		name, before, intermediate, after string
		companion                         string
	}{
		{
			name:         "any",
			before:       "func Value() interface{} { return 1 }",
			intermediate: "func Value() any { return 1 }",
			after:        "func Value() any { return 2 }",
		},
		{
			name:         "De_Morgan",
			before:       "func Ready(a, b bool) (bool, int) { return !(a && b), 1 }",
			intermediate: "func Ready(a, b bool) (bool, int) { return !a || !b, 1 }",
			after:        "func Ready(a, b bool) (bool, int) { return !a || !b, 2 }",
		},
		{
			name:         "boolean_comparison",
			before:       "func Ready(ok bool) (bool, int) { return ok != false, 1 }",
			intermediate: "func Ready(ok bool) (bool, int) { return ok, 1 }",
			after:        "func Ready(ok bool) (bool, int) { return ok, 2 }",
		},
		{
			name:         "shadowed_boolean_constant",
			before:       "func Ready(a, b bool) (bool, bool) { return !(a && b), a == true }",
			intermediate: "func Ready(a, b bool) (bool, bool) { return !a || !b, a == true }",
			after:        "func Ready(a, b bool) (bool, bool) { return !a || !b, a }",
			companion:    "const true = false",
		},
		{
			name: "unused_parameter",
			before: "func value(n int, ignored bool) int { return n }\n" +
				"func Value() int { return value(1, true) }",
			intermediate: "func value(n int) int { return n }\n" +
				"func Value() int { return value(1) }",
			after: "func value(n int) int { return n }\n" +
				"func Value() int { return value(2) }",
		},
		{
			name: "type_rename",
			before: "type point struct{ x int }\n" +
				"func X() int { return point{x: 2}.x }",
			intermediate: "type coordinate struct{ x int }\n" +
				"func X() int { return coordinate{x: 2}.x }",
			after: "type coordinate struct{ x int }\n" +
				"func X() int { return coordinate{x: 3}.x }",
		},
		{
			name: "reordered_parameters",
			before: "func label(n int, prefix string) string { return prefix + string(rune(n)) }\n" +
				"func Label() string { return label(65, \"x\") }",
			intermediate: "func label(prefix string, n int) string { return prefix + string(rune(n)) }\n" +
				"func Label() string { return label(\"x\", 65) }",
			after: "func label(prefix string, n int) string { return prefix + string(rune(n)) }\n" +
				"func Label() string { return label(\"y\", 65) }",
		},
		{
			name:         "slice_lower_bound",
			before:       "func Tail(values []int) []int { return values[2:len(values)] }",
			intermediate: "func Tail(values []int) []int { return values[2:] }",
			after:        "func Tail(values []int) []int { return values[3:] }",
		},
		{
			name: "slice_lower_bound_with_side_effect",
			before: "func Tail(values []int, a, b bool) (bool, []int) {\n" +
				"\tlow := func() int { values = values[:1]; return 0 }\n" +
				"\treturn !(a && b), values[low():len(values)]\n}",
			intermediate: "func Tail(values []int, a, b bool) (bool, []int) {\n" +
				"\tlow := func() int { values = values[:1]; return 0 }\n" +
				"\treturn !a || !b, values[low():len(values)]\n}",
			after: "func Tail(values []int, a, b bool) (bool, []int) {\n" +
				"\tlow := func() int { values = values[:1]; return 0 }\n" +
				"\treturn !a || !b, values[low():]\n}",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo, dir := newRepo(t)
			write(t, repo, "go.mod", "module example.com/sample\n\ngo 1.27\n")
			write(t, repo, "sample.go", prefix+tc.before+"\n")
			if tc.companion != "" {
				write(t, repo, "companion.go", prefix+tc.companion+"\n")
			}
			commit(t, repo, "Add sample")
			write(t, repo, "sample.go", prefix+tc.after+"\n")
			commit(t, repo, "Change sample")

			_, stderr, code := run(t, "fix", "--repo", dir)
			require.Zero(t, code, stderr)
			assert.Equal(t, prefix+tc.intermediate, runGit(t, dir, "show", "HEAD^:sample.go"))
			assert.Equal(t, prefix+tc.after, runGit(t, dir, "show", "HEAD:sample.go"))
		})
	}
}

func TestFixMovesDeclarationAndPreservesItsEdit(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required to update the branch")
	}
	repo, dir := newRepo(t)
	const source, destination = "nested/z.go", "nested/a.go"
	const prefix = "package sample\n\n"
	const remaining = "func Other() int { return Value() }"
	const original = "func Value() int { return 2 }"
	const edited = "func Value() int { return 3 }"
	require.NoError(t, os.Mkdir(filepath.Join(dir, "nested"), 0o755))
	write(t, repo, source, prefix+original+"\n\n"+remaining+"\n")
	commit(t, repo, "Add sample")
	write(t, repo, source, prefix+remaining+"\n")
	write(t, repo, destination, prefix+edited+"\n")
	commit(t, repo, "Move and edit value")

	_, stderr, code := run(t, "fix", "--repo", dir)
	require.Zero(t, code, stderr)
	assert.Equal(t, prefix+remaining, runGit(t, dir, "show", "HEAD^:"+source))
	assert.Equal(t, prefix+original, runGit(t, dir, "show", "HEAD^:"+destination))
	assert.Equal(t, prefix+edited, runGit(t, dir, "show", "HEAD:"+destination))
}

func TestFixRenamesPackageAndPreservesClauseComment(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required to update the branch")
	}
	repo, dir := newRepo(t)
	const oldPath, newPath = "nested/sample/value.go", "nested/renamed/value.go"
	const body = "\n\nfunc Value() int { return 2 }"
	write(t, repo, "go.mod", "module example.com/sample\n\ngo 1.27\n")
	write(t, repo, oldPath, "package sample // original"+body+"\n")
	commit(t, repo, "Add sample package")
	runGit(t, dir, "rm", "--", oldPath)
	write(t, repo, newPath, "package renamed // edited"+body+"\n")
	commit(t, repo, "Rename package and edit comment")

	_, stderr, code := run(t, "fix", "--repo", dir)
	require.Zero(t, code, stderr)
	assert.Equal(t, newPath, runGit(t, dir, "ls-tree", "-r", "--name-only", "HEAD^", "nested"))
	assert.Equal(t, "package renamed // original"+body, runGit(t, dir, "show", "HEAD^:"+newPath))
	assert.Equal(t, "package renamed // edited"+body, runGit(t, dir, "show", "HEAD:"+newPath))
}

func TestFixPreservesArgumentEditWhenMovingDeclaration(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required to update the branch")
	}

	repo, dir := newRepo(t)
	const source, destination, caller = "src/value.go", "dest/value.go", "caller/caller.go"
	const moved = "func Double(n int) int { return n * 2 }"
	const retained = "func Retained() int { return 5 }"
	const originalCaller = "package caller\n\nimport \"example.com/sample/src\"\n\n" +
		"func Value() int { return src.Double(2) }"
	const replayedCaller = "package caller\n\nimport \"example.com/sample/dest\"\n\n" +
		"func Value() int { return dest.Double(2) }"
	const editedCaller = "package caller\n\nimport \"example.com/sample/dest\"\n\n" +
		"func Value() int { return dest.Double(3) }"

	write(t, repo, "go.mod", "module example.com/sample\n\ngo 1.27\n")
	write(t, repo, source, "package src\n\n"+retained+"\n\n"+moved+"\n")
	write(t, repo, destination, "package dest\n")
	write(t, repo, caller, originalCaller+"\n")
	write(t, repo, "other/other.go", "package other\n\nimport \"example.com/sample/src\"\n\n"+
		"func Other() int { return src.Retained() }\n")
	commit(t, repo, "Add packages")

	write(t, repo, source, "package src\n\n"+retained+"\n")
	write(t, repo, destination, "package dest\n\n"+moved+"\n")
	write(t, repo, caller, editedCaller+"\n")
	commit(t, repo, "Move declaration and change argument")
	originalTree := runGit(t, dir, "rev-parse", "HEAD^{tree}")

	_, stderr, code := run(t, "fix", "--repo", dir)
	require.Zero(t, code, stderr)
	assert.Equal(t, replayedCaller, runGit(t, dir, "show", "HEAD^:"+caller))
	assert.Equal(t, "package src\n\n"+retained, runGit(t, dir, "show", "HEAD^:"+source))
	assert.Equal(t, "package dest\n\n"+moved, runGit(t, dir, "show", "HEAD^:"+destination))
	assert.Equal(t, caller, runGit(t, dir, "diff", "--name-only", "HEAD^", "HEAD"))
	assert.Equal(t, originalTree, runGit(t, dir, "rev-parse", "HEAD^{tree}"))
}
