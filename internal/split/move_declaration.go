package split

import (
	"context"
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
		from, move := findDeclarationMove(changes, target.Source)
		switch {
		case move.Finding == nil:
			continue
		case plan.Sources[from] != nil:
			continue
		case plan.Sources[target.Source.Path] != nil:
			continue
		}
		plan.Sources[from] = move.Source
		plan.Sources[target.Source.Path] = move.Destination
		plan.Findings = append(plan.Findings, move.Finding)
	}
	return nil
}

func findDeclarationMove(changes []gitchange.Change, target refactor.FileChange) (string, refactor.FileExtraction) {
	var from string
	var move refactor.FileExtraction
	bestDistance := -1
	for _, change := range changes {
		switch {
		case change.Other:
			continue
		case change.AddedGo:
			continue
		}
		source := change.Source
		distance := directoryDistance(source.Path, target.Path)
		if distance == 0 || fartherMove(distance, bestDistance) {
			continue
		}
		candidate := refactor.MoveDeclaration(source, target)
		if candidate.Finding == nil {
			continue
		}
		if distance == bestDistance {
			from, move = "", refactor.FileExtraction{}
			continue
		}
		from, move, bestDistance = source.Path, candidate, distance
	}
	return from, move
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
