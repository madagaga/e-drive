package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"

	"e-drive/internal/backup"
	"e-drive/internal/config"
)

const restoreUsage = `usage: edrive restore list
       edrive restore system <copy> --yes
       edrive restore space <space-id> <copy> --yes

  Restores a database from one of the nightly copies kept in <state>/backups/db
  ("list" shows them). STOP THE SERVER FIRST: the command refuses to run when
  the database is open in another process. The copy is checked with
  PRAGMA integrity_check before anything is replaced, and the file it replaces is
  kept next to it as <name>.before-restore. Without --yes nothing is changed.
  After restoring a space database, "edrive scan <space> --force" brings its index
  up to date with the files on disk.`

func runRestore(args []string) int {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid configuration:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return restoreCommand(ctx, cfg.StateDir, args, os.Stdout, os.Stderr)
}

// restoreCommand runs "edrive restore" against a state directory (it does not open the databases).
func restoreCommand(ctx context.Context, stateDir string, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	yes := fs.Bool("yes", false, "confirm the replacement of the database")
	// Flags may come after the positional arguments.
	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			fmt.Fprintln(errOut, restoreUsage)
			return 2
		}
		args = fs.Args()
		if len(args) > 0 {
			pos, args = append(pos, args[0]), args[1:]
		}
	}
	if len(pos) == 0 {
		fmt.Fprintln(errOut, restoreUsage)
		return 2
	}
	switch pos[0] {
	case "list":
		if len(pos) != 1 {
			fmt.Fprintln(errOut, restoreUsage)
			return 2
		}
		copies, err := backup.ListDBCopies(stateDir)
		if err != nil {
			fmt.Fprintln(errOut, "error:", err)
			return 1
		}
		if len(copies) == 0 {
			fmt.Fprintln(out, "no database copy found in", stateDir)
			return 0
		}
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "COPY\tTAKEN (UTC)\tSIZE\tDATABASES")
		for _, c := range copies {
			names := ""
			for i, f := range c.Files {
				if i > 0 {
					names += ", "
				}
				names += f
			}
			fmt.Fprintf(tw, "%s\t%s\t%d KiB\t%s\n", c.Name, c.At.Format("2006-01-02 15:04:05"), c.Size/1024, names)
		}
		_ = tw.Flush()
		return 0
	case "system", "space":
		target, copyName := backup.SystemTarget, ""
		switch {
		case pos[0] == "system" && len(pos) == 2:
			copyName = pos[1]
		case pos[0] == "space" && len(pos) == 3:
			target, copyName = pos[1], pos[2]
		default:
			fmt.Fprintln(errOut, restoreUsage)
			return 2
		}
		if !*yes {
			fmt.Fprintf(errOut, "WARNING: this replaces the %s database with the copy %s. Stop the server first.\n", target, copyName)
			fmt.Fprintln(errOut, "Nothing was changed: run the command again with --yes to confirm.")
			return 2
		}
		replaced, err := backup.RestoreDB(ctx, stateDir, copyName, target)
		if err != nil {
			fmt.Fprintln(errOut, "error:", err)
			return 1
		}
		fmt.Fprintf(out, "restored the %s database from %s\n", target, copyName)
		if replaced != "" {
			fmt.Fprintf(out, "the previous file was kept as %s\n", replaced)
		}
		if target != backup.SystemTarget {
			fmt.Fprintf(out, "next: edrive scan %s --force   (refreshes the index from the files on disk)\n", target)
		}
		return 0
	}
	fmt.Fprintln(errOut, restoreUsage)
	return 2
}
