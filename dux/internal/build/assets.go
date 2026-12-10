package build

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/duxlabs-dev/dux-icons/internal/color"
	"github.com/duxlabs-dev/dux-icons/internal/raster"
)

// DefaultAssets provides fallback assets for OpenAssets when callers pass nil.
var DefaultAssets fs.FS

type sourceFile struct {
	DiskPath string
	SrcRel   string
	FromArt  bool
}

func (s sourceFile) baseName() string {
	if s.DiskPath != "" {
		return filepath.Base(s.DiskPath)
	}
	return path.Base(s.SrcRel)
}

// Assets resolves template, own-icon, art override, and index template files
// from either an embedded/custom fs.FS or an explicit on-disk src directory.
type Assets struct {
	RootFS fs.FS
	SrcFS  fs.FS
	SrcDir string
	RawFS  fs.FS
}

// OpenAssets constructs Assets from assetsFS (defaults to DefaultAssets) and optional srcDir.
func OpenAssets(assetsFS fs.FS, srcDir string) (*Assets, error) {
	if assetsFS == nil {
		assetsFS = DefaultAssets
	}
	if srcDir != "" {
		diskSrc := os.DirFS(srcDir)
		return &Assets{
			RootFS: &dirSrcWrapFS{srcDir: srcDir, diskSrc: diskSrc, fallback: assetsFS},
			SrcFS:  diskSrc,
			SrcDir: srcDir,
			RawFS:  assetsFS,
		}, nil
	}
	if _, err := fs.Stat(assetsFS, "src/recipe.json"); err == nil {
		sub, err := fs.Sub(assetsFS, "src")
		if err != nil {
			return nil, color.NewBuildError("cannot open src assets: %v", err)
		}
		return &Assets{
			RootFS: assetsFS,
			SrcFS:  sub,
			RawFS:  assetsFS,
		}, nil
	}
	return &Assets{
		RootFS: &fsSrcWrapFS{srcFS: assetsFS, fallback: DefaultAssets},
		SrcFS:  assetsFS,
		RawFS:  assetsFS,
	}, nil
}

func (a *Assets) readIndexTemplate() (string, error) {
	if a.SrcDir != "" {
		diskPath := filepath.Join(filepath.Dir(a.SrcDir), "index.theme.in")
		data, err := os.ReadFile(diskPath)
		if err == nil {
			if !utf8.Valid(data) {
				return "", color.NewBuildError("cannot read %s: invalid UTF-8", diskPath)
			}
			return string(data), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", color.NewBuildError("cannot read %s: %v", diskPath, err)
		}
	}
	data, err := fs.ReadFile(a.RootFS, "index.theme.in")
	if err != nil {
		return "", color.NewBuildError("cannot read index.theme.in: %v", err)
	}
	if !utf8.Valid(data) {
		return "", color.NewBuildError("cannot read index.theme.in: invalid UTF-8")
	}
	return string(data), nil
}

var artAliases = map[string]string{
	"com.slack.Slack": "slack",
	"ghostty":         "com.mitchellh.ghostty",
}

func (a *Assets) artOverride(name string) (sourceFile, bool) {
	if a == nil || a.SrcFS == nil {
		return sourceFile{}, false
	}
	if canonical, ok := artAliases[name]; ok {
		name = canonical
	}
	rel := path.Join("art", "apps", name+".svg")
	info, err := fs.Stat(a.SrcFS, rel)
	if err != nil || info.IsDir() {
		return sourceFile{}, false
	}
	sf := sourceFile{SrcRel: rel, FromArt: true}
	if a.SrcDir != "" {
		sf.DiskPath = filepath.Join(a.SrcDir, "art", "apps", name+".svg")
	}
	return sf, true
}

func (a *Assets) srcDisplayPath(rel string) string {
	if a != nil && a.SrcDir != "" {
		return filepath.Join(a.SrcDir, filepath.FromSlash(rel))
	}
	return path.Join("src", rel)
}

func readSourceBytes(srcFS fs.FS, s sourceFile) ([]byte, error) {
	if s.DiskPath != "" {
		return raster.ReadSource(s.DiskPath)
	}
	if srcFS == nil || s.SrcRel == "" {
		return nil, color.NewSkip("unreadable")
	}
	info, err := fs.Stat(srcFS, s.SrcRel)
	if err != nil || info.IsDir() {
		return nil, color.NewSkip("unreadable")
	}
	if info.Size() > raster.MaxSourceBytes {
		return nil, color.NewSkip("too-large")
	}
	f, err := srcFS.Open(s.SrcRel)
	if err != nil {
		return nil, color.NewSkip("unreadable")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, raster.MaxSourceBytes+1))
	if err != nil {
		return nil, color.NewSkip("unreadable")
	}
	if len(data) > raster.MaxSourceBytes {
		return nil, color.NewSkip("too-large")
	}
	return data, nil
}

