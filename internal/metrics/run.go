package metrics

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const (
	defaultVersion = "devel"
	toolName       = "fracture"
)

// Run collects the metrics for one fracture invocation.
type Run struct {
	started         time.Time
	version         string
	noMetrics       bool
	mode            string
	repo            string
	loadDuration    time.Duration
	analyzeDuration time.Duration
	packages        int
	fixPasses       int
	filesFixed      int
	analyzers       map[string]AnalyzerStats
}

// NewRun starts a metrics run for the given tool version.
func NewRun(version string) *Run {
	return new(Run{
		started:   time.Now(),
		version:   version,
		analyzers: make(map[string]AnalyzerStats),
	})
}

// AddAnalyzeDuration adds d to the time spent running analyzers.
func (r *Run) AddAnalyzeDuration(d time.Duration) {
	r.analyzeDuration += d
}

// AddFixPass records one completed fix pass.
func (r *Run) AddFixPass() {
	r.fixPasses++
}

// AddFixed records one refactoring fixed by kind.
func (r *Run) AddFixed(kind string) {
	entry := r.analyzers[kind]
	entry.Fixed++
	r.analyzers[kind] = entry
}

// AddLoadDuration adds d to the time spent loading inputs.
func (r *Run) AddLoadDuration(d time.Duration) {
	r.loadDuration += d
}

// AddPackages adds n analysis units checked.
func (r *Run) AddPackages(n int) {
	r.packages += n
}

// AddReported records one refactoring reported by kind. Every reported
// refactoring includes a suggested fix.
func (r *Run) AddReported(kind string) {
	entry := r.analyzers[kind]
	entry.Diagnostics++
	entry.SuggestedFixes++
	r.analyzers[kind] = entry
}

// Finish appends the run metrics to the configured JSONL file, if enabled,
// and writes a warning to stderr when the append fails.
func (r *Run) Finish(exitCode int, stderr io.Writer) {
	if r.mode == "" {
		return
	}
	path := ResolvePath(r.noMetrics, os.Getenv, os.UserHomeDir)
	if path == "" {
		return
	}
	stats := r.analyzers
	if stats == nil {
		stats = make(map[string]AnalyzerStats)
	}
	event := RunEvent{
		SchemaVersion:     SchemaVersion,
		Timestamp:         r.started.UTC(),
		Tool:              toolName,
		Version:           cmp.Or(r.version, defaultVersion),
		Repo:              r.repoName(),
		Context:           DetectContext(os.Getenv),
		Mode:              r.mode,
		ExitCode:          exitCode,
		DurationMs:        time.Since(r.started).Milliseconds(),
		LoadDurationMs:    r.loadDuration.Milliseconds(),
		AnalyzeDurationMs: r.analyzeDuration.Milliseconds(),
		Packages:          r.packages,
		FixPasses:         r.fixPasses,
		FilesFixed:        r.filesFixed,
		Analyzers:         stats,
	}
	err := Append(path, event)
	if err != nil {
		if stderr != nil {
			_, _ = fmt.Fprintf(stderr, "%s: warning: analysis metrics not recorded: %v\n", toolName, err)
		}
	}
}

// SetFilesFixed records the number of files changed by an applied fix.
func (r *Run) SetFilesFixed(n int) {
	r.filesFixed = n
}

// SetMode records the command mode of the run.
func (r *Run) SetMode(mode string) {
	r.mode = mode
}

// SetNoMetrics disables metrics recording for the run when disabled is true.
func (r *Run) SetNoMetrics(disabled bool) {
	r.noMetrics = disabled
}

// SetRepo records the repository identifier for the run.
func (r *Run) SetRepo(repo string) {
	r.repo = repo
}

func (r *Run) repoName() string {
	if r.repo != "" {
		return r.repo
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return filepath.Base(cwd)
}
