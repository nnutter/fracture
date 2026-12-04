package gitchange

import (
	"errors"
	"fmt"
	"os"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/format/index"
	"github.com/go-git/go-git/v6/storage"
)

// withActiveIndex gives the snapshot and go-git's status walk the same index.
// Git resolves relative GIT_INDEX_FILE paths from the process directory.
//
//constable:nonmutating
func withActiveIndex(repo *git.Repository) (*git.Repository, error) {
	path := os.Getenv("GIT_INDEX_FILE")
	if path == "" {
		return repo, nil
	}
	idx, err := readIndexFile(repo, path)
	if err != nil {
		return nil, fmt.Errorf("read GIT_INDEX_FILE %q: %w", path, err)
	}
	view := *repo
	view.Storer = snapshotIndexStorage{Storer: repo.Storer, index: idx}
	return &view, nil
}

//constable:nonmutating
func readIndexFile(repo *git.Repository, path string) (*index.Index, error) {
	idx := new(index.Index{Version: 2})
	file, err := os.Open(path) // #nosec G703 -- GIT_INDEX_FILE explicitly selects the index to read.
	if errors.Is(err, os.ErrNotExist) {
		return idx, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	if info, err := file.Stat(); err == nil {
		idx.ModTime = info.ModTime()
	}

	cfg, err := repo.Config()
	if err != nil {
		return nil, err
	}
	hasher := plumbing.NewHasher(cfg.Extensions.ObjectFormat, plumbing.AnyObject, 0)
	var opts []index.Option
	if cfg.Index.SkipHash.IsTrue() {
		opts = append(opts, index.WithSkipHash())
	}
	if err := index.NewDecoder(file, hasher.Hash, opts...).Decode(idx); err != nil {
		return nil, err
	}
	return idx, nil
}

type snapshotIndexStorage struct {
	storage.Storer
	index *index.Index
}

//constable:nonmutating
func (s snapshotIndexStorage) Index() (*index.Index, error) {
	return s.index, nil
}
