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

// RewriteTree writes a copy of the tree with regular files replaced, added, or deleted.
// A nil source removes the path.
func RewriteTree(store storer.EncodedObjectStorer, tree *object.Tree, sources map[string][]byte) (plumbing.Hash, error) {
	current := tree
	for _, path := range slices.Sorted(maps.Keys(sources)) {
		hash, err := rewriteTreePath(store, current, path, sources[path])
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

func rewriteTreePath(store storer.EncodedObjectStorer, tree *object.Tree, path string, contents []byte) (plumbing.Hash, error) {
	entries, err := rewriteTreeEntries(store, tree.Entries, path, contents)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	return writeTreeEntries(store, entries)
}

func rewriteTreeEntries(store storer.EncodedObjectStorer, entries []object.TreeEntry, path string, contents []byte) ([]object.TreeEntry, error) {
	name, childPath, nested := strings.Cut(path, "/")
	index := slices.IndexFunc(entries, func(entry object.TreeEntry) bool { return entry.Name == name })
	entries = slices.Clone(entries)
	switch {
	case index >= 0:
	case contents == nil:
		return entries, nil
	default:
		mode := filemode.Regular
		if nested {
			mode = filemode.Dir
		}
		index = len(entries)
		entries = append(entries, object.TreeEntry{Name: name, Mode: mode})
	}
	entry := &entries[index]
	if nested {
		hash, empty, err := rewriteSubtree(store, *entry, childPath, contents)
		if err != nil {
			return nil, err
		}
		if empty {
			return slices.Delete(entries, index, index+1), nil
		}
		entry.Hash = hash
		return entries, nil
	}
	if !isStagedFile(entry.Mode) {
		return nil, fmt.Errorf("expected a regular file, found mode %s", entry.Mode)
	}
	if contents == nil {
		return slices.Delete(entries, index, index+1), nil
	}
	hash, err := replaceBlob(store, *entry, contents)
	entry.Hash = hash
	return entries, err
}

func writeTreeEntries(store storer.EncodedObjectStorer, entries []object.TreeEntry) (plumbing.Hash, error) {
	sort.Sort(object.TreeEntrySorter(entries))
	next := object.Tree{Entries: entries}
	encoded := store.NewEncodedObject()
	if err := next.Encode(encoded); err != nil {
		return plumbing.ZeroHash, err
	}
	return store.SetEncodedObject(encoded)
}

func rewriteSubtree(store storer.EncodedObjectStorer, entry object.TreeEntry, path string, contents []byte) (plumbing.Hash, bool, error) {
	if entry.Mode != filemode.Dir {
		return plumbing.ZeroHash, false, object.ErrDirectoryNotFound
	}
	var entries []object.TreeEntry
	if entry.Hash != plumbing.ZeroHash {
		child, err := object.GetTree(store, entry.Hash)
		if err != nil {
			return plumbing.ZeroHash, false, err
		}
		entries = child.Entries
	}
	entries, err := rewriteTreeEntries(store, entries, path, contents)
	if err != nil {
		return plumbing.ZeroHash, false, err
	}
	if len(entries) == 0 {
		return plumbing.ZeroHash, true, nil
	}
	hash, err := writeTreeEntries(store, entries)
	return hash, false, err
}

func replaceBlob(store storer.EncodedObjectStorer, entry object.TreeEntry, contents []byte) (plumbing.Hash, error) {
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
