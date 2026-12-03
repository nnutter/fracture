package gitchange

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/go-git/go-git/v6/plumbing/storer"
)

// RewriteTree writes a copy of the tree with regular files replaced or added in existing directories.
func RewriteTree(store storer.EncodedObjectStorer, tree *object.Tree, sources map[string][]byte) (plumbing.Hash, error) {
	current := tree
	for _, path := range slices.Sorted(maps.Keys(sources)) {
		hash, err := replaceTreePath(store, current, path, sources[path])
		if err != nil {
			return plumbing.ZeroHash, fmt.Errorf("replace %q: %w", path, err)
		}
		current, err = object.GetTree(store, hash)
		if err != nil {
			return plumbing.ZeroHash, err
		}
	}
	return current.Hash, nil
}

func replaceTreePath(store storer.EncodedObjectStorer, tree *object.Tree, path string, contents []byte) (plumbing.Hash, error) {
	name, childPath, nested := strings.Cut(path, "/")
	index := slices.IndexFunc(tree.Entries, func(entry object.TreeEntry) bool { return entry.Name == name })
	entries := slices.Clone(tree.Entries)
	if index < 0 {
		if nested {
			return plumbing.ZeroHash, object.ErrEntryNotFound
		}
		index = len(entries)
		entries = append(entries, object.TreeEntry{Name: name, Mode: filemode.Regular})
	}
	entry := &entries[index]
	var err error
	if nested {
		entry.Hash, err = replaceSubtree(store, *entry, childPath, contents)
	} else {
		entry.Hash, err = replaceBlob(store, *entry, contents)
	}
	if err != nil {
		return plumbing.ZeroHash, err
	}
	sort.Sort(object.TreeEntrySorter(entries))
	next := object.Tree{Entries: entries}
	encoded := store.NewEncodedObject()
	if err := next.Encode(encoded); err != nil {
		return plumbing.ZeroHash, err
	}
	return store.SetEncodedObject(encoded)
}

func replaceSubtree(store storer.EncodedObjectStorer, entry object.TreeEntry, path string, contents []byte) (plumbing.Hash, error) {
	if entry.Mode != filemode.Dir {
		return plumbing.ZeroHash, object.ErrDirectoryNotFound
	}
	child, err := object.GetTree(store, entry.Hash)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	return replaceTreePath(store, child, path, contents)
}

func replaceBlob(store storer.EncodedObjectStorer, entry object.TreeEntry, contents []byte) (plumbing.Hash, error) {
	if !isStagedFile(entry.Mode) {
		return plumbing.ZeroHash, fmt.Errorf("expected a regular file, found mode %s", entry.Mode)
	}
	encoded := store.NewEncodedObject()
	encoded.SetType(plumbing.BlobObject)
	encoded.SetSize(int64(len(contents)))
	writer, err := encoded.Writer()
	if err != nil {
		return plumbing.ZeroHash, err
	}
	_, err = bytes.NewReader(contents).WriteTo(writer)
	if err := errors.Join(err, writer.Close()); err != nil {
		return plumbing.ZeroHash, err
	}
	return store.SetEncodedObject(encoded)
}
