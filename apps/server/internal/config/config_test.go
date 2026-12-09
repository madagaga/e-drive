package config

import (
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestMaxUploadSize(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil || c.MaxUploadSize != 20<<30 {
		t.Fatalf("default: %+v, %v", c, err)
	}
	c, err = Load(env(map[string]string{"EDRIVE_MAX_UPLOAD_SIZE": "1048576"}))
	if err != nil || c.MaxUploadSize != 1<<20 {
		t.Fatalf("custom: %+v, %v", c, err)
	}
	for _, bad := range []string{"abc", "0", "-5"} {
		if _, err := Load(env(map[string]string{"EDRIVE_MAX_UPLOAD_SIZE": bad})); err == nil {
			t.Errorf("EDRIVE_MAX_UPLOAD_SIZE=%q accepted", bad)
		}
	}
}

func TestScanSettings(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil || !c.MiniScan || c.ScanInterval != 24*time.Hour || c.ScanStableAfter != 10*time.Second {
		t.Fatalf("defaults: %+v, %v", c, err)
	}
	c, err = Load(env(map[string]string{
		"EDRIVE_MINISCAN": "false", "EDRIVE_SCAN_INTERVAL": "0", "EDRIVE_SCAN_STABLE_AFTER": "1m",
	}))
	if err != nil || c.MiniScan || c.ScanInterval != 0 || c.ScanStableAfter != time.Minute {
		t.Fatalf("custom: %+v, %v", c, err)
	}
	for k, v := range map[string]string{
		"EDRIVE_MINISCAN": "maybe", "EDRIVE_SCAN_INTERVAL": "soon", "EDRIVE_SCAN_STABLE_AFTER": "-5s",
	} {
		if _, err := Load(env(map[string]string{k: v})); err == nil {
			t.Errorf("%s=%q accepted", k, v)
		}
	}
}

func TestAuthSettings(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil || len(c.TrustedProxies) != 0 || c.InsecureCookies {
		t.Fatalf("defaults: %+v, %v", c, err)
	}
	c, err = Load(env(map[string]string{
		"EDRIVE_TRUSTED_PROXIES": "172.18.0.0/16, 10.0.0.1", "EDRIVE_INSECURE_COOKIES": "true",
	}))
	if err != nil || len(c.TrustedProxies) != 2 || !c.InsecureCookies {
		t.Fatalf("custom: %+v, %v", c, err)
	}
	for k, v := range map[string]string{"EDRIVE_TRUSTED_PROXIES": "not-an-ip", "EDRIVE_INSECURE_COOKIES": "maybe"} {
		if _, err := Load(env(map[string]string{k: v})); err == nil {
			t.Errorf("%s=%q accepted", k, v)
		}
	}
}

func TestImportSettings(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil || c.ImportDir != "" || c.ImportAllowHTTP || c.ImportMaxDownload != 0 {
		t.Fatalf("defaults: %+v, %v", c, err)
	}
	c, err = Load(env(map[string]string{
		"EDRIVE_IMPORT_DIR": "/import", "EDRIVE_IMPORT_ALLOW_HTTP": "true", "EDRIVE_IMPORT_MAX_DOWNLOAD": "1048576",
	}))
	if err != nil || c.ImportDir != "/import" || !c.ImportAllowHTTP || c.ImportMaxDownload != 1<<20 {
		t.Fatalf("custom: %+v, %v", c, err)
	}
	for k, v := range map[string]string{"EDRIVE_IMPORT_ALLOW_HTTP": "maybe", "EDRIVE_IMPORT_MAX_DOWNLOAD": "-1"} {
		if _, err := Load(env(map[string]string{k: v})); err == nil {
			t.Errorf("%s=%q accepted", k, v)
		}
	}
}

func TestEnvSetNamesTheVariablesThatWereSet(t *testing.T) {
	c, err := Load(env(map[string]string{"EDRIVE_MINISCAN": "false", "EDRIVE_LINK_MAX_DAYS": "  "}))
	if err != nil {
		t.Fatal(err)
	}
	if !c.EnvSet["EDRIVE_MINISCAN"] {
		t.Error("EDRIVE_MINISCAN was set and must lock its runtime setting")
	}
	if c.EnvSet["EDRIVE_LINK_MAX_DAYS"] || c.EnvSet["EDRIVE_AUDIT_RETENTION"] {
		t.Errorf("blank or unset variables must not lock anything: %v", c.EnvSet)
	}
}

func TestUpdateSettings(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil || !c.UpdateCheck || c.ImageVersion != "" || c.BinaryOverride || c.EnvSet["EDRIVE_UPDATE_CHECK"] {
		t.Fatalf("defaults: %+v, %v", c, err)
	}
	c, err = Load(env(map[string]string{"EDRIVE_UPDATE_CHECK": "false", "EDRIVE_IMAGE_VERSION": "1.2.3", "EDRIVE_BINARY_OVERRIDE": "1"}))
	if err != nil || c.UpdateCheck || c.ImageVersion != "1.2.3" || !c.BinaryOverride || !c.EnvSet["EDRIVE_UPDATE_CHECK"] {
		t.Fatalf("custom: %+v, %v", c, err)
	}
	if _, err := Load(env(map[string]string{"EDRIVE_UPDATE_CHECK": "maybe"})); err == nil {
		t.Error("EDRIVE_UPDATE_CHECK=maybe accepted")
	}
}
