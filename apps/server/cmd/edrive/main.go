// Command edrive: the single e-drive server binary.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"e-drive/internal/app"
	"e-drive/internal/config"
	"e-drive/internal/domain"
	"e-drive/internal/licenses"
)

// version is injectable: -ldflags "-X main.version=1.0.0".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "serve":
		fs := flag.NewFlagSet("serve", flag.ContinueOnError)
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		return serve()
	case "scan":
		return runScan(args[1:])
	case "spaces":
		return runCLI(func(ctx context.Context, core *app.Core) error {
			return cliSpaces(ctx, core, os.Stdout)
		})
	case "auth":
		return runAuth(args[1:])
	case "restore":
		return runRestore(args[1:])
	case "licenses":
		fmt.Print(licenses.Text())
		return 0
	case "version":
		fmt.Println(version)
		return 0
	default:
		usage()
		return 2
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: edrive <serve|scan <space>[:/path] [--recursive] [--force]|spaces|auth reset --yes|restore <list|system|space>|licenses|version>")
}

// runCLI opens the state (offline, no HTTP server) and runs fn.
func runCLI(fn func(context.Context, *app.Core) error) int {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	slog.SetDefault(log)
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		log.Error("invalid configuration", "err", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	core, err := app.Open(ctx, cfg, log)
	if err != nil {
		log.Error("cannot open state", "err", err)
		return 1
	}
	defer core.Close()
	if err := fn(ctx, core); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

const authUsage = `usage: edrive auth reset --yes

  Deletes the account, its recovery codes and every session, so that the first-run
  setup (one-time token logged by "edrive serve") can run again. Use it when the
  authenticator device is lost. It needs shell access to the server state directory;
  restart is not required, a new setup token is logged when /api/auth/me is next called.`

func runAuth(args []string) int {
	if len(args) == 0 || args[0] != "reset" {
		fmt.Fprintln(os.Stderr, authUsage)
		return 2
	}
	fs := flag.NewFlagSet("auth reset", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	yes := fs.Bool("yes", false, "confirm the deletion of the account and all sessions")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, authUsage)
		return 2
	}
	if !*yes {
		fmt.Fprintln(os.Stderr, "refusing to reset the account without --yes")
		fmt.Fprintln(os.Stderr, authUsage)
		return 2
	}
	return runCLI(func(ctx context.Context, core *app.Core) error {
		return cliAuthReset(ctx, core, os.Stdout)
	})
}

func cliAuthReset(ctx context.Context, core *app.Core, out io.Writer) error {
	if err := core.Auth.Reset(ctx); err != nil {
		return err
	}
	fmt.Fprintln(out, "account, recovery codes and sessions deleted; the setup flow is available again")
	return nil
}

const scanUsage = `usage: edrive scan <space>[:/path] [--recursive] [--force]
       edrive scan --space <id|name> [--force]

  <space> is a space id or name. Without a path (or with "/") the whole space is
  scanned recursively. With a path only that folder is scanned: its direct
  entries, or its whole subtree with --recursive.
  --force confirms a mass disappearance, a changed filesystem and an empty root.`

func runScan(args []string) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	spaceRef := fs.String("space", "", "space id or name (whole space)")
	recursive := fs.Bool("recursive", false, "scan sub-folders too")
	force := fs.Bool("force", false, "confirm a mass disappearance and clear a suspended status")
	// Flags may follow the positional target (edrive scan hd1:/Docs --recursive).
	var target string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			fmt.Fprintln(os.Stderr, scanUsage)
			return 2
		}
		args = fs.Args()
		if len(args) > 0 {
			if target != "" {
				fmt.Fprintln(os.Stderr, scanUsage)
				return 2
			}
			target, args = args[0], args[1:]
		}
	}
	if (target == "") == (*spaceRef == "") {
		fmt.Fprintln(os.Stderr, scanUsage)
		return 2
	}
	if target == "" {
		target = *spaceRef
	}
	return runCLI(func(ctx context.Context, core *app.Core) error {
		return cliScan(ctx, core, os.Stdout, target, *recursive, *force)
	})
}

// splitTarget resolves "space" or "space:/path" to a space and a folder path.
// A space whose name contains a colon is tried as a whole first.
func splitTarget(ctx context.Context, core *app.Core, target string) (domain.Space, string, error) {
	if sp, err := core.Spaces.Resolve(ctx, target); err == nil {
		return sp, "", nil
	}
	ref, p, ok := strings.Cut(target, ":")
	if !ok {
		_, err := core.Spaces.Resolve(ctx, target)
		return domain.Space{}, "", err
	}
	sp, err := core.Spaces.Resolve(ctx, ref)
	return sp, p, err
}

func cliScan(ctx context.Context, core *app.Core, out io.Writer, target string, recursive, force bool) error {
	sp, p, err := splitTarget(ctx, core, target)
	if err != nil {
		return err
	}
	if strings.Trim(p, "/") == "" { // the whole space is always scanned recursively
		p, recursive = "", true
	}
	stats, err := core.Spaces.ScanPath(ctx, sp.ID, domain.ScanRequest{Path: p, Recursive: recursive, Force: force})
	if err != nil {
		return err
	}
	scope := "/" + strings.Trim(p, "/")
	if recursive {
		scope += " (recursive)"
	}
	fmt.Fprintf(out, "scanned %s (%s) %s: added=%d updated=%d removed=%d missing=%d moved=%d unchanged=%d pending=%d duration=%s\n",
		sp.Name, sp.ID, scope, stats.Added, stats.Updated, stats.Removed, stats.Missing, stats.Moved, stats.Unchanged, stats.Pending,
		stats.Duration.Round(time.Millisecond))
	return nil
}

func cliSpaces(ctx context.Context, core *app.Core, out io.Writer) error {
	spaces, err := core.Spaces.List(ctx)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tSTATUS\tLAST SCAN\tROOT")
	for _, s := range spaces {
		last := "never"
		if s.LastScanAt != nil {
			last = s.LastScanAt.Local().Format(time.RFC3339)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", s.ID, s.Name, s.Status, last, s.Root)
	}
	return tw.Flush()
}

func serve() int {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	slog.SetDefault(log)

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		log.Error("invalid configuration", "err", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Serve(ctx, cfg, version, log); err != nil {
		log.Error("server failed", "err", err)
		return 1
	}
	return 0
}
