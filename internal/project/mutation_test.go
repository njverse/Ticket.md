package project

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFailedPublicationSpendsNumber(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if _, err := Init(ctx, dir, "Gap test", "TKT"); err != nil {
		t.Fatal(err)
	}
	p := Project{Path: dir}
	issues := filepath.Join(dir, ".tickets", "issues")
	if err := os.Chmod(issues, 0o500); err != nil {
		t.Skipf("cannot change write permission: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(issues, 0o700) })
	if file, err := os.CreateTemp(issues, "probe"); err == nil {
		file.Close()
		os.Remove(file.Name())
		t.Skip("test requires directory write permissions to be enforceable")
	}

	if _, err := p.Create(ctx, CreateInput{Title: "Failed write"}); err == nil {
		t.Fatal("expected ticket publication to fail")
	}
	if err := os.Chmod(issues, 0o700); err != nil {
		t.Fatal(err)
	}
	before, err := p.ConfigBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	after := bytes.Replace(before, []byte("prefix: TKT"), []byte("prefix: ABC"), 1)
	if _, err := p.ReplaceConfig(ctx, before, after); err == nil {
		t.Fatal("prefix changed after a failed allocation")
	}
	item, err := p.Create(ctx, CreateInput{Title: "Successful write"})
	if err != nil || item.ID != "TKT-2" {
		t.Fatalf("sequence was not preserved: %s %v", item.ID, err)
	}
}
