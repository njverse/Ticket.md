package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/njverse/Ticket.md/internal/store"
)

type invocation struct {
	code        int
	out, stderr string
}

func invoke(input string, args ...string) invocation {
	var out, stderr bytes.Buffer
	code := Run(context.Background(), args, strings.NewReader(input), &out, &stderr, "test")
	return invocation{code: code, out: out.String(), stderr: stderr.String()}
}

func runOK(t *testing.T, dir, input string, args ...string) string {
	t.Helper()
	result := invoke(input, append([]string{"--project", dir, "--format", "json"}, args...)...)
	if result.code != 0 || result.stderr != "" || !json.Valid([]byte(result.out)) {
		t.Fatalf("%v: exit %d stdout %s stderr %s", args, result.code, result.out, result.stderr)
	}
	return result.out
}

func expectFailure(t *testing.T, result invocation, exit int, code string) {
	t.Helper()
	var payload struct {
		Error struct{ Code string }
	}
	if result.code != exit || result.out != "" ||
		json.Unmarshal([]byte(result.stderr), &payload) != nil || payload.Error.Code != code {
		t.Fatalf("expected %d/%s, got %+v", exit, code, result)
	}
}

func TestTicketHandoff(t *testing.T) {
	dir := t.TempDir()
	runOK(t, dir, "", "init", "--prefix", "dev")
	runOK(t, dir, "", "create", "Prep work")
	runOK(t, dir, "Fulltext content\n", "create", "Feature", "--type", "feature", "--description-stdin", "--priority", "high")
	runOK(t, dir, "", "dependency", "add", "dev-2", "1")
	expectFailure(t, invoke("", "--project", dir, "dependency", "add", "1", "2", "--format", "json"), 4, "DEPENDENCY_CYCLE")
	expectFailure(t, invoke("", "--project", dir, "move", "dev-2", "review", "--format", "json"), 4, "INVALID_TRANSITION")
	runOK(t, dir, "", "move", "2", "todo")
	if out := runOK(t, dir, "", "next"); !strings.Contains(out, `"id":"DEV-1"`) {
		t.Fatal(out)
	}
	runOK(t, dir, "", "move", "1", "in_progress")
	runOK(t, dir, "", "move", "1", "done")
	if out := runOK(t, dir, "", "next"); !strings.Contains(out, `"id":"DEV-2"`) {
		t.Fatal(out)
	}
	runOK(t, dir, "Plan the work\nVerify results\n", "content", "set", "2", "implementation-plan", "--stdin")
	runOK(t, dir, "Passed\n", "content", "append", "2", "test-results", "--stdin")
	if out := runOK(t, dir, "", "show", "dev-2"); !strings.Contains(out, "Plan the work") || !strings.Contains(out, "Passed") {
		t.Fatal(out)
	}
	if out := runOK(t, dir, "", "search", "fulltext", "--status", "todo", "--ready"); strings.Contains(out, `"body"`) || !strings.Contains(out, `"id":"DEV-2"`) {
		t.Fatal(out)
	}
	runOK(t, dir, "", "move", "1", "todo")
	runOK(t, dir, "", "move", "1", "cancelled")
	if out := runOK(t, dir, "", "next"); strings.TrimSpace(out) != "null" {
		t.Fatal(out)
	}
	expectFailure(t, invoke("", "--project", dir, "update", "1", "--type", "task", "--status", "todo", "--format", "json"), 2, "INVALID_ARGUMENT")
	runOK(t, dir, "", "validate")
	expectFailure(t, invoke("", "--format", "json", "unknown"), 2, "INVALID_ARGUMENT")
}

func TestHelpAndCompletion(t *testing.T) {
	if result := invoke(""); result.code != 0 || !strings.Contains(result.out, "Available Commands") {
		t.Fatalf("help: %+v", result)
	}
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		result := invoke("", "completion", shell)
		if result.code != 0 || len(result.out) < 100 || result.stderr != "" {
			t.Fatalf("%s: %+v", shell, result)
		}
	}
}

