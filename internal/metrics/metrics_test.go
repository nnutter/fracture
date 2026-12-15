package metrics_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nnutter/fracture/internal/metrics"
)

func TestResolvePath(t *testing.T) {
	t.Parallel()
	home := filepath.Join(string(filepath.Separator), "home", "alice")
	xdg := filepath.Join(string(filepath.Separator), "var", "state")
	custom := filepath.Join(string(filepath.Separator), "tmp", "custom.jsonl")

	cases := []struct {
		name      string
		noMetrics bool
		env       map[string]string
		homeDir   string
		homeErr   error
		want      string
	}{
		{
			name:    "default home fallback",
			homeDir: home,
			want:    filepath.Join(home, ".local", "state", "analysis-metrics", "events.jsonl"),
		},
		{
			name:    "xdg state home",
			env:     map[string]string{"XDG_STATE_HOME": xdg},
			homeDir: home,
			want:    filepath.Join(xdg, "analysis-metrics", "events.jsonl"),
		},
		{
			name:    "explicit path overrides xdg",
			env:     map[string]string{"XDG_STATE_HOME": xdg, metrics.EnvPath: custom},
			homeDir: home,
			want:    custom,
		},
		{
			name:      "no-metrics flag disables explicit path",
			noMetrics: true,
			env:       map[string]string{metrics.EnvPath: custom},
			homeDir:   home,
			want:      "",
		},
		{
			name:    "disable env var 1",
			env:     map[string]string{metrics.EnvDisable: "1", metrics.EnvPath: custom},
			homeDir: home,
			want:    "",
		},
		{
			name:    "disable env var trimmed true",
			env:     map[string]string{metrics.EnvDisable: " TRUE ", metrics.EnvPath: custom},
			homeDir: home,
			want:    "",
		},
		{
			name:    "disable env var false keeps enabled",
			env:     map[string]string{metrics.EnvDisable: " false ", metrics.EnvPath: custom},
			homeDir: home,
			want:    custom,
		},
		{
			name:    "disable env var 0 keeps enabled",
			env:     map[string]string{metrics.EnvDisable: "0", metrics.EnvPath: custom},
			homeDir: home,
			want:    custom,
		},
		{
			name:    "home dir error returns empty",
			homeErr: errors.New("no home"),
			want:    "",
		},
		{
			name:    "empty home returns empty",
			homeDir: "",
			want:    "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := metrics.ResolvePath(
				tc.noMetrics,
				func(key string) string { return tc.env[key] },
				func() (string, error) { return tc.homeDir, tc.homeErr },
			)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestDetectContext(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "explicit context wins",
			env:  map[string]string{metrics.EnvContext: "agent", "CI": "true", "GIT_INDEX_FILE": "/tmp/idx"},
			want: "agent",
		},
		{
			name: "ci env var",
			env:  map[string]string{"CI": "true"},
			want: "ci",
		},
		{
			name: "github actions env var",
			env:  map[string]string{"GITHUB_ACTIONS": "true"},
			want: "ci",
		},
		{
			name: "git hook index file",
			env:  map[string]string{"GIT_INDEX_FILE": "/repo/.git/index"},
			want: "hook",
		},
		{
			name: "manual fallback",
			env:  map[string]string{},
			want: "manual",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := metrics.DetectContext(func(key string) string { return tc.env[key] })
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestRepoIdentifier(t *testing.T) {
	t.Parallel()
	t.Run("module path", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/app\n\ngo 1.27\n")
		assert.Equal(t, "example.com/app", metrics.RepoIdentifier(dir))
	})
	t.Run("workspace modules sorted and joined", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "go.work"), "go 1.27\n\nuse (\n\t./b\n\t./a\n\t./a\n)\n")
		writeTestFile(t, filepath.Join(dir, "a", "go.mod"), "module example.com/a\n\ngo 1.27\n")
		writeTestFile(t, filepath.Join(dir, "b", "go.mod"), "module example.com/b\n\ngo 1.27\n")
		assert.Equal(t, "example.com/a,example.com/b", metrics.RepoIdentifier(dir))
	})
	t.Run("fallback to directory name", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "myrepo")
		require.NoError(t, os.Mkdir(dir, 0o755))
		assert.Equal(t, "myrepo", metrics.RepoIdentifier(dir))
	})
}

func TestAppend(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "nested", "analysis-metrics", "events.jsonl")
	first := metrics.RunEvent{
		Timestamp: time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC),
		Tool:      "fracture",
		Version:   "v1.0.0",
		Repo:      "example.com/repo",
		Context:   "hook",
		Mode:      "check",
		ExitCode:  0,
		Packages:  3,
	}
	second := metrics.RunEvent{
		Timestamp: time.Date(2026, 12, 10, 18, 1, 0, 0, time.UTC),
		Tool:      "fracture",
		Version:   "v1.0.0",
		Repo:      "example.com/repo",
		Context:   "manual",
		Mode:      "fix-commits",
		ExitCode:  0,
		FixPasses: 1,
		Analyzers: map[string]metrics.AnalyzerStats{
			"rename-variable": {Fixed: 2},
		},
	}

	require.NoError(t, metrics.Append(path, first))
	require.NoError(t, metrics.Append(path, second))

	dirInfo, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o750), dirInfo.Mode().Perm())
	fileInfo, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm())

	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	require.Len(t, lines, 2)

	var decodedFirst, decodedSecond metrics.RunEvent
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &decodedFirst))
	require.NoError(t, json.Unmarshal([]byte(lines[1]), &decodedSecond))
	assert.Equal(t, metrics.SchemaVersion, decodedFirst.SchemaVersion)
	assert.Equal(t, "hook", decodedFirst.Context)
	assert.NotNil(t, decodedFirst.Analyzers)
	assert.Equal(t, 1, decodedSecond.FixPasses)
	assert.Equal(t, metrics.AnalyzerStats{Fixed: 2}, decodedSecond.Analyzers["rename-variable"])
}

