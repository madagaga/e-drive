package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"e-drive/internal/domain"
)

const fakeAPK = "PK fake android application 0123456789"

// appDir writes a fake APK and its metadata, as the image does.
func appDir(t *testing.T) (dir, sum string) {
	t.Helper()
	dir = t.TempDir()
	h := sha256.Sum256([]byte(fakeAPK))
	sum = hex.EncodeToString(h[:])
	writeFile(t, dir, "e-drive.apk", fakeAPK)
	writeFile(t, dir, "app.json", fmt.Sprintf(`{"version":"0.4.0","version_code":400,"size":%d,"sha256":"%s"}`, len(fakeAPK), sum))
	return dir, sum
}

func TestAndroidAppSignedOutAndWithADeviceToken(t *testing.T) {
	dir, sum := appDir(t)
	e := newEnv(t)
	e.cfg.AppDir = dir
	clk := newClock()
	core := e.openWith(t, WithAuthClock(clk.Now), WithAuthParams(cheapParams), WithClock(clk.Now))
	h, err := core.Handler("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	owner := &tclient{t: t, h: h, core: core, clk: clk, remote: "198.51.100.7:4000"}
	owner.setup()
	tok, _ := pairDevice(t, owner, "Pixel")

	for name, hdr := range map[string][]string{"signed out": nil, "device token": {"Authorization", "Bearer " + tok}} {
		t.Run(name, func(t *testing.T) {
			c := owner.phone()
			c.t, c.noCSRF = t, true

			rec := c.do("GET", "/api/app/android", "", hdr...)
			c.status(rec, 200)
			m := c.json(rec)
			want := map[string]any{"available": true, "version": "0.4.0", "version_code": float64(400), "size": float64(len(fakeAPK)), "sha256": sum, "min_app": "0.0.0"}
			if fmt.Sprint(m) != fmt.Sprint(want) {
				t.Fatalf("metadata = %v, want %v", m, want)
			}

			rec = c.do("GET", "/api/app/android/apk", "", hdr...)
			c.status(rec, 200)
			for header, v := range map[string]string{
				"Content-Type":           "application/vnd.android.package-archive",
				"Content-Disposition":    `attachment; filename="e-drive-0.4.0.apk"`,
				"Content-Length":         fmt.Sprint(len(fakeAPK)),
				"Accept-Ranges":          "bytes",
				"ETag":                   `"` + sum + `"`,
				"X-Content-Type-Options": "nosniff",
			} {
				if got := rec.Header().Get(header); got != v {
					t.Errorf("%s = %q, want %q", header, got, v)
				}
			}
			if rec.Body.String() != fakeAPK {
				t.Errorf("body = %q", rec.Body.String())
			}

			rec = c.do("HEAD", "/api/app/android/apk", "", hdr...)
			c.status(rec, 200)
			if rec.Body.Len() != 0 || rec.Header().Get("Content-Length") != fmt.Sprint(len(fakeAPK)) {
				t.Errorf("HEAD: %d bytes, Content-Length %q", rec.Body.Len(), rec.Header().Get("Content-Length"))
			}

			rec = c.do("GET", "/api/app/android/apk", "", append([]string{"Range", "bytes=3-6"}, hdr...)...)
			c.status(rec, 206)
			if rec.Body.String() != fakeAPK[3:7] || rec.Header().Get("Content-Range") != fmt.Sprintf("bytes 3-6/%d", len(fakeAPK)) {
				t.Errorf("range: %q %q", rec.Body.String(), rec.Header().Get("Content-Range"))
			}
			c.status(c.do("GET", "/api/app/android/apk", "", append([]string{"If-None-Match", `"` + sum + `"`}, hdr...)...), 304)
		})
	}

	// Reading only: nothing else is served, even to the owner.
	owner.status(owner.do("POST", "/api/app/android/apk", ""), 404)
	owner.status(owner.phone().do("POST", "/api/app/android/apk", ""), 401)
}

func TestAndroidAppUnavailable(t *testing.T) {
	for name, dir := range map[string]string{"no directory": "", "empty directory": t.TempDir()} {
		t.Run(name, func(t *testing.T) {
			c := newAuthClient(t, func(e *env) { e.cfg.AppDir = dir })
			rec := c.do("GET", "/api/app/android", "")
			c.status(rec, 200)
			m := c.json(rec)
			for _, k := range []string{"version", "version_code", "size", "sha256"} {
				if v, present := m[k]; !present || v != nil {
					t.Errorf("%s = %v (present %v), want null", k, v, present)
				}
			}
			if m["available"] != false || m["min_app"] != "0.0.0" {
				t.Errorf("metadata = %v", m)
			}
			rec = c.do("GET", "/api/app/android/apk", "")
			c.status(rec, 404)
			if code := c.json(rec)["code"]; code != "app_unavailable" {
				t.Errorf("code = %v", code)
			}
		})
	}
}

func TestSpaceCapacity(t *testing.T) {
	c := newAuthClient(t, nil)
	c.setup()
	root := filepath.Join(c.core.cfg.DataDir, "photos")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := c.do("POST", "/api/spaces", `{"name":"photos","root":"`+filepath.ToSlash(root)+`"}`)
	c.status(rec, 201)
	id := c.json(rec)["id"].(string)

	capacity := func() any {
		t.Helper()
		rec := c.do("GET", "/api/spaces", "")
		c.status(rec, 200)
		item := c.json(rec)["items"].([]any)[0].(map[string]any)
		v, present := item["capacity"]
		if !present {
			t.Fatalf("no capacity member: %v", item)
		}
		return v
	}
	got, ok := capacity().(map[string]any)
	if !ok || got["total_bytes"].(float64) <= 0 || got["free_bytes"].(float64) > got["total_bytes"].(float64) {
		t.Fatalf("capacity of an active space = %v", got)
	}
	if err := c.core.Store.SetSpaceStatus(context.Background(), id, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	if v := capacity(); v != nil {
		t.Fatalf("capacity of an offline space = %v, want null", v)
	}
}
