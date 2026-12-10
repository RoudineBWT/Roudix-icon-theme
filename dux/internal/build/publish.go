package build

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/duxlabs-dev/dux-icons/internal/color"
	"github.com/duxlabs-dev/dux-icons/internal/xdg"
)

func isEqualOrInside(child, root string) bool {
	if child == root {
		return true
	}
	rel, err := filepath.Rel(root, child)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// CheckOutDir validates that out can safely be written or atomically replaced.
func CheckOutDir(out, rootDir string) error {
	if info, err := os.Lstat(out); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return color.NewBuildError("refusing --out %s: it is a symlink", out)
	}
	resolved := xdg.RealPath(out)
	if rootDir != "" {
		rootResolved := xdg.RealPath(rootDir)
		if rootResolved != "" && isEqualOrInside(resolved, rootResolved) {
			return color.NewBuildError("refusing --out %s: it is inside the checkout %s", out, rootDir)
		}
	}
	if filepath.Dir(resolved) == resolved {
		return color.NewBuildError("refusing --out %s", out)
	}
	info, err := os.Lstat(out)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return color.NewBuildError("refusing --out %s: %v", out, err)
	}
	if !info.IsDir() {
		return color.NewBuildError("refusing --out %s: it exists and is not a directory", out)
	}
	markerPath := filepath.Join(out, xdg.Marker)
	if minfo, merr := os.Lstat(markerPath); merr == nil && minfo.Mode().IsRegular() {
		return nil
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		return color.NewBuildError("refusing --out %s: %v", out, err)
	}
	if len(entries) > 0 {
		return color.NewBuildError("refusing --out %s: it holds files that %s did not build (no %s marker)", out, Product, xdg.Marker)
	}
	return nil
}

func writePermFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o666)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Publish atomically writes theme and index.theme to out (using Linux renameat2 RENAME_EXCHANGE when available).
func Publish(out, rootDir string, theme *Theme, index string) error {
	if err := CheckOutDir(out, rootDir); err != nil {
		return err
	}
	parent := filepath.Dir(out)
	if err := os.MkdirAll(parent, 0o777); err != nil {
		return color.NewBuildError("cannot write to %s: %v", parent, err)
	}
	tmp, err := os.MkdirTemp(parent, "."+filepath.Base(out)+".tmp-")
	if err != nil {
		return color.NewBuildError("cannot write to %s: %v", parent, err)
	}
	defer func() {
		if _, err := os.Lstat(tmp); err == nil {
			_ = os.RemoveAll(tmp)
		}
	}()

	// Match the process umask without mutating global umask under -race.
	probe := filepath.Join(tmp, ".umask-probe")
	if perr := os.Mkdir(probe, 0o777); perr == nil {
		if st, serr := os.Stat(probe); serr == nil {
			_ = os.Chmod(tmp, st.Mode().Perm())
		}
		_ = os.Remove(probe)
	}

	made := map[string]bool{tmp: true}
	ensureDir := func(dir string) error {
		if made[dir] {
			return nil
		}
		if err := os.MkdirAll(dir, 0o777); err != nil {
			return err
		}
		made[dir] = true
		return nil
	}

	fileKeys := make([]string, 0, len(theme.Files))
	for rel := range theme.Files {
		fileKeys = append(fileKeys, rel)
	}
	sort.Strings(fileKeys)
	for _, rel := range fileKeys {
		dst := filepath.Join(tmp, filepath.FromSlash(rel))
		if err := ensureDir(filepath.Dir(dst)); err != nil {
			return color.NewBuildError("cannot publish to %s: %v", out, err)
		}
		if err := writePermFile(dst, theme.Files[rel]); err != nil {
			return color.NewBuildError("cannot publish to %s: %v", out, err)
		}
	}

	linkKeys := make([]string, 0, len(theme.Links))
	for rel := range theme.Links {
		linkKeys = append(linkKeys, rel)
	}
	sort.Strings(linkKeys)
	for _, rel := range linkKeys {
		dst := filepath.Join(tmp, filepath.FromSlash(rel))
		if err := ensureDir(filepath.Dir(dst)); err != nil {
			return color.NewBuildError("cannot publish to %s: %v", out, err)
		}
		if err := os.Symlink(theme.Links[rel], dst); err != nil {
			return color.NewBuildError("cannot publish to %s: %v", out, err)
		}
	}

	if err := writePermFile(filepath.Join(tmp, xdg.Marker), []byte(MarkerText)); err != nil {
		return color.NewBuildError("cannot publish to %s: %v", out, err)
	}
	if err := writePermFile(filepath.Join(tmp, "index.theme"), []byte(index)); err != nil {
		return color.NewBuildError("cannot publish to %s: %v", out, err)
	}

	if err := CheckOutDir(out, rootDir); err != nil {
		return err
	}
	if _, err := os.Lstat(out); errors.Is(err, os.ErrNotExist) {
		if err := os.Rename(tmp, out); err != nil {
			return color.NewBuildError("cannot publish to %s: %v", out, err)
		}
		return nil
	}
	if exchangePaths(tmp, out) {
		return nil
	}
	old, err := os.MkdirTemp(parent, "."+filepath.Base(out)+".old-")
	if err != nil {
		return color.NewBuildError("cannot publish to %s: %v", out, err)
	}
	_ = os.Remove(old)
	if err := os.Rename(out, old); err != nil {
		return color.NewBuildError("cannot publish to %s: %v", out, err)
	}
	if err := os.Rename(tmp, out); err != nil {
		_ = os.Rename(old, out)
		return color.NewBuildError("cannot publish to %s: %v", out, err)
	}
	_ = os.RemoveAll(old)
	return nil
}
