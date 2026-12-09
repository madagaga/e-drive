package backup

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func TestSnapshotNames(t *testing.T) {
	at := time.Date(2026, 12, 8, 3, 4, 5, 0, time.Local)
	n := SnapshotName(at)
	if n != "2026-12-08T030405" {
		t.Fatalf("name = %q", n)
	}
	back, ok := ParseSnapshotName(n)
	if !ok || !back.Equal(at) {
		t.Fatalf("parse = %v %v", back, ok)
	}
	for _, bad := range []string{"", "2026-12-08", "2026-12-08T030405.partial", "../2026-12-08T030405", "2026-12-08T03040", "latest"} {
		if IsSnapshotName(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestValidateRemotePath(t *testing.T) {
	good := map[string]string{"/srv/backup": "/srv/backup", "/srv/backup/": "/srv/backup", "/home/me/e-drive_2.0": "/home/me/e-drive_2.0"}
	for in, want := range good {
		got, err := ValidateRemotePath(in)
		if err != nil || got != want {
			t.Errorf("%q -> %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{
		"", "relative/path", "/", "/srv/../etc", "/srv/a b", "/srv/a;rm -rf /", "/srv/$(id)", "/srv/`id`", "/srv/a'b", "/srv/a\"b",
		"/srv/a\nb", "/srv/a|b", "/srv/a&b", "/srv/*", "/srv/a\\b", "-oProxyCommand=x", "/srv/\x00",
	} {
		if _, err := ValidateRemotePath(bad); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%q accepted (%v)", bad, err)
		}
	}
}

func TestValidateLocalPath(t *testing.T) {
	abs := t.TempDir()
	if got, err := ValidateLocalPath(abs + string(filepath.Separator)); err != nil || got != filepath.Clean(abs) {
		t.Errorf("good path: %q %v", got, err)
	}
	for _, bad := range []string{"", "relative", "./x", filepath.Join(abs, "..", "x") + "/../..", abs + "/a/../b", abs + "\nx", abs + "\x00"} {
		if _, err := ValidateLocalPath(bad); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%q accepted (%v)", bad, err)
		}
	}
	if _, err := ValidateLocalPath(filepath.VolumeName(abs) + string(filepath.Separator)); err == nil {
		t.Error("a disk root was accepted")
	}
}

func TestValidateHostAndUser(t *testing.T) {
	for _, h := range []string{"nas", "nas.local", "192.168.1.5", "a-b.example.com"} {
		if ValidateHost(h) != nil {
			t.Errorf("host %q refused", h)
		}
	}
	for _, h := range []string{"", "-oProxyCommand=x", "a b", "a;b", "a/b", "host\n", "a@b", "[::1]"} {
		if ValidateHost(h) == nil {
			t.Errorf("host %q accepted", h)
		}
	}
	for _, u := range []string{"backup", "me.user-1", "_svc"} {
		if ValidateUser(u) != nil {
			t.Errorf("user %q refused", u)
		}
	}
	for _, u := range []string{"", "-x", "a b", "a;b", "a@b", "1abc"} {
		if ValidateUser(u) == nil {
			t.Errorf("user %q accepted", u)
		}
	}
}

func TestCleanRel(t *testing.T) {
	for in, want := range map[string]string{"": "", "/": "", "a/b": "a/b", "/a/b/": "a/b", "a b/c d.txt": "a b/c d.txt"} {
		if got, err := cleanRel(in); err != nil || got != want {
			t.Errorf("%q -> %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"..", "a/../b", "../a", "a/./b", "a//b", "a\x00", "a\nb"} {
		if _, err := cleanRel(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestShQuote(t *testing.T) {
	if got := shQuote("it's"); got != `'it'\''s'` {
		t.Errorf("shQuote = %s", got)
	}
}

func TestSSHCommandAndRsh(t *testing.T) {
	c := Config{Dest: DestSSH, User: "bk", Host: "nas.local", Port: 2222, Path: "/srv/backup"}
	name, args := sshCommand(c, "/state/backup/ssh/id_ed25519", "/state/backup/ssh/known_hosts", "mv -- '/a' '/b'")
	if name != "ssh" {
		t.Fatal(name)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"BatchMode=yes", "StrictHostKeyChecking=yes", "UserKnownHostsFile=/state/backup/ssh/known_hosts", "IdentitiesOnly=yes",
		"-i /state/backup/ssh/id_ed25519", "-p 2222",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %s", want, joined)
		}
	}
	// the destination follows "--", the remote command is the single last argument
	if args[len(args)-1] != "mv -- '/a' '/b'" || args[len(args)-2] != "bk@nas.local" || args[len(args)-3] != "--" {
		t.Errorf("tail = %q", args[len(args)-3:])
	}
	rsh := rshString(c, "/state dir/id", "/state dir/known_hosts")
	if !strings.HasPrefix(rsh, "ssh ") || !strings.Contains(rsh, "StrictHostKeyChecking=yes") || !strings.Contains(rsh, "BatchMode=yes") {
		t.Errorf("rsh = %s", rsh)
	}
	if !strings.Contains(rsh, "'/state dir/id'") || !strings.Contains(rsh, "'UserKnownHostsFile=/state dir/known_hosts'") {
		t.Errorf("paths with spaces are not quoted: %s", rsh)
	}
}

func TestRsyncArgs(t *testing.T) {
	j := rsyncJob{src: "/data/", dst: "bk@nas:/srv/b/x.partial/spaces/s1/", rsh: "ssh -p 22", linkDest: "/srv/b/2026-12-07T030000/spaces/s1", excludes: []string{"/tmp/"}}
	a := j.args()
	want := []string{"-s", "-e", "ssh -p 22", "--link-dest=/srv/b/2026-12-07T030000/spaces/s1", "--exclude=/tmp/"}
	joined := strings.Join(a, "\x00")
	for _, w := range want {
		if !strings.Contains(joined, w) {
			t.Errorf("missing %q in %v", w, a)
		}
	}
	if a[len(a)-3] != "--" || a[len(a)-2] != "/data/" || a[len(a)-1] != "bk@nas:/srv/b/x.partial/spaces/s1/" {
		t.Errorf("tail = %v", a[len(a)-3:])
	}
	local := rsyncJob{src: "/a/", dst: "/b/"}.args()
	if strings.Contains(strings.Join(local, " "), "-e") {
		t.Errorf("local job has -e: %v", local)
	}
}

func TestParseRsyncOutput(t *testing.T) {
	if n, ok := parseProgress("      1,234,567  45%    1.20MB/s    0:00:10 (xfr#3, to-chk=7/12)"); !ok || n != 1234567 {
		t.Errorf("progress = %d %v", n, ok)
	}
	if _, ok := parseProgress("sending incremental file list"); ok {
		t.Error("a text line parsed as progress")
	}
	if n, ok := parseTransferred("Total transferred file size: 98,765 bytes"); !ok || n != 98765 {
		t.Errorf("transferred = %d %v", n, ok)
	}
	if _, ok := parseTransferred("Total file size: 5 bytes"); ok {
		t.Error("wrong stats line accepted")
	}
}

func TestSplitLines(t *testing.T) {
	data := []byte("a\rb\r\nc")
	var got []string
	for len(data) > 0 {
		adv, tok, _ := splitLines(data, true)
		if adv == 0 {
			break
		}
		got = append(got, string(tok))
		data = data[adv:]
	}
	if !reflect.DeepEqual(got, []string{"a", "b", "", "c"}) {
		t.Errorf("got %q", got)
	}
}

func snaps(days ...string) []string {
	var out []string
	for _, d := range days {
		out = append(out, d+"T030000")
	}
	return out
}

func TestRetentionSelect(t *testing.T) {
	// 30 consecutive days up to 2026-12-30.
	var names []string
	for d := 1; d <= 30; d++ {
		names = append(names, fmt.Sprintf("2026-12-%02dT030000", d))
	}
	keep, drop := Policy{Daily: 7, Weekly: 0, Monthly: 0}.Select(names)
	if len(keep) != 7 || len(drop) != 23 || keep[0] != "2026-12-30T030000" || keep[6] != "2026-12-24T030000" {
		t.Errorf("daily only: keep=%v", keep)
	}
	keep, _ = Policy{Daily: 7, Weekly: 4, Monthly: 6}.Select(names)
	has := map[string]bool{}
	for _, k := range keep {
		has[k] = true
	}
	// 7 dailies, plus the newest of earlier ISO weeks; Dec 2026 weeks: the newest snapshot of each week is its Sunday
	// (or the last day of the data), so the older weeks are kept by their Sunday.
	for _, want := range []string{"2026-12-30T030000", "2026-12-24T030000", "2026-12-20T030000", "2026-12-27T030000", "2026-12-13T030000"} {
		if !has[want] {
			t.Errorf("%s not kept: %v", want, keep)
		}
	}
	if has["2026-12-23T030000"] && !has["2026-12-24T030000"] {
		t.Errorf("odd selection %v", keep)
	}
	if len(keep) > 7+4+6 {
		t.Errorf("kept %d, more than the policy allows", len(keep))
	}

	// monthly buckets reach back over months
	months := snaps("2026-01-31", "2026-02-28", "2026-03-31", "2026-04-30", "2026-05-31", "2026-06-30", "2026-07-31", "2026-08-31")
	keep, drop = Policy{Daily: 1, Weekly: 0, Monthly: 3}.Select(months)
	if !reflect.DeepEqual(keep, snaps("2026-08-31", "2026-07-31", "2026-06-30")) || len(drop) != 5 {
		t.Errorf("monthly: keep=%v drop=%v", keep, drop)
	}

	// the newest is kept whatever the policy; foreign names are ignored
	keep, drop = Policy{}.Select(append(snaps("2026-05-01", "2026-05-02"), "latest", "x.partial"))
	if !reflect.DeepEqual(keep, snaps("2026-05-02")) || !reflect.DeepEqual(drop, snaps("2026-05-01")) {
		t.Errorf("empty policy: keep=%v drop=%v", keep, drop)
	}
	if k, d := (Policy{Daily: 3}).Select(nil); len(k)+len(d) != 0 {
		t.Error("empty input")
	}
	// several snapshots in one day: only the newest of the day
	keep, _ = Policy{Daily: 2}.Select([]string{"2026-05-02T010000", "2026-05-02T030000", "2026-05-01T030000", "2026-04-30T030000"})
	if !reflect.DeepEqual(keep, []string{"2026-05-02T030000", "2026-05-01T030000"}) {
		t.Errorf("same day: %v", keep)
	}
}

func TestConfigBounds(t *testing.T) {
	ok := DefaultConfig()
	if err := ok.Validate(); err != nil {
		t.Fatalf("default config: %v", err)
	}
	for name, mod := range map[string]func(*Config){
		"hour 24":            func(c *Config) { c.Hour = 24 },
		"hour -1":            func(c *Config) { c.Hour = -1 },
		"no daily":           func(c *Config) { c.KeepDaily = 0 },
		"too many daily":     func(c *Config) { c.KeepDaily = MaxDaily + 1 },
		"weekly negative":    func(c *Config) { c.KeepWeekly = -1 },
		"too many monthly":   func(c *Config) { c.KeepMonthly = MaxMonthly + 1 },
		"no db copies":       func(c *Config) { c.DBCopies = 0 },
		"too many db copies": func(c *Config) { c.DBCopies = MaxCopies + 1 },
		"enabled w/o dest":   func(c *Config) { c.Enabled = true },
		"unknown dest":       func(c *Config) { c.Dest = "ftp" },
		"ssh no host":        func(c *Config) { c.Dest, c.User, c.Path = DestSSH, "bk", "/srv/b" },
		"ssh bad port":       func(c *Config) { c.Dest, c.Host, c.User, c.Path, c.Port = DestSSH, "nas", "bk", "/srv/b", 70000 },
		"ssh relative path":  func(c *Config) { c.Dest, c.Host, c.User, c.Path = DestSSH, "nas", "bk", "srv/b" },
		"bad excluded id":    func(c *Config) { c.ExcludedSpaces = []string{"../x"} },
	} {
		c := DefaultConfig()
		mod(&c)
		if err := c.Validate(); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s accepted (%v)", name, err)
		}
	}
	c := DefaultConfig()
	c.Dest, c.Host, c.User, c.Path = DestSSH, "nas", "bk", "/srv/b/"
	if err := c.Validate(); err != nil || c.Path != "/srv/b" {
		t.Errorf("ssh config: %v %q", err, c.Path)
	}
}
