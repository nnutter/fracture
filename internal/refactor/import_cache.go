package refactor

import "sync"

// importCache owns the type packages imported while replaying one change.
// go/types mutates imported packages lazily when it expands instantiations,
// so concurrent replays must not share them.
type importCache struct {
	standard *standardImports
}

var importCachePool = sync.Pool{
	New: func() any { return newImportCache() },
}

func newImportCache() *importCache {
	return &importCache{standard: newStandardImports()}
}

func acquireImportCache() *importCache {
	return importCachePool.Get().(*importCache)
}

func releaseImportCache(cache *importCache) {
	importCachePool.Put(cache)
}
