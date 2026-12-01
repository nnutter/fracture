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
	Renames   []refactor.RenameVariable
	Sources   map[string][]byte
	Remaining []string
}

// Mixed reports whether splitting would produce two nonempty changes.
func (p Plan) Mixed() bool {
	if len(p.Renames) == 0 {
		return false
	}
	return len(p.Remaining) > 0
}

// Build identifies supported renames and replays them on the base snapshot.
func Build(ctx context.Context, changes []gitchange.Change) (Plan, error) {
	plan := Plan{Sources: make(map[string][]byte)}
	for _, change := range changes {
		if err := ctx.Err(); err != nil {
			return Plan{}, err
		}
		source := change.Source
		intermediate, renames, err := refactor.ApplyLocalRenames(source)
		if err != nil {
			return Plan{}, fmt.Errorf("analyze %q: %w", source.Path, err)
		}
		if len(renames) != 0 {
			plan.Sources[source.Path] = intermediate
			plan.Renames = append(plan.Renames, renames...)
		}
		if change.Other || !bytes.Equal(intermediate, source.After) {
			plan.Remaining = append(plan.Remaining, source.Path)
		}
	}
	return plan, nil
}
