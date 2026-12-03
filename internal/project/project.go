// Package project implements ticket operations independently of the CLI.
package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/njverse/Ticket.md/internal/config"
	"github.com/njverse/Ticket.md/internal/store"
)

type Error struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details"`
}

func (e *Error) Error() string { return e.Message }

func Failure(code, message string, details map[string]any) *Error {
	if details == nil {
		details = map[string]any{}
	}
	return &Error{Code: code, Message: message, Details: details}
}

func FromError(err error) *Error {
	var failure *Error
	if errors.As(err, &failure) {
		return failure
	}
	switch {
	case errors.Is(err, store.ErrBusy):
		return Failure("PROJECT_BUSY", err.Error(), nil)
	case errors.Is(err, store.ErrUnsafe):
		return Failure("PROJECT_INVALID", err.Error(), nil)
	default:
		return Failure("IO_ERROR", err.Error(), nil)
	}
}

type Project struct {
	Path string
}

type InitResult struct {
	ProjectPath string `json:"project_path"`
	Name        string `json:"name"`
	Prefix      string `json:"prefix"`
}

func Discover(explicit string) (Project, error) {
	path, err := resolvedDirectory(explicit)
	if err != nil {
		return Project{}, err
	}
	for {
		_, err := os.Lstat(filepath.Join(path, store.Directory))
		if err == nil {
			return Project{Path: path}, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return Project{}, err
		}
		parent := filepath.Dir(path)
		if explicit != "" || parent == path {
			return Project{}, Failure("PROJECT_NOT_FOUND", "no .tickets project found", map[string]any{"path": path})
		}
		path = parent
	}
}

func resolvedDirectory(path string) (string, error) {
	if path == "" {
		path = "."
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return "", Failure("PROJECT_NOT_FOUND", "project directory does not exist", map[string]any{"path": absolute})
	}
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", Failure("PROJECT_NOT_FOUND", "project path must refer to a directory", map[string]any{"path": absolute})
	}
	return resolved, nil
}

func Init(ctx context.Context, path, name, prefix string) (InitResult, error) {
	root, err := resolvedDirectory(path)
	if err != nil {
		return InitResult{}, err
	}
	if name == "" {
		name = filepath.Base(root)
	}
	if strings.TrimSpace(name) == "" {
		return InitResult{}, Failure("INVALID_ARGUMENT", "project name cannot be blank", nil)
	}
	data, err := config.Starter(name, prefix)
	if err != nil {
		return InitResult{}, Failure("INVALID_ARGUMENT", err.Error(), nil)
	}
	path = filepath.Join(root, store.Directory)
	if err := os.Mkdir(path, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return InitResult{}, Failure("PROJECT_EXISTS", ".tickets already exists; inspect it before initializing", nil)
		}
		return InitResult{}, err
	}
	project := Project{Path: root}
	err = project.withStore(ctx, true, func(s *store.Store) error {
		if err := s.MakeIssues(); err != nil {
			return err
		}
		ignore := []byte("/.lock\n/.ticket-tmp-*\n/issues/.ticket-tmp-*\n")
		if err := s.Publish(".gitignore", ignore, false); err != nil {
			return err
		}
		if err := s.Publish(store.Sequence, []byte("0\n"), false); err != nil {
			return err
		}
		return s.Publish(store.Config, data, false)
	})
	if err != nil {
		return InitResult{}, fmt.Errorf("initialization interrupted at %s: %w", path, err)
	}
	return InitResult{ProjectPath: root, Name: name, Prefix: strings.ToUpper(prefix)}, nil
}

func (p Project) withStore(ctx context.Context, write bool, run func(*store.Store) error) error {
	s, err := store.Open(p.Path)
	if err != nil {
		return err
	}
	defer s.Close()
	release, err := s.Lock(ctx, write)
	if err != nil {
		return err
	}
	defer release()
	return run(s)
}

func (p Project) Config(ctx context.Context) (config.Config, error) {
	var cfg config.Config
	err := p.withStore(ctx, false, func(s *store.Store) error {
		data, err := s.Read(store.Config)
		if err != nil {
			return Failure("CONFIG_INVALID", err.Error(), nil)
		}
		cfg, err = config.Parse(data)
		if err != nil {
			return Failure("CONFIG_INVALID", err.Error(), nil)
		}
		return nil
	})
	return cfg, err
}
