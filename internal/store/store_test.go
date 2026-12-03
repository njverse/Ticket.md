package store

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLockAndPublication(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, Directory), 0o700); err != nil {
		t.Fatal(err)
	}
	first, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	release, err := first.Lock(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Millisecond)
	defer cancel()
	if other, err := second.Lock(ctx, false); !errors.Is(err, ErrBusy) {
		if other != nil {
			other()
		}
		t.Fatalf("reader acquired exclusive lock: %v", err)
	}
	if err := first.Publish(Sequence, []byte("0\n"), false); err != nil {
		t.Fatal(err)
	}
	if err := first.Publish(Sequence, []byte("corrupt"), false); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("expected no-clobber error, got %v", err)
	}
	if got, err := first.Read(Sequence); err != nil || !bytes.Equal(got, []byte("0\n")) {
		t.Fatalf("original changed: %q %v", got, err)
	}
	if err := first.Publish(Sequence, []byte("TKT 1\n"), true); err != nil {
		t.Fatal(err)
	}
	release()

	readerOne, err := first.Lock(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer readerOne()
	readerTwo, err := second.Lock(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer readerTwo()
	if got, err := second.Read(Sequence); err != nil || !bytes.Equal(got, []byte("TKT 1\n")) {
		t.Fatalf("replacement missing: %q %v", got, err)
	}
}
