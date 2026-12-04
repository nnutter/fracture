package split

import (
	"context"
	"maps"
	"path"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/refactor"
)

type packageRelocation struct {
	sources map[string][]byte
	finding refactor.Refactoring
}

func replayPackageRenames(ctx context.Context, changes []gitchange.Change, plan *Plan) error {
	var candidates []packageRelocation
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
			candidate := packageRenameWithImporters(changes, source, target)
			if candidate.finding == nil {
				continue
			}
			candidates = append(candidates, candidate)
			for path := range candidate.sources {
				counts[path]++
			}
		}
	}
	for _, candidate := range candidates {
		if uniqueRelocation(candidate.sources, counts) {
			maps.Copy(plan.Sources, candidate.sources)
			plan.Findings = append(plan.Findings, candidate.finding)
		}
	}
	return nil
}

func packageRenameWithImporters(changes []gitchange.Change, source, target gitchange.Change) packageRelocation {
	replay := packageRename(source, target)
	if replay.Finding == nil {
		return packageRelocation{}
	}
	from, to := source.Source.Path, target.Source.Path
	files := replayImporters(changes, source, func(change refactor.FileChange) ([]byte, bool) {
		return refactor.ReplayPackageImport(change, source.ImportPath, target.ImportPath,
			refactor.PackageFile{Name: path.Base(to), Source: replay.Destination})
	})
	if files == nil {
		return packageRelocation{}
	}
	files[from], files[to] = nil, replay.Destination
	return packageRelocation{files, replay.Finding}
}

func packageRename(source, target gitchange.Change) refactor.FileExtraction {
	from, to := source.Source.Path, target.Source.Path
	switch {
	case !target.AddedGo:
		return refactor.FileExtraction{}
	case target.ImportPath == "":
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

func uniqueRelocation(sources map[string][]byte, counts map[string]int) bool {
	for path := range sources {
		if counts[path] != 1 {
			return false
		}
	}
	return true
}
