// Package sysdns : résolution des noms quand le système n'en donne pas les moyens à un
// programme statique (application Android : ni /etc/resolv.conf, ni résolveur de la libc
// pour Go sans cgo ou pour le git embarqué).
//
// L'application écrit les serveurs DNS du réseau actif, un par ligne, dans le fichier que
// désigne TOPO_DNS_FILE, et le tient à jour quand le réseau change. Setup règle alors le
// résolveur de Go sur ces serveurs ; GitEnv résout l'hôte d'un dépôt pour git, qui reçoit
// les adresses toutes faites (http.curloptResolve) et ne cherche rien lui-même.
package sysdns

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

// EnvFile : variable qui désigne le fichier des serveurs DNS.
const EnvFile = "TOPO_DNS_FILE"

var file string

// Setup règle le résolveur par défaut de Go si TOPO_DNS_FILE est donné ; sinon, rien.
func Setup() {
	file = os.Getenv(EnvFile)
	if file == "" {
		return
	}
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: dial}
}

// Active : la résolution passe par le fichier des serveurs.
func Active() bool { return file != "" }

// servers : serveurs du fichier (adresses IP, avec zone éventuelle), dans l'ordre.
func servers() []string {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		host := l
		if i := strings.IndexByte(l, '%'); i >= 0 {
			host = l[:i]
		}
		if net.ParseIP(host) != nil {
			out = append(out, l)
		}
	}
	return out
}

func dial(ctx context.Context, network, _ string) (net.Conn, error) {
	srv := servers()
	if len(srv) == 0 {
		return nil, errors.New("aucun serveur DNS : pas de réseau ?")
	}
	d := net.Dialer{Timeout: 4 * time.Second}
	var err error
	for _, s := range srv {
		var c net.Conn
		if c, err = d.DialContext(ctx, network, net.JoinHostPort(s, "53")); err == nil {
			return c, nil
		}
	}
	return nil, err
}

// GitEnv : variables d'environnement qui donnent à git l'adresse de l'hôte de rawURL
// (http ou https), résolue ici ; nil si la résolution n'est pas prise en charge ici
// (Setup sans fichier), pour une autre adresse (SSH…) ou en cas d'échec (git dira alors
// lui-même qu'il ne trouve pas l'hôte). Le réglage passe par GIT_CONFIG_PARAMETERS, comme
// un « git -c », sans gêner GIT_CONFIG_COUNT.
func GitEnv(ctx context.Context, rawURL string) []string {
	if !Active() {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return nil
	}
	host, port := u.Hostname(), u.Port()
	if net.ParseIP(host) != nil {
		return nil
	}
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[u.Scheme]
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil || len(addrs) == 0 {
		return nil
	}
	var v4, v6 []string
	for _, a := range addrs {
		if ip := net.ParseIP(a); ip != nil && ip.To4() != nil {
			v4 = append(v4, a)
		} else if ip != nil {
			v6 = append(v6, "["+a+"]")
		}
	}
	all := slices.Concat(v4, v6)
	if len(all) == 0 || strings.ContainsAny(host, "'\\") {
		return nil
	}
	p := "'http.curloptResolve=" + host + ":" + port + ":" + strings.Join(all, ",") + "'"
	if prev := os.Getenv("GIT_CONFIG_PARAMETERS"); prev != "" {
		p = prev + " " + p
	}
	return []string{"GIT_CONFIG_PARAMETERS=" + p}
}