func readSrcUTF8(srcFS fs.FS, rel string) (string, error) {
	info, err := fs.Stat(srcFS, rel)
	if err != nil || info.IsDir() {
		return "", color.NewSkip("unreadable")
	}
	data, err := fs.ReadFile(srcFS, rel)
	if err != nil || !utf8.Valid(data) {
		return "", color.NewSkip("unreadable")
	}
	return string(data), nil
}

type ownIconEntry struct {
	Context string
	Name    string
	Rel     string
}

func listOwnIcons(srcFS fs.FS) ([]ownIconEntry, error) {
	if srcFS == nil {
		return nil, nil
	}
	ctxs, err := fs.ReadDir(srcFS, "own")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []ownIconEntry
	for _, ctxEntry := range ctxs {
		ctxName := ctxEntry.Name()
		ctxRel := path.Join("own", ctxName)
		ctxInfo, err := fs.Stat(srcFS, ctxRel)
		if err != nil || !ctxInfo.IsDir() {
			continue
		}
		files, err := fs.ReadDir(srcFS, ctxRel)
		if err != nil {
			continue
		}
		for _, f := range files {
			fname := f.Name()
			if !strings.HasSuffix(fname, ".svg") {
				continue
			}
			fRel := path.Join(ctxRel, fname)
			fInfo, err := fs.Stat(srcFS, fRel)
			if err != nil || fInfo.IsDir() {
				continue
			}
			out = append(out, ownIconEntry{
				Context: ctxName,
				Name:    strings.TrimSuffix(fname, ".svg"),
				Rel:     fRel,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Rel < out[j].Rel
	})
	return out, nil
}

// matchGlob matches glob patterns (* and ? match '/' as well).
func matchGlob(pat, str string) bool {
	pi, si := 0, 0
	starP, starS := -1, -1
	for si < len(str) {
		if pi < len(pat) && pat[pi] == '*' {
			starP = pi
			starS = si
			pi++
		} else if pi < len(pat) && pat[pi] == '?' {
			pi++
			si++
		} else if pi < len(pat) && pat[pi] == '[' {
			if nextP, ok := matchCharClass(pat[pi:], str[si]); ok {
				pi += nextP
				si++
			} else if starP >= 0 {
				pi = starP + 1
				starS++
				si = starS
			} else {
				return false
			}
		} else if pi < len(pat) && pat[pi] == str[si] {
			pi++
			si++
		} else if starP >= 0 {
			pi = starP + 1
			starS++
			si = starS
		} else {
			return false
		}
	}
	for pi < len(pat) && pat[pi] == '*' {
		pi++
	}
	return pi == len(pat)
}

func matchCharClass(pat string, ch byte) (int, bool) {
	i := 1
	if i >= len(pat) {
		return 0, false
	}
	negate := false
	if pat[i] == '!' {
		negate = true
		i++
	}
	if i < len(pat) && pat[i] == ']' {
		i++
	}
	matched := false
	start := 1
	if negate {
		start = 2
	}
	for j := start; j < len(pat); {
		if pat[j] == ']' && j > start {
			if negate {
				matched = !matched
			}
			return j + 1, matched
		}
		if j+2 < len(pat) && pat[j+1] == '-' && pat[j+2] != ']' {
			if pat[j] <= ch && ch <= pat[j+2] {
				matched = true
			}
			j += 3
		} else {
			if pat[j] == ch {
				matched = true
			}
			j++
		}
	}
	return 0, false
}

type dirSrcWrapFS struct {
	srcDir   string
	diskSrc  fs.FS
	fallback fs.FS
}

func (d *dirSrcWrapFS) Open(name string) (fs.File, error) {
	cleaned := path.Clean(name)
	switch {
	case cleaned == ".":
		return &virtualDir{name: ".", entries: []fs.DirEntry{
			virtualDirEntry{name: "index.theme.in"},
			virtualDirEntry{name: "src", dir: true},
		}}, nil
	case cleaned == "index.theme.in":
		if f, err := os.Open(filepath.Join(filepath.Dir(d.srcDir), "index.theme.in")); err == nil {
			return f, nil
		}
		if d.fallback != nil {
			return d.fallback.Open("index.theme.in")
		}
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	case cleaned == "src":
		return d.diskSrc.Open(".")
	case strings.HasPrefix(cleaned, "src/"):
		return d.diskSrc.Open(strings.TrimPrefix(cleaned, "src/"))
	default:
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
}

func (d *dirSrcWrapFS) ReadDir(name string) ([]fs.DirEntry, error) {
	cleaned := path.Clean(name)
	switch {
	case cleaned == ".":
		return []fs.DirEntry{
			virtualDirEntry{name: "index.theme.in"},
			virtualDirEntry{name: "src", dir: true},
		}, nil
	case cleaned == "src":
		return fs.ReadDir(d.diskSrc, ".")
	case strings.HasPrefix(cleaned, "src/"):
		return fs.ReadDir(d.diskSrc, strings.TrimPrefix(cleaned, "src/"))
	default:
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
}

func (d *dirSrcWrapFS) Stat(name string) (fs.FileInfo, error) {
	cleaned := path.Clean(name)
	switch {
	case cleaned == ".":
		return virtualFileInfo{name: ".", dir: true}, nil
	case cleaned == "index.theme.in":
		if info, err := os.Stat(filepath.Join(filepath.Dir(d.srcDir), "index.theme.in")); err == nil {
			return info, nil
		}
		if d.fallback != nil {
			return fs.Stat(d.fallback, "index.theme.in")
		}
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	case cleaned == "src":
		return fs.Stat(d.diskSrc, ".")
	case strings.HasPrefix(cleaned, "src/"):
		return fs.Stat(d.diskSrc, strings.TrimPrefix(cleaned, "src/"))
	default:
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
}

type fsSrcWrapFS struct {
	srcFS    fs.FS
	fallback fs.FS
}

func (f *fsSrcWrapFS) Open(name string) (fs.File, error) {
	cleaned := path.Clean(name)
	switch {
	case cleaned == ".":
		return &virtualDir{name: ".", entries: []fs.DirEntry{
			virtualDirEntry{name: "index.theme.in"},
			virtualDirEntry{name: "src", dir: true},
		}}, nil
	case cleaned == "index.theme.in":
		if file, err := f.srcFS.Open("index.theme.in"); err == nil {
			return file, nil
		}
		if f.fallback != nil {
			return f.fallback.Open("index.theme.in")
		}
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	case cleaned == "src":
		return f.srcFS.Open(".")
	case strings.HasPrefix(cleaned, "src/"):
		return f.srcFS.Open(strings.TrimPrefix(cleaned, "src/"))
	default:
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
}

func (f *fsSrcWrapFS) ReadDir(name string) ([]fs.DirEntry, error) {
	cleaned := path.Clean(name)
	switch {
	case cleaned == ".":
		return []fs.DirEntry{
			virtualDirEntry{name: "index.theme.in"},
			virtualDirEntry{name: "src", dir: true},
		}, nil
	case cleaned == "src":
		return fs.ReadDir(f.srcFS, ".")
	case strings.HasPrefix(cleaned, "src/"):
		return fs.ReadDir(f.srcFS, strings.TrimPrefix(cleaned, "src/"))
	default:
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
}

type virtualFileInfo struct {
	name string
	dir  bool
}

func (v virtualFileInfo) Name() string { return v.name }
func (v virtualFileInfo) Size() int64  { return 0 }
func (v virtualFileInfo) Mode() fs.FileMode {
	if v.dir {
		return fs.ModeDir | 0o755
	}
	return 0o444
}
func (v virtualFileInfo) ModTime() time.Time { return time.Time{} }
func (v virtualFileInfo) IsDir() bool        { return v.dir }
func (v virtualFileInfo) Sys() any           { return nil }

type virtualDirEntry struct {
	name string
	dir  bool
}

func (v virtualDirEntry) Name() string               { return v.name }
func (v virtualDirEntry) IsDir() bool                { return v.dir }
func (v virtualDirEntry) Type() fs.FileMode          { return virtualFileInfo(v).Mode().Type() }
func (v virtualDirEntry) Info() (fs.FileInfo, error) { return virtualFileInfo(v), nil }

type virtualDir struct {
	name    string
	entries []fs.DirEntry
	offset  int
}

func (v *virtualDir) Stat() (fs.FileInfo, error) {
	return virtualFileInfo{name: v.name, dir: true}, nil
}
func (v *virtualDir) Read([]byte) (int, error) { return 0, io.EOF }
func (v *virtualDir) Close() error             { return nil }
func (v *virtualDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		rem := v.entries[v.offset:]
		v.offset = len(v.entries)
		return rem, nil
	}
	if v.offset >= len(v.entries) {
		return nil, io.EOF
	}
	end := v.offset + n
	if end > len(v.entries) {
		end = len(v.entries)
	}
	slice := v.entries[v.offset:end]
	v.offset = end
	return slice, nil
}
