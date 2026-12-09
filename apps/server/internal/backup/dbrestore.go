package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// SystemTarget names the system database in RestoreDB.
const SystemTarget = "system"

// BeforeRestoreSuffix is appended to the file a restore replaced.
const BeforeRestoreSuffix = ".before-restore"

// ErrInUse matches domain.ErrConflict: another process (the server) has the database open.
var ErrInUse = fmt.Errorf("the database is open in another process, stop the server first: %w", domain.ErrConflict)

// CheckIntegrity runs PRAGMA integrity_check on a database file.
func CheckIntegrity(ctx context.Context, file string) error {
	q := url.Values{}
	q.Add("_pragma", "query_only(1)")
	db, err := sql.Open("sqlite", file+"?"+q.Encode())
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.QueryContext(ctx, `PRAGMA integrity_check`)
	if err != nil {
		return fmt.Errorf("integrity check: %w", err)
	}
	defer rows.Close()
	var problems []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return err
		}
		if line != "ok" {
			problems = append(problems, line)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("integrity check: %w", err)
	}
	if len(problems) > 0 {
		return fmt.Errorf("the copy is damaged: %s", joinMax(problems, 3))
	}
	return nil
}

// InUse reports whether another process has the database open. It tries to open it with an exclusive lock,
// which a server holding the database (WAL mode) prevents; on success it also folds the write-ahead log into
// the file so that nothing is left behind when the file is replaced.
func InUse(ctx context.Context, file string) (bool, error) {
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(500)")
	q.Add("_pragma", "locking_mode(exclusive)")
	db, err := sql.Open("sqlite", file+"?"+q.Encode())
	if err != nil {
		return false, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master`).Scan(&n); err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "locked") || strings.Contains(msg, "busy") {
			return true, nil
		}
		return false, nil // unreadable or damaged: that is what a restore is for
	}
	if _, err := db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "locked") || strings.Contains(msg, "busy") {
			return true, nil
		}
	}
	return false, nil
}

// RestoreDB replaces the system database (target SystemTarget) or the database of a space (target = space id)
// of stateDir with the one of the copy named copyName. The server must be stopped. The copy is checked first; the
// file it replaces is kept as <name>.before-restore. It returns the path of the file that was replaced ("" when
// there was none).
func RestoreDB(ctx context.Context, stateDir, copyName, target string) (replaced string, err error) {
	if _, err := time.Parse(DBCopyLayout, copyName); err != nil {
		return "", invalid("%q is not the name of a copy (run \"edrive restore list\")", copyName)
	}
	file, dst := "system.db", filepath.Join(stateDir, "system.db")
	if target != SystemTarget {
		if err := ValidateID(target); err != nil {
			return "", err
		}
		file, dst = target+".db", filepath.Join(stateDir, "spaces", target+".db")
	}
	src := filepath.Join(dbCopiesDir(stateDir), copyName, file)
	if _, err := os.Stat(src); err != nil {
		return "", fmt.Errorf("the copy %s has no %s: %w", copyName, file, domain.ErrNotFound)
	}
	if err := CheckIntegrity(ctx, src); err != nil {
		return "", err
	}
	if busy, err := InUse(ctx, dst); err != nil {
		return "", err
	} else if busy {
		return "", ErrInUse
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return "", err
	}
	staging := dst + ".restoring"
	if err := copyFileSync(src, staging); err != nil {
		_ = os.Remove(staging)
		return "", fmt.Errorf("copy the database: %w", err)
	}
	if _, err := os.Stat(dst); err == nil {
		replaced = dst + BeforeRestoreSuffix
		_ = os.Remove(replaced)
		if err := os.Rename(dst, replaced); err != nil {
			_ = os.Remove(staging)
			return "", fmt.Errorf("keep the current database: %w", err)
		}
	}
	_ = os.Remove(dst + "-wal")
	_ = os.Remove(dst + "-shm")
	if err := os.Rename(staging, dst); err != nil {
		if replaced != "" { // put the old file back
			_ = os.Rename(replaced, dst)
		}
		return "", fmt.Errorf("install the restored database: %w", err)
	}
	return replaced, nil
}

func copyFileSync(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
