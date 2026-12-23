package hosting

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

// Adresse du client : X-Forwarded-For n'est lu que derrière un frontal local ou privé,
// et seule sa dernière adresse (ajoutée par le frontal) compte.
func TestClientIP(t *testing.T) {
	for _, c := range []struct{ remote, xff, want string }{
		{"203.0.113.5:1234", "1.2.3.4", "203.0.113.5"}, // client direct : en-tête ignoré
		{"127.0.0.1:1234", "1.2.3.4", "1.2.3.4"},
		{"10.0.0.2:1234", "6.6.6.6, 1.2.3.4", "1.2.3.4"}, // première adresse choisie par le client : ignorée
		{"[::1]:1234", "2001:db8::1", "2001:db8::1"},
		{"10.0.0.2:1234", "", "10.0.0.2"},
		{"10.0.0.2:1234", "pas-une-ip", "10.0.0.2"},
	} {
		r := httptest.NewRequest("POST", "https://topos.test/connexion", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientIP(r); got != c.want {
			t.Errorf("%s + %q : %s (attendu %s)", c.remote, c.xff, got, c.want)
		}
	}
}

// Erreurs : celles prévues sont montrées ; les autres (base) sont journalisées et cachées.
func TestUserError(t *testing.T) {
	var logged []string
	h := &Host{base: &url.URL{Scheme: "https", Host: "topos.test"}, cfg: Config{Logf: func(f string, a ...any) { logged = append(logged, f) }}}
	if got := h.userError("x", auth.ErrWrongAccount).Error(); got != auth.ErrWrongAccount.Error() {
		t.Errorf("erreur prévue : %q", got)
	}
	if got := h.userError("x", pgstore.ErrNoWorkspace).Error(); got != pgstore.ErrNoWorkspace.Error() {
		t.Errorf("espace inconnu : %q", got)
	}
	pg := errors.New(`ERROR: invalid input syntax for type uuid: "abc" (SQLSTATE 22P02)`)
	if got := h.userError("compte", pg).Error(); strings.Contains(got, "uuid") || strings.Contains(got, "SQLSTATE") || len(logged) != 1 {
		t.Errorf("erreur de la base montrée : %q (journal %v)", got, logged)
	}
}
