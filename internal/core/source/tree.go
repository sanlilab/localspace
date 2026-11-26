package source

import (
	"context"
	"io/fs"
	"path"
	"strings"
	"time"
)

// Tree is the directory dir of commit in the repository at repoDir, read with git without checking anything out,
// so discovery can inspect a service before its worktree exists. It reads files and lists directories; Open
// itself is not supported.
func Tree(ctx context.Context, repoDir, commit, dir string) fs.FS {
	return tree{ctx: ctx, git: repoGit{dir: repoDir}, commit: commit, dir: dir}
}

type tree struct {
	ctx    context.Context
	git    repoGit
	commit string
	dir    string
}

func (t tree) spec(name string) string {
	return t.commit + ":" + path.Join(t.dir, name)
}

func (t tree) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
}

// ReadFile implements [fs.ReadFileFS].
func (t tree) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrInvalid}
	}

	out, err := t.git.run(t.ctx, "show", t.spec(name))
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}

	return []byte(out), nil
}

// Stat implements [fs.StatFS].
func (t tree) Stat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrInvalid}
	}

	kind, err := t.git.run(t.ctx, "cat-file", "-t", t.spec(name))
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}

	return entry{name: path.Base(name), dir: kind == "tree"}, nil
}

// ReadDir implements [fs.ReadDirFS].
func (t tree) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}

	lines, err := t.git.lines(t.ctx, "ls-tree", t.spec(name))
	if err != nil {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}

	entries := make([]fs.DirEntry, 0, len(lines))

	for _, l := range lines {
		// <mode> SP <type> SP <object> TAB <name>
		meta, file, ok := strings.Cut(l, "\t")
		if ok {
			entries = append(entries, entry{name: file, dir: strings.Contains(meta, " tree ")})
		}
	}

	return entries, nil
}

// entry describes a file or directory of a tree: its name and whether it is a directory.
type entry struct {
	name string
	dir  bool
}

func (e entry) Name() string               { return e.name }
func (e entry) IsDir() bool                { return e.dir }
func (e entry) Type() fs.FileMode          { return e.Mode().Type() }
func (e entry) Info() (fs.FileInfo, error) { return e, nil }
func (e entry) Size() int64                { return 0 }
func (e entry) ModTime() time.Time         { return time.Time{} }
func (e entry) Sys() any                   { return nil }

func (e entry) Mode() fs.FileMode {
	if e.dir {
		return fs.ModeDir
	}

	return 0
}
