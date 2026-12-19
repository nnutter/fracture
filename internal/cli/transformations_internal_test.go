package cli

import (
	"embed"
	"encoding/json/v2"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/refactor"
)

//go:embed testdata/transformations
var transformationFixtures embed.FS

type transformationFinding struct {
	Kind        refactor.Kind `json:"kind"`
	File        string        `json:"file"`
	Line        int           `json:"line"`
	Description string        `json:"description"`
}

type transformationFixture struct {
	name       string
	Origin     string                  `json:"origin"`
	Findings   []transformationFinding `json:"findings"`
	Remaining  []string                `json:"remaining"`
	Difficulty fixtureDifficulty       `json:"difficulty"`
	Role       fixtureRole             `json:"role"`
}

type transformationReport struct {
	Scope     gitchange.Scope         `json:"scope"`
	Mixed     bool                    `json:"mixed"`
	Findings  []transformationFinding `json:"findings"`
	Remaining []string                `json:"remaining"`
}

func TestCheckTransformations(t *testing.T) {
	t.Parallel()
	fixtures, err := fs.Sub(transformationFixtures, "testdata/transformations")
	require.NoError(t, err)
	module, err := fs.ReadFile(fixtures, "go.mod.txt")
	require.NoError(t, err)
	entries, err := fs.ReadDir(fixtures, ".")
	require.NoError(t, err)

	var transformations, standalone []transformationFixture
	var other transformationFixture
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		data, err := fs.ReadFile(fixtures, path.Join(entry.Name(), "case.json"))
		require.NoError(t, err)
		fixture := transformationFixture{name: entry.Name()}
		require.NoError(t, json.Unmarshal(data, &fixture, json.RejectUnknownMembers(true)), fixture.name)
		require.NotEmpty(t, fixture.Origin, fixture.name)
		switch fixture.Role.placement.(type) {
		case otherChangeFixture:
			require.Empty(t, other.name, "duplicate other-change fixture %q", fixture.name)
			other = fixture
		case standaloneFixture:
			standalone = append(standalone, fixture)
		case matrixFixture, nil:
			transformations = append(transformations, fixture)
		}
	}

	require.NotEmpty(t, other.name)
	t.Run(other.name, func(t *testing.T) {
		checkTransformationFixtures(t, fixtures, module, other)
	})
	for _, fixture := range standalone {
		t.Run(fixture.name, func(t *testing.T) {
			checkTransformationFixtures(t, fixtures, module, fixture)
		})
		t.Run("with-other/"+fixture.name, func(t *testing.T) {
			checkTransformationFixtures(t, fixtures, module, fixture, other)
		})
	}
	for _, experiment := range transformationCases(transformations) {
		t.Run(experiment.name, func(t *testing.T) {
			checkTransformationFixtures(t, fixtures, module, experiment.parts...)
		})
		t.Run("with-other/"+experiment.name, func(t *testing.T) {
			checkTransformationFixtures(t, fixtures, module, append(slices.Clone(experiment.parts), other)...)
		})
	}
}

type transformationCase struct {
	name  string
	parts []transformationFixture
}

func transformationCases(fixtures []transformationFixture) []transformationCase {
	var cases []transformationCase
	for _, fixture := range fixtures {
		cases = append(cases, transformationCase{"single/" + fixture.name, []transformationFixture{fixture}})
	}
	for _, fixture := range fixtures {
		cases = append(cases, transformationCase{"repeat/" + fixture.name, []transformationFixture{fixture, fixture}})
	}
	for i, first := range fixtures {
		for _, second := range fixtures[i+1:] {
			name := "pair/" + first.name + "+" + second.name
			cases = append(cases, transformationCase{name, []transformationFixture{first, second}})
		}
	}
	return cases
}

func checkTransformationFixtures(t *testing.T, fixtures fs.FS, module []byte, parts ...transformationFixture) {
	t.Helper()
	var unsupported []string
	for _, part := range parts {
		reason := part.Difficulty.String()
		if reason != "" && !slices.Contains(unsupported, reason) {
			unsupported = append(unsupported, reason)
		}
	}
	if len(unsupported) != 0 {
		t.Skipf("unimplemented (%s)", strings.Join(unsupported, ", "))
	}
	t.Parallel()

	before, after, want := composeTransformations(t, fixtures, parts)
	dir := installTransformationTrees(t, module, before, after)
	var wantCode int
	if want.Mixed {
		wantCode = 1
	}

	stdout, stderr, code := run(t, "check", "--repo", dir, "HEAD", "--format", "json")
	assert.Equal(t, wantCode, code)
	assert.Empty(t, stderr)
	var got transformationReport
	require.NoError(t, json.Unmarshal([]byte(stdout), &got))
	assert.Equal(t, want.Scope, got.Scope)
	assert.Equal(t, want.Mixed, got.Mixed)
	assert.ElementsMatch(t, want.Findings, got.Findings)
	assert.ElementsMatch(t, want.Remaining, got.Remaining)
}

func composeTransformations(t *testing.T, fixtures fs.FS, parts []transformationFixture) (before, after map[string]string, want transformationReport) {
	t.Helper()
	before = make(map[string]string)
	after = make(map[string]string)
	want = transformationReport{Scope: gitchange.ScopeWorktree}
	for i, part := range parts {
		var prefix string
		if len(parts) > 1 {
			if !part.Role.preservesPaths() {
				prefix = "fixture_" + string(rune('a'+i))
			}
		}
		readTransformationTree(t, fixtures, part.name, "before", prefix, before)
		readTransformationTree(t, fixtures, part.name, "after", prefix, after)
		for _, finding := range part.Findings {
			finding.File = path.Join(prefix, finding.File)
			want.Findings = append(want.Findings, finding)
		}
		for _, file := range part.Remaining {
			want.Remaining = append(want.Remaining, path.Join(prefix, file))
		}
	}
	if len(want.Findings) != 0 {
		want.Mixed = len(want.Remaining) != 0
	}
	if !want.Mixed {
		want.Findings = nil
		want.Remaining = nil
	}
	return before, after, want
}

func installTransformationTrees(t *testing.T, module []byte, before, after map[string]string) string {
	t.Helper()
	repo, dir := newRepo(t)
	if _, hasWorkspace := before["go.work"]; !hasWorkspace {
		write(t, repo, "go.mod", string(module))
	}
	for file, content := range before {
		write(t, repo, file, content)
	}
	commit(t, repo, "before transformation")
	for file := range before {
		if _, present := after[file]; !present {
			require.NoError(t, os.Remove(filepath.Join(dir, filepath.FromSlash(file))))
		}
	}
	for file, content := range after {
		if original, present := before[file]; !present {
			write(t, repo, file, content)
			stage(t, repo, file)
		} else if original != content {
			write(t, repo, file, content)
		}
	}

	return dir
}

func readTransformationTree(t *testing.T, fixtures fs.FS, name, side, prefix string, files map[string]string) {
	t.Helper()
	tree, err := fs.Sub(fixtures, path.Join(name, side))
	require.NoError(t, err)
	require.NoError(t, fs.WalkDir(tree, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(tree, file)
		if err != nil {
			return err
		}
		source := string(content)
		if prefix != "" {
			const fixtureImport = `"example.com/fracture-fixture/`
			source = strings.ReplaceAll(source, fixtureImport, fixtureImport+prefix+"/")
		}
		files[path.Join(prefix, strings.TrimSuffix(file, ".txt"))] = source
		return nil
	}))
}
