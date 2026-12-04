package cli

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-billy/v6/util"
	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	originalSource = "package p\nfunc f() int { old := 1; return old + 2 }\n"
	renamedSource  = "package p\nfunc f() int { next := 1; return next + 2 }\n"
	mixedSource    = "package p\nfunc f() int { next := 1; return next + 3 }\n"
)

func newRepo(t *testing.T) (*git.Repository, string) {
	t.Helper()
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	return repo, dir
}

func write(t *testing.T, repo *git.Repository, path, content string) {
	t.Helper()
	wt, err := repo.Worktree()
	require.NoError(t, err)
	require.NoError(t, util.WriteFile(wt.Filesystem(), path, []byte(content), 0o644))
}

func stage(t *testing.T, repo *git.Repository, paths ...string) {
	t.Helper()
	wt, err := repo.Worktree()
	require.NoError(t, err)
	for _, path := range paths {
		_, err := wt.Add(path)
		require.NoError(t, err)
	}
}

func commit(t *testing.T, repo *git.Repository, message string) plumbing.Hash {
	t.Helper()
	stage(t, repo, ".")
	wt, err := repo.Worktree()
	require.NoError(t, err)
	hash, err := wt.Commit(message, new(git.CommitOptions{
		Author: new(object.Signature{Name: "t", Email: "t@example.com", When: time.Now()}),
	}))
	require.NoError(t, err)
	return hash
}

func run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := Execute(t.Context(), args, &stdout, &stderr, "dev")
	return stdout.String(), stderr.String(), ExitCode(err)
}

func TestCheckReportsOnlyMixedChanges(t *testing.T) {
	t.Parallel()
	type testCase struct {
		name      string
		source    string
		readme    bool
		remaining []string
		code      int
	}
	for _, tc := range []testCase{
		{name: "pure rename", source: renamedSource, remaining: []string{}},
		{name: "pure behavior change", source: strings.Replace(originalSource, "+ 2", "+ 3", 1), remaining: []string{}},
		{name: "same-line behavior change", source: mixedSource, remaining: []string{"a.go"}, code: 1},
		{name: "README edit", source: renamedSource, readme: true, remaining: []string{"README.md"}, code: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo, dir := newRepo(t)
			write(t, repo, "a.go", originalSource)
			commit(t, repo, "first")
			write(t, repo, "a.go", tc.source)
			if tc.readme {
				write(t, repo, "README.md", "docs\n")
			}
			stdout, stderr, code := run(t, "check", "--repo", dir, "--format", "json")
			assert.Equal(t, tc.code, code)
			assert.Empty(t, stderr)
			var report struct {
				Mixed     bool     `json:"mixed"`
				Remaining []string `json:"remaining"`
				Findings  []struct {
					Kind string `json:"kind"`
				} `json:"findings"`
			}
			require.NoError(t, json.Unmarshal([]byte(stdout), &report))
			assert.Equal(t, tc.code == 1, report.Mixed)
			assert.Equal(t, tc.remaining, report.Remaining)
			if report.Mixed {
				require.Len(t, report.Findings, 1)
				assert.Equal(t, "rename-variable", report.Findings[0].Kind)
			} else {
				assert.Empty(t, report.Findings)
			}
		})
	}
}

func TestCheckSelectsStagedOrWorktree(t *testing.T) {
	t.Parallel()
	repo, dir := newRepo(t)
	write(t, repo, "a.go", originalSource)
	commit(t, repo, "first")
	write(t, repo, "a.go", mixedSource)
	stage(t, repo, "a.go")
	write(t, repo, "a.go", renamedSource)

	stdout, stderr, code := run(t, "check", "--repo", dir)
	assert.Equal(t, 1, code)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "in staged")
	assert.Contains(t, stdout, "rename variable old to next")

	stdout, stderr, code = run(t, "check", "--repo", dir, "--scope", "worktree")
	assert.Zero(t, code)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "No supported refactors mixed with other edits in worktree")
}

