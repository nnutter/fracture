package split

import (
	"context"
	"path"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/refactor"
)

func replayFileExtractions(ctx context.Context, changes []gitchange.Change, plan *Plan) error {
	for _, target := range changes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !target.AddedGo {
			continue
		}
		from, move := findExtraction(changes, target.Source, plan.Sources)
		if move.Finding == nil {
			continue
		}
		plan.Sources[from] = move.Source
		plan.Sources[target.Source.Path] = move.Destination
		plan.Findings = append(plan.Findings, move.Finding)
	}
	return nil
}

func findExtraction(changes []gitchange.Change, target refactor.FileChange, replayed map[string][]byte) (string, refactor.FileExtraction) {
	var from string
	var move refactor.FileExtraction
	for _, change := range changes {
		source := change.Source
		switch {
		case change.Other:
			continue
		case path.Dir(source.Path) != path.Dir(target.Path):
			continue
		}
		if intermediate, found := replayed[source.Path]; found {
			source.Before = intermediate
		}
		candidate := refactor.ExtractToFile(source, target)
		if candidate.Finding == nil {
			continue
		}
		if from != "" {
			return "", refactor.FileExtraction{}
		}
		from, move = source.Path, candidate
	}
	return from, move
}
