// Package store confines ticket file I/O to a project and serializes access.
package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	Directory = ".tickets"
	Issues    = "issues"
	Config    = "config.yaml"
	Sequence  = "sequence"

	lockName   = ".lock"
	TempPrefix = ".ticket-tmp-"
	MaxFile    = 8 << 20
)

var (
	ErrBusy   = errors.New("project storage is busy")
	ErrUnsafe = errors.New("unsafe project path")
)

type Store struct {
	root *os.Root
}

func Open(projectPath string) (*Store, error) {
	project, err := os.OpenRoot(projectPath)
	if err != nil {
		return nil, err
	}
	defer project.Close()
	info, err := directoryInfo(project, Directory)
	if err != nil {
		return nil, err
	}
	root, err := project.OpenRoot(Directory)
	if err != nil {
		return nil, err
	}
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		root.Close()
		return nil, fmt.Errorf("%w: %s changed while opening", ErrUnsafe, Directory)
	}
	return &Store{root: root}, nil
}

func (s *Store) Close() error { return s.root.Close() }

func (s *Store) MakeIssues() error { return s.root.Mkdir(Issues, 0o700) }

func (s *Store) Entries(dir string) ([]fs.DirEntry, error) {
	if dir != "." && dir != Issues {
		return nil, ErrUnsafe
	}
	if _, err := directoryInfo(s.root, dir); err != nil {
		return nil, err
	}
	return fs.ReadDir(s.root.FS(), dir)
}

func (s *Store) Read(name string) ([]byte, error) {
	if err := s.checkName(name); err != nil {
		return nil, err
	}
	before, err := regularInfo(s.root, name)
	if err != nil {
		return nil, err
	}
	file, err := s.root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(before, opened) {
		return nil, fmt.Errorf("%w: %s changed while opening", ErrUnsafe, name)
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxFile+1))
	if len(data) > MaxFile {
		return nil, fmt.Errorf("%s exceeds the %d-byte limit", name, MaxFile)
	}
	return data, err
}

func (s *Store) Publish(name string, data []byte, replace bool) error {
	if len(data) > MaxFile {
		return fmt.Errorf("%s exceeds the %d-byte limit", name, MaxFile)
	}
	if err := s.checkName(name); err != nil {
		return err
	}
	info, err := regularInfo(s.root, name)
	if replace && err != nil {
		return err
	}
	if !replace && !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("%s: %w", name, fs.ErrExist)
	}
	mode := fs.FileMode(0o600)
	if info != nil {
		mode = info.Mode().Perm()
	}

	dir := filepath.Dir(name)
	temp := filepath.Join(dir, TempPrefix+rand.Text())
	file, err := s.root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer s.root.Remove(temp)
	writeErr := writeAndSync(file, data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}

	if replace {
		if _, err := regularInfo(s.root, name); err != nil {
			return err
		}
		if err := s.root.Rename(temp, name); err != nil {
			return err
		}
	} else {
		if err := s.root.Link(temp, name); err != nil {
			return err
		}
		if err := s.root.Remove(temp); err != nil {
			return fmt.Errorf("%s published, but temporary link cleanup failed: %w", name, err)
		}
	}
	if err := syncDirectory(s.root, dir); err != nil {
		return fmt.Errorf("%s published, but directory sync failed: %w", name, err)
	}
	return nil
}

func writeAndSync(file *os.File, data []byte) error {
	if _, err := file.Write(data); err != nil {
		return err
	}
	return file.Sync()
}

func (s *Store) checkName(name string) error {
	if !filepath.IsLocal(name) || filepath.Clean(name) != name {
		return ErrUnsafe
	}
	dir := filepath.Dir(name)
	switch dir {
	case ".":
		return nil
	case Issues:
		_, err := directoryInfo(s.root, Issues)
		return err
	default:
		return ErrUnsafe
	}
}

func regularInfo(root *os.Root, name string) (fs.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || isReparsePoint(info) {
		return nil, fmt.Errorf("%w: %s must be a regular file", ErrUnsafe, name)
	}
	return info, nil
}

func directoryInfo(root *os.Root, name string) (fs.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || isReparsePoint(info) {
		return nil, fmt.Errorf("%w: %s must be a directory", ErrUnsafe, name)
	}
	return info, nil
}

func (s *Store) Lock(ctx context.Context, exclusive bool) (func(), error) {
	file, err := s.openLock()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			file.Close()
			return nil, fmt.Errorf("%w: %v", ErrBusy, err)
		}
		acquired, err := tryLock(file, exclusive)
		if err != nil {
			file.Close()
			return nil, err
		}
		if acquired {
			return func() {
				unlock(file)
				file.Close()
			}, nil
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

func (s *Store) openLock() (*os.File, error) {
	info, err := regularInfo(s.root, lockName)
	if errors.Is(err, fs.ErrNotExist) {
		file, createErr := s.root.OpenFile(lockName, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if !errors.Is(createErr, fs.ErrExist) {
			return file, createErr
		}
		info, err = regularInfo(s.root, lockName)
	}
	if err != nil {
		return nil, err
	}
	file, err := s.root.OpenFile(lockName, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		file.Close()
		return nil, fmt.Errorf("%w: lock file changed while opening", ErrUnsafe)
	}
	return file, nil
}

func IsTemporary(name string) bool { return strings.HasPrefix(name, TempPrefix) }
