// Package split plans how to separate refactors from a larger change.
package split

import (
	"bytes"
	"context"
	"fmt"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/refactor"
)

// Plan describes the intermediate sources and the paths with edits left over.
type Plan struct {
	Findings  []refactor.Refactoring
	Sources   map[string][]byte // A nil value removes the path.
	Remaining []string
}

// Mixed reports whether splitting would produce two nonempty changes.
func (p Plan) Mixed() bool {
	if len(p.Findings) == 0 {
		return false
	}
	return len(p.Remaining) > 0
}

// Build identifies supported refactorings and replays them on the base snapshot.
func Build(ctx context.Context, changes []gitchange.Change) (Plan, error) {
	plan := Plan{Sources: make(map[string][]byte)}
	for _, replay := range [...]func(context.Context, []gitchange.Change, *Plan) error{
		replayPackageRenames, replayDeclarationMoves, replayFileExtractions,
	} {
		if err := replay(ctx, changes, &plan); err != nil {
			return Plan{}, err
		}
	}
	for _, change := range changes {
		if err := ctx.Err(); err != nil {
			return Plan{}, err
		}
		source := change.Source
		relocated, moved := plan.Sources[source.Path]
		if moved {
			source.Before = relocated
		}
		intermediate, findings, err := refactor.Replay(source)
		if err != nil {
			return Plan{}, fmt.Errorf("analyze %q: %w", source.Path, err)
		}
		if len(findings) != 0 {
			plan.Sources[source.Path] = intermediate
			plan.Findings = append(plan.Findings, findings...)
		}
		if hasResidualChange(change, moved, intermediate) {
			plan.Remaining = append(plan.Remaining, source.Path)
		}
	}
	return plan, nil
}

func hasResidualChange(change gitchange.Change, moved bool, intermediate []byte) bool {
	switch {
	case !bytes.Equal(intermediate, change.Source.After):
		return true
	case !moved:
		return change.Other
	case change.AddedGo:
		return false
	case change.DeletedGo:
		return false
	default:
		return change.Other
	}
}