func TestCheckStagedUsesGitIndexFile(t *testing.T) {
	repo, dir := newRepo(t)
	write(t, repo, "a.go", originalSource)
	commit(t, repo, "first")
	write(t, repo, "a.go", mixedSource)
	stage(t, repo, "a.go")

	indexPath := filepath.Join(".git", "commit-index")
	require.NoError(t, os.Rename(filepath.Join(dir, ".git", "index"), filepath.Join(dir, indexPath)))
	write(t, repo, "a.go", renamedSource)
	stage(t, repo, "a.go")
	t.Chdir(dir)
	t.Setenv("GIT_INDEX_FILE", indexPath)

	stdout, stderr, code := run(t, "check", "--scope", "staged")
	assert.Equal(t, 1, code, "%s%s", stdout, stderr)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "rename variable old to next")
	assert.Contains(t, stdout, "Other edits in a.go")
}

func TestCheckFailsWithoutReportingInvalidInput(t *testing.T) {
	t.Parallel()
	repo, dir := newRepo(t)
	write(t, repo, "a.go", originalSource)
	commit(t, repo, "first")
	write(t, repo, "a.go", "package p\nfunc {\n")

	stdout, stderr, code := run(t, "check", "--repo", dir, "--format", "json")
	assert.Equal(t, 2, code)
	assert.Empty(t, stdout)
	assert.Contains(t, strings.ToLower(stderr), "analyze \"a.go\"")

	stdout, stderr, code = run(t, "check", "--commit", "HEAD", "--scope", "staged")
	assert.Equal(t, 2, code)
	assert.Empty(t, stdout)
	assert.Contains(t, strings.ToLower(stderr), "--commit cannot be combined with --scope staged")
}

func TestCheckReadsSelectedCommitFromLinkedWorktree(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required to create a linked worktree")
	}
	root := t.TempDir()
	mainDir := filepath.Join(root, "main")
	linkDir := filepath.Join(root, "linked")
	require.NoError(t, os.Mkdir(mainDir, 0o755))
	runGit(t, mainDir, "init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(mainDir, "a.go"), []byte(originalSource), 0o644))
	runGit(t, mainDir, "add", "a.go")
	runGit(t, mainDir, "commit", "-m", "first")
	require.NoError(t, os.WriteFile(filepath.Join(mainDir, "a.go"), []byte(mixedSource), 0o644))
	runGit(t, mainDir, "add", "a.go")
	runGit(t, mainDir, "commit", "-m", "second")
	runGit(t, mainDir, "worktree", "add", "-b", "linked", linkDir)
	require.NoError(t, os.WriteFile(filepath.Join(linkDir, "a.go"), []byte(originalSource), 0o644))
	subdir := filepath.Join(linkDir, "sub")
	require.NoError(t, os.Mkdir(subdir, 0o755))

	stdout, stderr, code := run(t, "check", "--repo", subdir, "--commit", "HEAD")
	assert.Equal(t, 1, code)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "in commit ")
	assert.Contains(t, stdout, "rename variable old to next")

	original := runGit(t, mainDir, "rev-parse", "HEAD")
	runGit(t, linkDir, "restore", "a.go")
	_, stderr, code = run(t, "fix", "--repo", subdir)
	require.Zero(t, code, stderr)
	assert.Equal(t, original, runGit(t, mainDir, "rev-parse", "HEAD"))
	assert.NotEqual(t, original, runGit(t, linkDir, "rev-parse", "HEAD"))
	assert.Equal(t, original, runGit(t, linkDir, "rev-parse", "HEAD@{1}"))
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	env := slices.DeleteFunc(os.Environ(), func(entry string) bool { return strings.HasPrefix(entry, "GIT_") })
	cmd.Env = append(env,
		"GIT_AUTHOR_NAME=t",
		"GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t",
		"GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_SYSTEM="+os.DevNull,
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
	return strings.TrimSpace(string(out))
}

func TestVersion(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	require.NoError(t, Execute(t.Context(), []string{"--version"}, &stdout, &stderr, "v1.2.3"))
	assert.Contains(t, stdout.String(), "v1.2.3")
}
