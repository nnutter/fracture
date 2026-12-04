package split

import (
	"context"
	"maps"
	"path"
	"strings"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/refactor"
)

func replayDeclarationMoves(ctx context.Context, changes []gitchange.Change, plan *Plan) error {
	for _, target := range changes {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch {
		case target.Other:
			continue
		case target.AddedGo:
			continue
		}
		move := findDeclarationMove(changes, target)
		if move.finding != nil && !relocationOverlaps(plan.Sources, move.sources) {
			maps.Copy(plan.Sources, move.sources)
			plan.Findings = append(plan.Findings, move.finding)
		}
	}
	return nil
}

func findDeclarationMove(changes []gitchange.Change, target gitchange.Change) packageRelocation {
	var move packageRelocation
	bestDistance := -1
	for _, source := range changes {
		switch {
		case source.Other:
			continue
		case source.AddedGo:
			continue
		}
		distance := directoryDistance(source.Source.Path, target.Source.Path)
		if distance == 0 || fartherMove(distance, bestDistance) {
			continue
		}
		candidate := declarationMoveWithImporters(changes, source, target)
		if candidate.finding == nil {
			continue
		}
		if distance == bestDistance {
			move = packageRelocation{}
			continue
		}
		move, bestDistance = candidate, distance
	}
	return move
}

func declarationMoveWithImporters(changes []gitchange.Change, source, target gitchange.Change) packageRelocation {
	replay := refactor.MoveDeclaration(source.Source, target.Source)
	if replay.Finding == nil {
		return packageRelocation{}
	}
	files := make(map[string][]byte)
	if source.BaseImporters != nil {
		destination := relocatedPackage(target, replay.Destination)
		files = replayImporters(changes, source, func(change refactor.FileChange) ([]byte, bool) {
			return refactor.ReplayDeclarationImport(change, source.ImportPath, target.ImportPath, replay.Name, destination)
		})
		if files == nil {
			return packageRelocation{}
		}
	}
	files[source.Source.Path] = replay.Source
	files[target.Source.Path] = replay.Destination
	return packageRelocation{files, replay.Finding}
}

func relocatedPackage(target gitchange.Change, updated []byte) []refactor.PackageFile {
	load := target.Source.BaseImport
	if load == nil {
		return nil
	}
	files := load(target.ImportPath)
	for i := range files {
		if files[i].Name == path.Base(target.Source.Path) {
			files[i].Source = updated
			return files
		}
	}
	return nil
}

func relocationOverlaps(existing, candidate map[string][]byte) bool {
	for path := range candidate {
		if _, found := existing[path]; found {
			return true
		}
	}
	return false
}

func fartherMove(distance, best int) bool {
	if best < 0 {
		return false
	}
	return distance > best
}

func directoryDistance(first, second string) int {
	a, b := path.Dir(first), path.Dir(second)
	if a == b {
		return 0
	}
	if a == "." {
		return 1 + strings.Count(b, "/")
	}
	if b == "." {
		return 1 + strings.Count(a, "/")
	}
	headA, restA, _ := strings.Cut(a, "/")
	headB, restB, _ := strings.Cut(b, "/")
	if headA == headB {
		return directoryDistance(path.Join(restA, "_"), path.Join(restB, "_"))
	}
	return strings.Count(a, "/") + strings.Count(b, "/") + 2
}