func TestConcurrentCLI(t *testing.T) {
	dir := t.TempDir()
	runOK(t, dir, "", "init")
	const count = 12
	start := make(chan struct{})
	results := make(chan string, count)
	for i := range count {
		go func() {
			<-start
			result := helperCommand(t, "cli", "--project", dir, "--format", "json", "create", fmt.Sprintf("Task %d", i))
			data, err := result.CombinedOutput()
			if err != nil {
				results <- fmt.Sprintf("%v: %s", err, data)
				return
			}
			var payload struct{ ID string }
			if err := json.Unmarshal(data, &payload); err != nil {
				results <- fmt.Sprintf("%v: %s", err, data)
				return
			}
			results <- payload.ID
		}()
	}
	close(start)
	ids := make(map[string]bool)
	for range count {
		id := <-results
		ids[id] = true
	}
	for i := 1; i <= count; i++ {
		if !ids[fmt.Sprintf("TKT-%d", i)] {
			t.Fatalf("expected all allocated IDs, got %v", ids)
		}
	}
	first := helperCommand(t, "cli", "--project", dir, "update", "1", "--title", "Changed concurrently")
	second := helperCommand(t, "cli", "--project", dir, "update", "1", "--priority", "urgent")
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	if err := second.Start(); err != nil {
		t.Fatal(err)
	}
	if err := first.Wait(); err != nil {
		t.Fatal(err)
	}
	if err := second.Wait(); err != nil {
		t.Fatal(err)
	}
	runOK(t, dir, "", "validate")
	if out := runOK(t, dir, "", "show", "1"); !strings.Contains(out, "Changed concurrently") || !strings.Contains(out, `"priority":"urgent"`) {
		t.Fatal(out)
	}
}

func TestLockReleasedAfterProcessExit(t *testing.T) {
	dir := t.TempDir()
	runOK(t, dir, "", "init")
	holder := helperCommand(t, "lock", dir)
	output, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	done := false
	defer func() {
		if !done {
			_ = holder.Process.Kill()
			_ = holder.Wait()
		}
	}()
	acquired := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(output)
		scanner.Scan()
		acquired <- scanner.Text()
	}()
	select {
	case line := <-acquired:
		if line != "locked" {
			t.Fatalf("lock holder exited early: %q", line)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("lock holder did not start")
	}
	if err := holder.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = holder.Wait()
	done = true
	runOK(t, dir, "", "create", "After lock holder exited")
}

func TestDiscoveryAndEditor(t *testing.T) {
	dir := t.TempDir()
	runOK(t, dir, "", "init")
	runOK(t, dir, "", "create", "Edit me")
	child := filepath.Join(dir, "src")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	nested := helperCommand(t, "cli", "show", "1", "--format", "json")
	nested.Dir = child
	if data, err := nested.CombinedOutput(); err != nil || !bytes.Contains(data, []byte("Edit me")) {
		t.Fatalf("discovery: %s %v", data, err)
	}
	expectFailure(t, invoke("", "--project", child, "show", "1", "--format", "json"), 3, "PROJECT_NOT_FOUND")

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	editArgs := []string{"--editor", executable, "--editor-arg=-test.run=^TestCLIHelper$",
		"--editor-arg=--", "--editor-arg=edit"}
	editCommand := append([]string{"--project", dir, "edit", "1", "--format", "json"}, editArgs...)
	t.Setenv("TICKET_CLI_TEST_HELPER", "yes")
	if result := invoke("", editCommand...); result.code != 0 || !strings.Contains(result.out, "Edited description") {
		t.Fatalf("editor: %+v", result)
	}

	configArgs := []string{"--editor", executable, "--editor-arg=-test.run=^TestCLIHelper$",
		"--editor-arg=--", "--editor-arg=config"}
	runOK(t, dir, "", append([]string{"config", "edit"}, configArgs...)...)
	if out := runOK(t, dir, "", "config", "show"); !strings.Contains(out, "Renamed Task") {
		t.Fatal(out)
	}

	original := filepath.Join(dir, ".tickets", "issues", "TKT-1.md")
	conflictArgs := append(slices.Clone(editCommand), "--editor-arg=unused")
	conflictArgs[len(conflictArgs)-2] = "--editor-arg=conflict"
	conflictArgs[len(conflictArgs)-1] = "--editor-arg=" + original
	result := invoke("", conflictArgs...)
	expectFailure(t, result, 5, "EDIT_CONFLICT")
	var failure struct {
		Error struct{ Details map[string]string }
	}
	if err := json.Unmarshal([]byte(result.stderr), &failure); err != nil {
		t.Fatal(err)
	}
	recovery := failure.Error.Details["recovery_path"]
	if recovery == "" {
		t.Fatal("missing editor recovery path")
	}
	if data, err := os.ReadFile(recovery); err != nil || !bytes.Contains(data, []byte("Recovered text")) {
		t.Fatalf("recovery: %s %v", data, err)
	}
	t.Cleanup(func() { os.RemoveAll(filepath.Dir(recovery)) })
}