func TestRunFinishRecordsEvents(t *testing.T) {
	repoDir := filepath.Join(t.TempDir(), "myrepo")
	require.NoError(t, os.Mkdir(repoDir, 0o755))
	t.Chdir(repoDir)
	path := filepath.Join(t.TempDir(), "events.jsonl")
	t.Setenv(metrics.EnvPath, path)
	t.Setenv(metrics.EnvDisable, "")
	t.Setenv(metrics.EnvContext, "agent")

	check := metrics.NewRun("")
	check.SetMode(metrics.ModeCheck)
	check.SetRepo("example.com/repo")
	check.AddLoadDuration(7 * time.Millisecond)
	check.AddAnalyzeDuration(11 * time.Millisecond)
	check.AddPackages(2)
	check.AddReported("rename-variable")
	check.AddReported("rename-variable")
	check.AddReported("any")
	var stderr bytes.Buffer
	check.Finish(1, &stderr)
	assert.Empty(t, stderr.String())

	fix := metrics.NewRun("v1.2.3")
	fix.SetMode(metrics.ModeFixCommits)
	fix.AddFixPass()
	fix.SetFilesFixed(1)
	fix.AddFixed("rename-variable")
	fix.Finish(0, &stderr)
	assert.Empty(t, stderr.String())

	events := readEvents(t, path)
	require.Len(t, events, 2)

	first := events[0]
	assert.Equal(t, metrics.SchemaVersion, first.SchemaVersion)
	assert.Equal(t, "fracture", first.Tool)
	assert.Equal(t, "devel", first.Version)
	assert.Equal(t, "example.com/repo", first.Repo)
	assert.Equal(t, "agent", first.Context)
	assert.Equal(t, metrics.ModeCheck, first.Mode)
	assert.Equal(t, 1, first.ExitCode)
	assert.GreaterOrEqual(t, first.DurationMs, int64(0))
	assert.Equal(t, int64(7), first.LoadDurationMs)
	assert.Equal(t, int64(11), first.AnalyzeDurationMs)
	assert.Equal(t, 2, first.Packages)
	assert.Equal(t, 0, first.FixPasses)
	assert.Equal(t, 0, first.FilesFixed)
	assert.Equal(t, map[string]metrics.AnalyzerStats{
		"rename-variable": {Diagnostics: 2, SuggestedFixes: 2},
		"any":             {Diagnostics: 1, SuggestedFixes: 1},
	}, first.Analyzers)

	second := events[1]
	assert.Equal(t, "v1.2.3", second.Version)
	assert.Equal(t, "myrepo", second.Repo)
	assert.Equal(t, metrics.ModeFixCommits, second.Mode)
	assert.Equal(t, 0, second.ExitCode)
	assert.Equal(t, 1, second.FixPasses)
	assert.Equal(t, 1, second.FilesFixed)
	assert.Equal(t, map[string]metrics.AnalyzerStats{
		"rename-variable": {Fixed: 1},
	}, second.Analyzers)
}

func TestRunFinishSkipsDisabledAndMissingMode(t *testing.T) {
	t.Setenv(metrics.EnvDisable, "")
	path := filepath.Join(t.TempDir(), "events.jsonl")
	t.Setenv(metrics.EnvPath, path)

	noMode := metrics.NewRun("v1.0.0")
	noMode.Finish(0, new(bytes.Buffer))

	disabled := metrics.NewRun("v1.0.0")
	disabled.SetMode(metrics.ModeCheck)
	disabled.SetNoMetrics(true)
	disabled.Finish(0, new(bytes.Buffer))

	_, err := os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestRunFinishWarnsOnWriteFailure(t *testing.T) {
	t.Setenv(metrics.EnvDisable, "")
	t.Setenv(metrics.EnvPath, t.TempDir())

	run := metrics.NewRun("v1.0.0")
	run.SetMode(metrics.ModeCheck)
	var stderr bytes.Buffer
	run.Finish(0, &stderr)
	assert.Contains(t, stderr.String(), "fracture: warning: analysis metrics not recorded:")
	assert.Contains(t, stderr.String(), "is a directory")
}

func readEvents(t *testing.T, path string) []metrics.RunEvent {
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

func writeTestFile(t *testing.T, name, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o755))
	require.NoError(t, os.WriteFile(name, []byte(content), 0o600))
}
