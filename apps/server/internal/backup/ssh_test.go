package backup

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// writeKnownHost records a freshly generated key as the accepted one of host:port.
func writeKnownHost(s *Service, host string, port int) error {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	k, _ := ssh.NewPublicKey(pub)
	if err := os.MkdirAll(s.sshDir(), 0o700); err != nil {
		return err
	}
	line := knownhosts.Line([]string{knownhosts.Normalize(hostAddr(host, port))}, k)
	return os.WriteFile(s.knownHosts(), []byte(line+"\n"), 0o600)
}

// startSSHServer runs a server that only completes the key exchange, and returns its host key and address.
func startSSHServer(t *testing.T) (ssh.PublicKey, string, int) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{NoClientAuth: false, PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { return nil, os.ErrPermission }}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				if sc, _, _, err := ssh.NewServerConn(c, cfg); err == nil {
					sc.Close()
				}
			}()
		}
	}()
	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	return signer.PublicKey(), "127.0.0.1", port
}

func TestEnsureKeyGeneratesOnceAndKeepsItPrivate(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if pub, err := e.svc.PublicKey(); err != nil || pub != "" {
		t.Fatalf("before: %q %v", pub, err)
	}
	pub, err := e.svc.EnsureKey(ctx)
	if err != nil || !strings.HasPrefix(pub, "ssh-ed25519 AAAA") || !strings.Contains(pub, "e-drive@edrive-1234abcd") {
		t.Fatalf("pub = %q %v", pub, err)
	}
	again, err := e.svc.EnsureKey(ctx)
	if err != nil || again != pub {
		t.Errorf("the key changed: %q vs %q (%v)", again, pub, err)
	}
	priv, err := os.ReadFile(e.svc.keyFile())
	if err != nil || !strings.Contains(string(priv), "BEGIN OPENSSH PRIVATE KEY") {
		t.Fatalf("private key: %v", err)
	}
	if _, err := ssh.ParsePrivateKey(priv); err != nil {
		t.Errorf("the private key does not parse: %v", err)
	}
	if fi, err := os.Stat(e.svc.keyFile()); err == nil && fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("private key mode %v", fi.Mode())
	}
}

func TestHostKeyAcceptance(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	key, host, port := startSSHServer(t)

	hk, err := e.svc.ScanHostKey(ctx, host, port)
	if err != nil {
		t.Fatal(err)
	}
	if hk.Fingerprint != ssh.FingerprintSHA256(key) || hk.Type != "ssh-ed25519" || hk.State != HostUnknown {
		t.Fatalf("hk = %+v", hk)
	}
	if e.svc.hostKeyState(host, port) != HostUnknown {
		t.Error("trusted before being accepted")
	}
	if err := e.svc.AcceptHostKey(ctx, host, port, "SHA256:wrong"); err == nil {
		t.Fatal("a wrong fingerprint was accepted")
	}
	if e.svc.hostKeyState(host, port) != HostUnknown {
		t.Error("trusted after a refused accept")
	}
	if err := e.svc.AcceptHostKey(ctx, host, port, hk.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if e.svc.hostKeyState(host, port) != HostTrusted {
		t.Error("not trusted after accept")
	}
	if hk2, err := e.svc.ScanHostKey(ctx, host, port); err != nil || hk2.State != HostTrusted {
		t.Errorf("rescan = %+v %v", hk2, err)
	}
	// another server on the same address and port presents another key: changed
	if err := writeKnownHost(e.svc, host, port); err != nil {
		t.Fatal(err)
	}
	if hk3, err := e.svc.ScanHostKey(ctx, host, port); err != nil || hk3.State != HostChanged {
		t.Errorf("changed key = %+v %v", hk3, err)
	}
}

func TestTestConnectionLocalAndSSH(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := DefaultConfig()
	c.Dest, c.Path = DestLocal, e.dest
	res, err := e.svc.TestConnection(ctx, c)
	if err != nil || !res.OK || res.Code != "folder.ok" {
		t.Fatalf("local = %+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(e.instanceRoot(), ".edrive-write-test")); err == nil {
		t.Error("the probe file was left")
	}
	c.Path = "relative"
	if _, err := e.svc.TestConnection(ctx, c); err == nil {
		t.Error("a relative path was accepted")
	}

	_, host, port := startSSHServer(t)
	c = DefaultConfig()
	c.Dest, c.Host, c.User, c.Port, c.Path = DestSSH, host, "bk", port, "/srv/b"
	res, err = e.svc.TestConnection(ctx, c)
	if err != nil || res.OK || res.HostKey == nil || res.HostKey.State != HostUnknown || res.Code != "host.unknown" {
		t.Fatalf("first test = %+v %v", res, err)
	}
	if err := e.svc.AcceptHostKey(ctx, host, port, res.HostKey.Fingerprint); err != nil {
		t.Fatal(err)
	}
	e.run.fail = nil
	// the fake ssh answers nothing: the remote check must report that rsync was not confirmed
	res, err = e.svc.TestConnection(ctx, c)
	if err != nil || res.OK || res.HostKey == nil || res.HostKey.State != HostTrusted || res.Code != "remote.rsync.missing" {
		t.Fatalf("second test = %+v %v", res, err)
	}
	var ssh []string
	for _, call := range e.run.calls {
		if call[0] == "ssh" {
			ssh = call
		}
	}
	if ssh == nil || !strings.Contains(strings.Join(ssh, " "), "StrictHostKeyChecking=yes") {
		t.Errorf("ssh call = %v", ssh)
	}
}
