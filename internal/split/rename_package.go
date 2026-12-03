package split

import (
	"context"
	"path"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/refactor"
)

func replayPackageRenames(ctx context.Context, changes []gitchange.Change, plan *Plan) error {
	type candidate struct {
		source, destination string
		replay              refactor.FileExtraction
	}
	var candidates []candidate
	counts := make(map[string]int)
	for _, source := range changes {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch {
		case !source.DeletedGo:
			continue
		case source.CanMovePackageTo == nil:
			continue
		}
		for _, target := range changes {
			replay := packageRename(source, target)
			if replay.Finding == nil {
				continue
			}
			from, to := source.Source.Path, target.Source.Path
			candidates = append(candidates, candidate{from, to, replay})
			counts[from]++
			counts[to]++
		}
	}
	for _, candidate := range candidates {
		switch {
		case counts[candidate.source] != 1:
			continue
		case counts[candidate.destination] != 1:
			continue
		}
		plan.Sources[candidate.source] = nil
		plan.Sources[candidate.destination] = candidate.replay.Destination
		plan.Findings = append(plan.Findings, candidate.replay.Finding)
	}
	return nil
}

func packageRename(source, target gitchange.Change) refactor.FileExtraction {
	from, to := source.Source.Path, target.Source.Path
	switch {
	case !target.AddedGo:
		return refactor.FileExtraction{}
	case path.Base(from) != path.Base(to):
		return refactor.FileExtraction{}
	case path.Dir(path.Dir(from)) != path.Dir(path.Dir(to)):
		return refactor.FileExtraction{}
	}
	replay := refactor.RenameMovedPackage(source.Source, target.Source)
	switch {
	case replay.Finding == nil:
		return refactor.FileExtraction{}
	case !source.CanMovePackageTo(to):
		return refactor.FileExtraction{}
	}
	return replay
}
