package gitx

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"
)

// FS serves the files of ref as an fs.FS, read through g with root ".", the
// directory the process runs in. Everything reads a snapshot: nothing in the
// working tree is seen, and nothing is written.
func FS(g Git, ref string) fs.FS {
	return FSAt(g, ".", ref)
}

// FSAt is FS for a repository, or a directory in one, that is not the
// process's current directory.
func FSAt(g Git, root, ref string) fs.FS {
	return gitFS{g: g, root: root, ref: ref}
}

type gitFS struct {
	g    Git
	root string
	ref  string
}

var (
	_ fs.ReadFileFS = gitFS{}
	_ fs.ReadDirFS  = gitFS{}
)

// stat says whether name is a file or a directory at the ref.
func (f gitFS) stat(op, name string) (isDir bool, err error) {
	if !fs.ValidPath(name) {
		return false, &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	list, err := f.g.ListTree(context.Background(), f.root, f.ref, name)
	if err != nil {
		return false, &fs.PathError{Op: op, Path: name, Err: err}
	}
	switch {
	case len(list) == 1 && list[0] == name:
		return false, nil
	case len(list) == 0 && name != ".":
		return false, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	return true, nil
}

func (f gitFS) show(op, name string) ([]byte, error) {
	b, err := f.g.Show(context.Background(), f.root, f.ref, name)
	if errors.Is(err, ErrNotFound) {
		err = fs.ErrNotExist
	}
	if err != nil {
		return nil, &fs.PathError{Op: op, Path: name, Err: err}
	}
	return b, nil
}

func (f gitFS) ReadFile(name string) ([]byte, error) {
	isDir, err := f.stat("readfile", name)
	if err != nil {
		return nil, err
	}
	if isDir {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: errors.New("is a directory")}
	}
	return f.show("readfile", name)
}

func (f gitFS) ReadDir(name string) ([]fs.DirEntry, error) {
	isDir, err := f.stat("readdir", name)
	if err != nil {
		return nil, err
	}
	if !isDir {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
	}
	list, err := f.g.ListTree(context.Background(), f.root, f.ref, name)
	if err != nil {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: err}
	}
	prefix := ""
	if name != "." {
		prefix = name + "/"
	}
	children := map[string]bool{} // child name to is-directory
	for _, p := range list {
		child, _, nested := strings.Cut(strings.TrimPrefix(p, prefix), "/")
		children[child] = children[child] || nested
	}
	names := make([]string, 0, len(children))
	for n := range children {
		names = append(names, n)
	}
	sort.Strings(names)
	entries := make([]fs.DirEntry, len(names))
	for i, n := range names {
		entries[i] = entry{fs: f, name: n, full: path.Join(name, n), dir: children[n]}
	}
	return entries, nil
}

func (f gitFS) Open(name string) (fs.File, error) {
	isDir, err := f.stat("open", name)
	if err != nil {
		return nil, err
	}
	if isDir {
		entries, err := f.ReadDir(name)
		if err != nil {
			return nil, err
		}
		return &dirFile{info: info{name: path.Base(name), dir: true}, entries: entries}, nil
	}
	b, err := f.show("open", name)
	if err != nil {
		return nil, err
	}
	return &memFile{info: info{name: path.Base(name), size: int64(len(b))}, r: bytes.NewReader(b)}, nil
}

// info is the fs.FileInfo of an entry: read-only, with no modification time,
// because a tree carries none.
type info struct {
	name string
	size int64
	dir  bool
}

func (i info) Name() string       { return i.name }
func (i info) Size() int64        { return i.size }
func (i info) ModTime() time.Time { return time.Time{} }
func (i info) IsDir() bool        { return i.dir }
func (i info) Sys() any           { return nil }
func (i info) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

// entry is a directory entry whose size is read only when Info asks for it.
type entry struct {
	fs   gitFS
	name string
	full string
	dir  bool
}

func (e entry) Name() string { return e.name }
func (e entry) IsDir() bool  { return e.dir }
func (e entry) Type() fs.FileMode {
	if e.dir {
		return fs.ModeDir
	}
	return 0
}

func (e entry) Info() (fs.FileInfo, error) {
	if e.dir {
		return info{name: e.name, dir: true}, nil
	}
	b, err := e.fs.show("info", e.full)
	if err != nil {
		return nil, err
	}
	return info{name: e.name, size: int64(len(b))}, nil
}

type memFile struct {
	info info
	r    *bytes.Reader
}

func (f *memFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *memFile) Read(p []byte) (int, error) { return f.r.Read(p) }
func (f *memFile) Close() error               { return nil }

type dirFile struct {
	info    info
	entries []fs.DirEntry
}

func (d *dirFile) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *dirFile) Close() error               { return nil }
func (d *dirFile) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.info.name, Err: errors.New("is a directory")}
}

func (d *dirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		out := d.entries
		d.entries = nil
		return out, nil
	}
	if len(d.entries) == 0 {
		return nil, io.EOF
	}
	if n > len(d.entries) {
		n = len(d.entries)
	}
	out := d.entries[:n]
	d.entries = d.entries[n:]
	return out, nil
}
