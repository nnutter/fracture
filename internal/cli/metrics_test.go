package cli_test

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-billy/v6/util"
	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nnutter/fracture/internal/cli"
	"github.com/nnutter/fracture/internal/metrics"
)

const (
	metricsOriginalSource = "package p\nfunc f() int { old := 1; return old + 2 }\n"
	metricsMixedSource    = "package p\nfunc f() int { next := 1; return next + 3 }\n"
)

func TestCheckRecordsRunMetrics(t *testing.T) {
	repo, dir := newMetricsRepo(t)
	writeRepoFile(t, repo, "go.mod", "module example.com/sample\n\ngo 1.27\n")
	writeRepoFile(t, repo, "a.go", metricsOriginalSource)
	commitRepo(t, repo, "first")
	writeRepoFile(t, repo, "a.go", metricsMixedSource)
	path := setupMetricsEnv(t)

	stdout, stderr, code := runCLI(t, "check", "--repo", dir, "--format", "json")
	require.Equal(t, 1, code, stdout+stderr)
	assert.Empty(t, stderr)

	events := readMetricEvents(t, path)
	require.Len(t, events, 1)
	ev := events[0]
	assert.Equal(t, metrics.SchemaVersion, ev.SchemaVersion)
	assert.Equal(t, "fracture", ev.Tool)
	assert.Equal(t, "dev", ev.Version)
	assert.Equal(t, "example.com/sample", ev.Repo)
	assert.Equal(t, "manual", ev.Context)
	assert.Equal(t, metrics.ModeCheck, ev.Mode)
	assert.Equal(t, 1, ev.ExitCode)
	assert.GreaterOrEqual(t, ev.DurationMs, int64(0))
	assert.GreaterOrEqual(t, ev.LoadDurationMs, int64(0))
	assert.GreaterOrEqual(t, ev.AnalyzeDurationMs, int64(0))
	assert.Equal(t, 1, ev.Packages)
	assert.Equal(t, 0, ev.FixPasses)
	assert.Equal(t, 0, ev.FilesFixed)
	assert.NotNil(t, ev.Analyzers)
}

func TestCheckFailureRecordsMetrics(t *testing.T) {
	repo, dir := newMetricsRepo(t)
	writeRepoFile(t, repo, "a.go", metricsOriginalSource)
	commitRepo(t, repo, "first")
	writeRepoFile(t, repo, "a.go", "package p\nfunc {\n")
	path := setupMetricsEnv(t)

	stdout, stderr, code := runCLI(t, "check", "--repo", dir)
	assert.Equal(t, 2, code)
	assert.Empty(t, stdout)
	assert.NotEmpty(t, stderr)

	events := readMetricEvents(t, path)
	require.Len(t, events, 1)
	assert.Equal(t, 2, events[0].ExitCode)
	assert.Equal(t, metrics.ModeCheck, events[0].Mode)
}

func TestMetricsOptionsDisableRecording(t *testing.T) {
	repo, dir := newMetricsRepo(t)
	writeRepoFile(t, repo, "a.go", metricsOriginalSource)
	commitRepo(t, repo, "first")
	writeRepoFile(t, repo, "a.go", metricsMixedSource)
	path := setupMetricsEnv(t)

	stdout, stderr, code := runCLI(t, "check", "--repo", dir, "--no-metrics")
	assert.Equal(t, 1, code)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "rename variable")
	_, err := os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)

	t.Setenv(metrics.EnvDisable, "1")
	stdout, stderr, code = runCLI(t, "check", "--repo", dir)
	assert.Equal(t, 1, code)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, "rename variable")
	_, err = os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestMetricsWriteFailureDoesNotAffectCommand(t *testing.T) {
	repo, dir := newMetricsRepo(t)
	writeRepoFile(t, repo, "a.go", metricsOriginalSource)
	commitRepo(t, repo, "first")
	writeRepoFile(t, repo, "a.go", metricsMixedSource)
	path := setupMetricsEnv(t)
	require.NoError(t, os.Mkdir(path, 0o755))

	stdout, stderr, code := runCLI(t, "check", "--repo", dir)
	assert.Equal(t, 1, code)
	assert.Contains(t, stdout, "rename variable")
	assert.Contains(t, stderr, "fracture: warning: analysis metrics not recorded:")
}

func newMetricsRepo(t *testing.T) (*git.Repository, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "sample")
	require.NoError(t, os.Mkdir(dir, 0o755))
	repo, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	return repo, dir
}

func writeRepoFile(t *testing.T, repo *git.Repository, name, content string) {
	t.Helper()
	wt, err := repo.Worktree()
	require.NoError(t, err)
	require.NoError(t, util.WriteFile(wt.Filesystem(), name, []byte(content), 0o644))
}

func commitRepo(t *testing.T, repo *git.Repository, message string) plumbing.Hash {
	t.Helper()
	wt, err := repo.Worktree()
	require.NoError(t, err)
	_, err = wt.Add(".")
	require.NoError(t, err)
	hash, err := wt.Commit(message, new(git.CommitOptions{
		Author: new(object.Signature{Name: "t", Email: "t@example.com", When: time.Now()}),
	}))
	require.NoError(t, err)
	return hash
}

func runCLI(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := cli.Execute(t.Context(), args, &stdout, &stderr, "dev")
	return stdout.String(), stderr.String(), cli.ExitCode(err)
}

func setupMetricsEnv(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "events.jsonl")
	t.Setenv(metrics.EnvPath, path)
	t.Setenv(metrics.EnvDisable, "")
	t.Setenv(metrics.EnvContext, "")
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("GIT_INDEX_FILE", "")
	return path
}

func readMetricEvents(t *testing.T, path string) []metrics.RunEvent {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	events := make([]metrics.RunEvent, 0, len(lines))
	for _, line := range lines {
		var event metrics.RunEvent
		require.NoError(t, json.Unmarshal([]byte(line), &event))
		events = append(events, event)
	}
	return events
}
