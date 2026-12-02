package refactor

import (
	"fmt"
	"go/importer"
	"go/types"
	"sync"
)

// Resolve only the standard packages used by typed replay. Each source
// snapshot is checked in memory, without loading the checkout's dependencies.
var replayImports = new(standardImports{importer: importer.Default()})

type standardImports struct {
	mu       sync.Mutex
	importer types.Importer
}

func (i *standardImports) Import(path string) (*types.Package, error) {
	switch path {
	case "fmt", "time":
		i.mu.Lock()
		defer i.mu.Unlock()
		return i.importer.Import(path)
	default:
		return nil, fmt.Errorf("replay does not resolve import %q", path)
	}
}
