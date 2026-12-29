package mobileapp

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"e-drive/internal/domain"
	"e-drive/internal/update"
)

func TestMinVersionIsAVersion(t *testing.T) {
	if _, err := update.ParseSemver(MinVersion()); err != nil || !versionRe.MatchString(MinVersion()) {
		t.Fatalf("min-app-version %q is not X.Y.Z: %v", MinVersion(), err)
	}
}

func TestLoad(t *testing.T) {
	sum := strings.Repeat("a1", 32)
	good := `{"version":"0.4.0","version_code":400,"size":3,"sha256":"` + sum + `"}`
	cases := []struct {
		name string
		meta string // "" = no app.json
		apk  string // "" = no APK
		ok   bool
		log  string // substring of the single log line
	}{
		{"good", good, "apk", true, "available"},
		{"nothing", "", "", false, "no Android app"},
		{"apk without metadata", "", "apk", false, "no Android app"},
		{"metadata without apk", good, "", false, "not served"},
		{"corrupt", `{"version":`, "apk", false, "not served"},
		{"wrong size", good, "apk too long", false, "not served"},
		{"bad version", strings.Replace(good, "0.4.0", "0.4", 1), "apk", false, "not served"},
		{"version with a path", strings.Replace(good, "0.4.0", "../../x", 1), "apk", false, "not served"},
		{"bad version code", strings.Replace(good, "400", "0", 1), "apk", false, "not served"},
		{"bad sha256", strings.Replace(good, sum, "xyz", 1), "apk", false, "not served"},
		{"uppercase sha256", strings.Replace(good, sum, strings.ToUpper(sum), 1), "apk", false, "not served"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if c.meta != "" {
				write(t, dir, metaName, c.meta)
			}
			if c.apk != "" {
				write(t, dir, apkName, c.apk)
			}
			var out bytes.Buffer
			s := Load(dir, slog.New(slog.NewTextHandler(&out, nil)))
			pkg, ok := s.Package()
			if ok != c.ok {
				t.Fatalf("available = %v, want %v (log %s)", ok, c.ok, out.String())
			}
			if n := strings.Count(out.String(), "\n"); n != 1 || !strings.Contains(out.String(), c.log) {
				t.Errorf("log = %q, want one line with %q", out.String(), c.log)
			}
			f, _, err := s.Open()
			if !c.ok {
				if !errors.Is(err, domain.ErrNotFound) {
					t.Fatalf("Open = %v, want ErrNotFound", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			b, _ := io.ReadAll(f)
			if string(b) != "apk" || pkg != (domain.AppPackage{Version: "0.4.0", VersionCode: 400, Size: 3, SHA256: sum}) {
				t.Errorf("content %q, package %+v", b, pkg)
			}
		})
	}
}

func TestOpenRefusesAChangedFile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, metaName, `{"version":"1.0.0","version_code":10000,"size":3,"sha256":"`+strings.Repeat("0", 64)+`"}`)
	write(t, dir, apkName, "apk")
	s := Load(dir, slog.New(slog.DiscardHandler))
	write(t, dir, apkName, "something else")
	if _, _, err := s.Open(); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Open = %v, want ErrNotFound", err)
	}
}

func TestLoadWithoutDirectory(t *testing.T) {
	if _, ok := Load("", slog.New(slog.DiscardHandler)).Package(); ok {
		t.Fatal("available without a directory")
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
