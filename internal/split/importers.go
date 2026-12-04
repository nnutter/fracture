package split

import (
	"bytes"
	"slices"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/refactor"
)

func replayImporters(changes []gitchange.Change, source gitchange.Change, rewrite func(refactor.FileChange) ([]byte, bool)) map[string][]byte {
	if source.BaseImporters == nil {
		return nil
	}
	paths, ok := source.BaseImporters()
	if !ok {
		return nil
	}
	files := make(map[string][]byte)
	for _, path := range paths {
		i := slices.IndexFunc(changes, func(change gitchange.Change) bool { return change.Source.Path == path })
		if i < 0 {
			return nil
		}
		change := changes[i].Source
		updated, ok := rewrite(change)
		if !ok {
			return nil
		}
		if !bytes.Equal(change.Before, updated) {
			files[path] = updated
		}
	}
	return files
}
