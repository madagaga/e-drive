package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"e-drive/internal/domain"
	"e-drive/internal/store/sqlite"
)

func TestRestoreDB(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.addSpace("s1", "Photos", nil)
	if err := e.store.SetSetting(ctx, "marker", "before"); err != nil {
		t.Fatal(err)
	}
	run, err := e.svc.RunDBCopy(ctx, "test")
	if err != nil || run.Result != domain.BackupOK {
		t.Fatalf("%+v %v", run, err)
	}
	if err := e.store.SetSetting(ctx, "marker", "after"); err != nil {
		t.Fatal(err)
	}

	// the server (this store) is up: refused
	if _, err := RestoreDB(ctx, e.state, run.Snapshot, SystemTarget); !errors.Is(err, ErrInUse) {
		t.Fatalf("restore while open: %v", err)
	}
	if err := e.store.Close(); err != nil {
		t.Fatal(err)
	}

	for _, bad := range [][2]string{{"nope", SystemTarget}, {run.Snapshot, "../x"}, {run.Snapshot, "missing"}} {
		if _, err := RestoreDB(ctx, e.state, bad[0], bad[1]); err == nil {
			t.Errorf("RestoreDB(%q, %q) accepted", bad[0], bad[1])
		}
	}

	replaced, err := RestoreDB(ctx, e.state, run.Snapshot, SystemTarget)
	if err != nil {
		t.Fatal(err)
	}
	if replaced != filepath.Join(e.state, "system.db"+BeforeRestoreSuffix) {
		t.Errorf("replaced = %s", replaced)
	}
	st, err := sqlite.Open(ctx, filepath.Join(e.state, "system.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	all, _ := st.ListSettings(ctx)
	if all["marker"] != "before" {
		t.Errorf("marker = %q after the restore, want the value of the copy", all["marker"])
	}
	// the replaced file is the database as it was before the restore
	if err := CheckIntegrity(ctx, replaced); err != nil {
		t.Errorf("kept file: %v", err)
	}
	// the copy itself is intact and can be restored again
	if _, err := os.Stat(filepath.Join(dbCopiesDir(e.state), run.Snapshot, "system.db")); err != nil {
		t.Error(err)
	}
	// a space database (refused while its database is open, as the server would hold it)
	if _, err := RestoreDB(ctx, e.state, run.Snapshot, "s1"); !errors.Is(err, ErrInUse) {
		t.Errorf("space restore while open: %v", err)
	}
	for _, db := range e.dbs {
		db.Close()
	}
	if _, err := RestoreDB(ctx, e.state, run.Snapshot, "s1"); err != nil {
		t.Errorf("space restore: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.state, "spaces", "s1.db"+BeforeRestoreSuffix)); err != nil {
		t.Errorf("space file not kept: %v", err)
	}
}

func TestRestoreRefusesADamagedCopy(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	run, err := e.svc.RunDBCopy(ctx, "test")
	if err != nil || run.Result != domain.BackupOK {
		t.Fatalf("%+v %v", run, err)
	}
	e.store.Close()
	cp := filepath.Join(dbCopiesDir(e.state), run.Snapshot, "system.db")
	if err := os.WriteFile(cp, []byte("this is not a database, but long enough to look like one................................"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(e.state, "system.db"))
	if _, err := RestoreDB(ctx, e.state, run.Snapshot, SystemTarget); err == nil {
		t.Fatal("a damaged copy was restored")
	}
	after, _ := os.ReadFile(filepath.Join(e.state, "system.db"))
	if string(before) != string(after) {
		t.Error("the database changed although the restore was refused")
	}
	if _, err := os.Stat(filepath.Join(e.state, "system.db"+BeforeRestoreSuffix)); err == nil {
		t.Error("a before-restore file was created")
	}
}