func TestValidationAndUnsafeStorage(t *testing.T) {
	dir := t.TempDir()
	runOK(t, dir, "", "init")
	runOK(t, dir, "", "create", "Task")
	store := filepath.Join(dir, ".tickets")
	if err := os.WriteFile(filepath.Join(store, "sequence"), []byte("0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result := invoke("", "--project", dir, "validate", "--format", "json")
	if result.code != 4 || !strings.Contains(result.out, "SEQUENCE_INVALID") || result.stderr != "" {
		t.Fatalf("validation: %+v", result)
	}
	expectFailure(t, invoke("", "--project", dir, "create", "Second", "--format", "json"), 4, "SEQUENCE_INVALID")
	if err := os.WriteFile(filepath.Join(store, "sequence"), []byte("TKT 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store, "issues", "TKT-1.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "issues", "duplicate.md"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	result = invoke("", "--project", dir, "validate", "--format", "json")
	if result.code != 4 || !strings.Contains(result.out, "DUPLICATE_ID") {
		t.Fatalf("duplicate: %+v", result)
	}
}

func TestSymlinkStorage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symbolic links may require elevated privileges")
	}
	dir := t.TempDir()
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(dir, ".tickets")); err != nil {
		t.Fatal(err)
	}
	expectFailure(t, invoke("", "--project", dir, "list", "--format", "json"), 4, "PROJECT_INVALID")
}

func helperCommand(t *testing.T, mode string, args ...string) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable, append([]string{"-test.run=^TestCLIHelper$", "--", mode}, args...)...)
	cmd.Env = append(os.Environ(), "TICKET_CLI_TEST_HELPER=yes")
	return cmd
}

func TestCLIHelper(t *testing.T) {
	if os.Getenv("TICKET_CLI_TEST_HELPER") != "yes" {
		return
	}
	separator := slices.Index(os.Args, "--")
	if separator < 0 || separator+1 >= len(os.Args) {
		t.Fatal("missing helper mode")
	}
	args := os.Args[separator+1:]
	switch args[0] {
	case "cli":
		os.Exit(Run(context.Background(), args[1:], os.Stdin, os.Stdout, os.Stderr, "test"))
	case "lock":
		s, err := store.Open(args[1])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Lock(context.Background(), true); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stdout, "locked")
		time.Sleep(time.Minute)
	case "edit":
		if err := os.WriteFile(args[1], []byte("## Description\n\nEdited description\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	case "config":
		data, err := os.ReadFile(args[1])
		if err != nil {
			t.Fatal(err)
		}
		data = bytes.Replace(data, []byte("name: Task"), []byte("name: Renamed Task"), 1)
		if err := os.WriteFile(args[1], data, 0o600); err != nil {
			t.Fatal(err)
		}
	case "conflict":
		file, err := os.OpenFile(args[1], os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, writeErr := file.WriteString("\nExternal change.\n")
		if err := file.Close(); err != nil || writeErr != nil {
			t.Fatalf("external change: %v %v", writeErr, err)
		}
		if err := os.WriteFile(args[2], []byte("Recovered text\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("unknown helper mode %s", args[0])
	}
	os.Exit(0)
}
