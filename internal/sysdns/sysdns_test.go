package sysdns

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServers(t *testing.T) {
	file = filepath.Join(t.TempDir(), "dns")
	t.Cleanup(func() { file = "" })
	if err := os.WriteFile(file, []byte("192.168.1.1\n\nfe80::1%wlan0\nnimporte\n2001:db8::53\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(servers(), " "); got != "192.168.1.1 fe80::1%wlan0 2001:db8::53" {
		t.Errorf("serveurs : %q", got)
	}
}

// Un faux serveur DNS (UDP) répond à github.com ; git reçoit l'adresse toute faite.
func TestGitEnv(t *testing.T) {
	if GitEnv(context.Background(), "https://github.com/a/b") != nil {
		t.Fatal("sans fichier : rien")
	}
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer pc.Close()
	go fakeDNS(pc, net.IPv4(203, 0, 113, 7))
	_, port, _ := net.SplitHostPort(pc.LocalAddr().String())
	file = filepath.Join(t.TempDir(), "dns")
	old := net.DefaultResolver
	t.Cleanup(func() { file, net.DefaultResolver = "", old })
	if err := os.WriteFile(file, []byte("127.0.0.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "udp", "127.0.0.1:"+port) // le test ne peut pas écouter sur le port 53
	}}
	env := GitEnv(context.Background(), "https://github.com/a/b.git")
	if len(env) != 1 || env[0] != "GIT_CONFIG_PARAMETERS='http.curloptResolve=github.com:443:203.0.113.7'" {
		t.Errorf("env : %q", env)
	}
	if GitEnv(context.Background(), "git@github.com:a/b.git") != nil || GitEnv(context.Background(), "https://1.2.3.4/x") != nil {
		t.Error("SSH ou adresse IP : rien à résoudre")
	}
}

// fakeDNS répond à toute question A par ip, à toute autre par une réponse vide.
func fakeDNS(pc net.PacketConn, ip net.IP) {
	buf := make([]byte, 512)
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		q := buf[:n]
		end := 12
		for end < n && q[end] != 0 {
			end += int(q[end]) + 1
		}
		end += 5 // zéro final, type, classe
		qtype := uint16(q[end-4])<<8 | uint16(q[end-3])
		resp := append([]byte{}, q[:end]...)
		resp[2], resp[3] = 0x81, 0x80
		resp[6], resp[7] = 0, 0
		if qtype == 1 {
			resp[7] = 1
			resp = append(resp, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4)
			resp = append(resp, ip.To4()...)
		}
		_, _ = pc.WriteTo(resp, addr)
	}
}
