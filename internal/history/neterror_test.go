package history

import (
	"errors"
	"testing"
)

// L'accès est refusé quand l'hébergeur le dit, pas quand l'adresse du dépôt contient « 403 ».
func TestNetErrorAccess(t *testing.T) {
	for msg, want := range map[string]error{
		"fatal: unable to access 'https://github.com/moi/topo/': The requested URL returned error: 403":     ErrAccess,
		"error: RPC failed; HTTP 403 curl 22 The requested URL returned error: 403":                         ErrAccess,
		"fatal: Authentication failed for 'https://github.com/moi/topo/'":                                   ErrAccess,
		"fatal: could not read Username for 'https://github.com': terminal prompts disabled":                ErrAccess,
		"git@github.com: Permission denied (publickey).":                                                    ErrAccess,
		"fatal: unable to access 'https://github.com/moi/topo-403/': Could not resolve host: github.com":    ErrOffline,
		"fatal: unable to access 'https://github.com/moi/topo-403/': The requested URL returned error: 500": ErrOffline,
		"fatal: '/tmp/TestAutoPull4031/bare-absent' does not appear to be a git repository":                 nil,
		"remote: Repository not found.\nfatal: repository 'https://github.com/moi/403/' not found":          nil,
	} {
		got := netError(errors.New(msg))
		if want != nil && !errors.Is(got, want) {
			t.Errorf("%s\n  : %v, attendu %v", msg, got, want)
		}
		if want == nil && (errors.Is(got, ErrAccess) || errors.Is(got, ErrOffline)) {
			t.Errorf("%s\n  : %v, dépôt introuvable attendu", msg, got)
		}
	}
}
