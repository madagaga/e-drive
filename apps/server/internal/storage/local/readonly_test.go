package local

import (
	"context"
	"errors"
	"io/fs"
	"syscall"
	"testing"

	"e-drive/internal/domain"
)

func TestWriteErrorsMapToReadOnly(t *testing.T) {
	for name, in := range map[string]error{
		"EROFS": &fs.PathError{Op: "mkdir", Path: "x", Err: syscall.EROFS},
		"EPERM": &fs.PathError{Op: "mkdir", Path: "x", Err: fs.ErrPermission},
	} {
		if err := mapWriteErr("mkdir", "x", in); !errors.Is(err, domain.ErrReadOnly) || !errors.Is(err, domain.ErrConflict) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A refused read stays a plain error; EROFS is read-only whatever the operation.
	if err := mapErr("open", "x", fs.ErrPermission); errors.Is(err, domain.ErrReadOnly) {
		t.Errorf("a refused read is not read-only: %v", err)
	}
	if err := mapErr("open", "x", syscall.EROFS); !errors.Is(err, domain.ErrReadOnly) {
		t.Errorf("EROFS: %v", err)
	}
	if err := mapWriteErr("mkdir", "x", fs.ErrNotExist); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("not found: %v", err)
	}
}

func TestReadOnlyOfWritableDirectory(t *testing.T) {
	d, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if ro, err := d.ReadOnly(context.Background()); err != nil || ro {
		t.Fatalf("temp dir: read-only=%v, err=%v", ro, err)
	}
}
