package metrics

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
)

const (
	// EnvPath overrides the default metrics JSONL file path.
	EnvPath = "ANALYSIS_METRICS_PATH"

	// EnvDisable disables metrics collection when set to a truthy value.
	EnvDisable = "ANALYSIS_METRICS_DISABLE"

	// EnvContext overrides automatic invocation context detection.
	EnvContext = "ANALYSIS_CONTEXT"

	defaultDirName  = "analysis-metrics"
	defaultFileName = "events.jsonl"
)

// ResolvePath returns the JSONL file path to append metrics to, or "" when
// metrics are disabled.
func ResolvePath(noMetrics bool, getenv func(string) string, userHomeDir func() (string, error)) string {
	if noMetrics {
		return ""
	}
	if isDisabled(getenv(EnvDisable)) {
		return ""
	}
	if path := strings.TrimSpace(getenv(EnvPath)); path != "" {
		return path
	}
	if stateHome := strings.TrimSpace(getenv("XDG_STATE_HOME")); stateHome != "" {
		return filepath.Join(stateHome, defaultDirName, defaultFileName)
	}
	home, err := userHomeDir()
	if err != nil {
		return ""
	}
	if isEmptyString(strings.TrimSpace(home)) {
		return ""
	}
	return filepath.Join(home, ".local", "state", defaultDirName, defaultFileName)
}

// DetectContext returns the invocation context from ANALYSIS_CONTEXT or
// falls back to environment-based detection ("ci", "hook", or "manual").
func DetectContext(getenv func(string) string) string {
	if explicit := strings.TrimSpace(getenv(EnvContext)); explicit != "" {
		return explicit
	}
	if isSet(getenv("CI")) {
		return "ci"
	}
	if isSet(getenv("GITHUB_ACTIONS")) {
		return "ci"
	}
	if isSet(getenv("GIT_INDEX_FILE")) {
		return "hook"
	}
	return "manual"
}

// RepoIdentifier returns the main module paths under root, sorted and joined
// by commas, or the base name of root when no module is found.
func RepoIdentifier(root string) string {
	modules := workModules(root)
	if len(modules) == 0 {
		modules = modulePath(filepath.Join(root, "go.mod"))
	}
	if len(modules) != 0 {
		slices.Sort(modules)
		return strings.Join(slices.Compact(modules), ",")
	}
	return filepath.Base(filepath.Clean(root))
}

func workModules(root string) []string {
	name := filepath.Join(root, "go.work")
	data, err := os.ReadFile(name) // #nosec G304 G703 -- The repository root selects the workspace file to read.
	if err != nil {
		return nil
	}
	work, err := modfile.ParseWork(name, data, nil)
	if err != nil {
		return nil
	}
	var modules []string
	for _, use := range work.Use {
		dir := use.Path
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
		modules = append(modules, modulePath(filepath.Join(dir, "go.mod"))...)
	}
	return modules
}

func modulePath(name string) []string {
	data, err := os.ReadFile(name) // #nosec G304 G703 -- The repository root selects the module file to read.
	if err != nil {
		return nil
	}
	file, err := modfile.ParseLax(name, data, nil)
	if err != nil {
		return nil
	}
	if file.Module == nil {
		return nil
	}
	if file.Module.Mod.Path == "" {
		return nil
	}
	return []string{file.Module.Mod.Path}
}

func isDisabled(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "0", "false":
		return false
	default:
		return true
	}
}

func isSet(s string) bool {
	return strings.TrimSpace(s) != ""
}

func isEmptyString(s string) bool {
	return s == ""
}
