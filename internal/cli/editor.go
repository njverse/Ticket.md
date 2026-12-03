package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/njverse/Ticket.md/internal/project"
)

func (a *app) editCommand(configuration bool) *cobra.Command {
	var executable string
	var editorArgs []string
	use, help, count := "edit ID", "Edit a ticket's Markdown body", 1
	if configuration {
		use, help, count = "edit", "Edit and validate the project configuration", 0
	}
	cmd := command(use, help, count, func(cmd *cobra.Command, args []string) error {
		p, err := project.Discover(a.path)
		if err != nil {
			return err
		}
		if configuration {
			before, err := p.ConfigBytes(cmd.Context())
			if err != nil {
				return err
			}
			return a.edit(cmd, executable, editorArgs, "config.yaml", before, func(text string) (any, error) {
				return p.ReplaceConfig(cmd.Context(), before, []byte(text))
			})
		}
		snapshot, err := p.Read(cmd.Context())
		if err != nil {
			return err
		}
		detail, err := snapshot.Show(args[0])
		if err != nil {
			return err
		}
		return a.edit(cmd, executable, editorArgs, detail.ID+".md", []byte(detail.Body), func(text string) (any, error) {
			return p.ReplaceBody(cmd.Context(), detail.ID, []byte(detail.Markdown), text)
		})
	})
	cmd.Flags().StringVar(&executable, "editor", "", "Editor executable or path (defaults to VISUAL or EDITOR)")
	cmd.Flags().StringArrayVar(&editorArgs, "editor-arg", nil, "Pass a literal argument to the editor (repeatable)")
	return cmd
}

func (a *app) edit(cmd *cobra.Command, executable string, args []string, name string, original []byte, save func(string) (any, error)) error {
	dir, err := os.MkdirTemp("", "ticket-edit-")
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(dir)
		}
	}()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		return err
	}
	if err := runEditor(cmd, executable, args, path); err != nil {
		keep = true
		return withRecovery(project.Failure("EDITOR_FAILED", err.Error(), nil), path)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		keep = true
		return withRecovery(project.Failure("EDITOR_FAILED", "editor output must be a regular file", nil), path)
	}
	file, err := os.Open(path)
	if err != nil {
		keep = true
		return withRecovery(err, path)
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		_ = file.Close()
		keep = true
		return withRecovery(project.Failure("EDITOR_FAILED", "editor output changed while opening", nil), path)
	}
	text, err := readText(file)
	closeErr := file.Close()
	if err := errors.Join(err, closeErr); err != nil {
		keep = true
		return withRecovery(err, path)
	}
	result, err := save(text)
	if err != nil {
		keep = true
		return withRecovery(err, path)
	}
	return a.result(cmd, result, nil)
}

func runEditor(cmd *cobra.Command, executable string, args []string, path string) error {
	if executable == "" {
		executable = os.Getenv("VISUAL")
	}
	if executable == "" {
		executable = os.Getenv("EDITOR")
	}
	if executable == "" {
		executable = "vi"
		if runtime.GOOS == "windows" {
			executable = "notepad.exe"
		}
	}
	editor := exec.CommandContext(cmd.Context(), executable, append(args, path)...)
	editor.Stdin = cmd.InOrStdin()
	editor.Stdout = cmd.ErrOrStderr()
	editor.Stderr = cmd.ErrOrStderr()
	if err := editor.Run(); err != nil {
		return fmt.Errorf("run editor %q: %w", executable, err)
	}
	return cmd.Context().Err()
}

func withRecovery(err error, path string) error {
	failure := project.FromError(err)
	failure.Details["recovery_path"] = path
	failure.Message += "; the edited copy is at " + path
	return failure
}
