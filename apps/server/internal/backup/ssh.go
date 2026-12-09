package backup

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// HostKeyState tells whether the key presented by a remote host is the one the owner accepted.
type HostKeyState string

const (
	HostUnknown HostKeyState = "unknown" // no key accepted for this host yet
	HostTrusted HostKeyState = "trusted"
	HostChanged HostKeyState = "changed" // another key was accepted: possible interception, or the host was reinstalled
)

// HostKey is the key a remote host presented.
type HostKey struct {
	Type        string // "ssh-ed25519"
	Fingerprint string // "SHA256:..."
	State       HostKeyState
	key         ssh.PublicKey
}

func (s *Service) sshDir() string           { return filepath.Join(s.cfg.StateDir, "backup", "ssh") }
func (s *Service) keyFile() string          { return filepath.Join(s.sshDir(), "id_ed25519") }
func (s *Service) knownHosts() string       { return filepath.Join(s.sshDir(), "known_hosts") }
func hostAddr(host string, port int) string { return net.JoinHostPort(host, strconv.Itoa(port)) }

// PublicKey returns the public key to paste in the authorized_keys of the remote machine, "" when none exists.
func (s *Service) PublicKey() (string, error) {
	b, err := os.ReadFile(s.keyFile() + ".pub")
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read public key: %w", err)
	}
	return strings.TrimSpace(string(b)), nil
}

// EnsureKey generates the ed25519 key pair when there is none and returns the public key. The private key never
// leaves the state directory (and is excluded from the backup itself).
func (s *Service) EnsureKey(ctx context.Context) (string, error) {
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	if pub, err := s.PublicKey(); err != nil || pub != "" {
		if _, serr := os.Stat(s.keyFile()); serr == nil {
			return pub, err
		}
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", fmt.Errorf("generate key: %w", err)
	}
	comment := "e-drive"
	if id, err := s.cfg.InstanceID(ctx); err == nil && id != "" {
		comment += "@" + instanceDir(id)
	}
	block, err := ssh.MarshalPrivateKey(priv, comment)
	if err != nil {
		return "", fmt.Errorf("encode private key: %w", err)
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", fmt.Errorf("encode public key: %w", err)
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))) + " " + comment
	if err := os.MkdirAll(s.sshDir(), 0o700); err != nil {
		return "", fmt.Errorf("create key dir: %w", err)
	}
	if err := os.WriteFile(s.keyFile(), pem.EncodeToMemory(block), 0o600); err != nil {
		return "", fmt.Errorf("write private key: %w", err)
	}
	if err := os.WriteFile(s.keyFile()+".pub", []byte(line+"\n"), 0o644); err != nil {
		return "", fmt.Errorf("write public key: %w", err)
	}
	return line, nil
}

var errKeyCaptured = errors.New("host key captured")

// ScanHostKey connects to host:port and returns the key it presents, without authenticating.
func (s *Service) ScanHostKey(ctx context.Context, host string, port int) (HostKey, error) {
	if err := ValidateHost(host); err != nil {
		return HostKey{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	addr := hostAddr(host, port)
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return HostKey{}, fmt.Errorf("connect to %s: %w", addr, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	var got ssh.PublicKey
	cc := &ssh.ClientConfig{
		User: "e-drive",
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			got = key
			return errKeyCaptured
		},
		Timeout: 15 * time.Second,
	}
	c, _, _, err := ssh.NewClientConn(conn, addr, cc)
	if c != nil {
		c.Close()
	}
	if got == nil {
		if err == nil {
			err = errors.New("the host presented no key")
		}
		return HostKey{}, fmt.Errorf("read the host key of %s: %w", addr, err)
	}
	hk := HostKey{Type: got.Type(), Fingerprint: ssh.FingerprintSHA256(got), key: got}
	hk.State = s.checkKey(host, port, got)
	return hk, nil
}

// checkKey compares a key with the accepted one.
func (s *Service) checkKey(host string, port int, key ssh.PublicKey) HostKeyState {
	cb, err := knownhosts.New(s.knownHosts())
	if err != nil {
		return HostUnknown
	}
	addr := hostAddr(host, port)
	tcp := &net.TCPAddr{IP: net.IPv4zero, Port: port}
	err = cb(addr, tcp, key)
	if err == nil {
		return HostTrusted
	}
	var ke *knownhosts.KeyError
	if errors.As(err, &ke) && len(ke.Want) > 0 {
		return HostChanged
	}
	return HostUnknown
}

// hostKeyState tells whether a key was accepted for the host, without contacting it.
func (s *Service) hostKeyState(host string, port int) HostKeyState {
	b, err := os.ReadFile(s.knownHosts())
	if err != nil {
		return HostUnknown
	}
	want := knownhosts.Normalize(hostAddr(host, port))
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && slicesContains(strings.Split(fields[0], ","), want) {
			return HostTrusted
		}
	}
	return HostUnknown
}

func slicesContains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// AcceptHostKey records the key of the host as trusted, provided that the key it presents now has the
// fingerprint the owner looked at. The previous trusted key (a single host is supported) is replaced.
func (s *Service) AcceptHostKey(ctx context.Context, host string, port int, fingerprint string) error {
	hk, err := s.ScanHostKey(ctx, host, port)
	if err != nil {
		return err
	}
	if hk.Fingerprint != strings.TrimSpace(fingerprint) {
		return fmt.Errorf("the host key changed since it was shown (now %s): %w", hk.Fingerprint, errMismatch)
	}
	line := knownhosts.Line([]string{knownhosts.Normalize(hostAddr(host, port))}, hk.key)
	if err := os.MkdirAll(s.sshDir(), 0o700); err != nil {
		return fmt.Errorf("create key dir: %w", err)
	}
	tmp := s.knownHosts() + ".tmp"
	if err := os.WriteFile(tmp, []byte(line+"\n"), 0o600); err != nil {
		return fmt.Errorf("write known_hosts: %w", err)
	}
	if err := os.Rename(tmp, s.knownHosts()); err != nil {
		return fmt.Errorf("write known_hosts: %w", err)
	}
	return nil
}

// sshOptions are the arguments of every ssh (and rsync -e) invocation: the key of e-drive only, no prompt, the
// host key must be the accepted one.
func sshOptions(c Config, keyFile, knownHosts string) []string {
	return []string{
		"-i", filepath.ToSlash(keyFile),
		"-o", "IdentitiesOnly=yes",
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=yes",
		"-o", "UserKnownHostsFile=" + filepath.ToSlash(knownHosts),
		"-o", "ConnectTimeout=15",
		"-o", "ServerAliveInterval=30",
		"-o", "ServerAliveCountMax=6",
		"-p", strconv.Itoa(c.Port),
	}
}

// sshCommand builds `ssh <options> -- user@host <remote command>`. The remote command is one string that the
// remote shell reads: every variable part of it must be validated and quoted by the caller.
func sshCommand(c Config, keyFile, knownHosts, remote string) (name string, args []string) {
	args = append(sshOptions(c, keyFile, knownHosts), "--", c.User+"@"+c.Host, remote)
	return "ssh", args
}

// rshString is the value of rsync's -e: the ssh command line, with the words that need it quoted.
func rshString(c Config, keyFile, knownHosts string) string {
	words := append([]string{"ssh"}, sshOptions(c, keyFile, knownHosts)...)
	for i, w := range words {
		if strings.ContainsAny(w, " \t'\"\\") {
			words[i] = shQuote(w)
		}
	}
	return strings.Join(words, " ")
}
