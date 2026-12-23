package forge

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Connexion OAuth à une instance Forgejo (Codeberg) : « Autoriser topo » sur la page de
// l'hébergeur, retour sur l'éditeur (adresse loopback, port quelconque : RFC 8252), sans
// jeton à créer ni à coller. Client public avec PKCE (S256) ; l'application « topo » est
// enregistrée sur l'instance, avec l'adresse de retour http://127.0.0.1/oauth/callback.
//
// Forgejo n'applique pas de droits aux jetons OAuth : le jeton a ceux du compte. Il expire
// (une heure) et se renouvelle avec le jeton de renouvellement (RefreshToken).

// CodebergClientID : identifiant de l'application « topo » sur codeberg.org (public ; vide :
// connexion par jeton seulement). TOPO_CODEBERG_CLIENT_ID le remplace.
var CodebergClientID = ""

// OAuthClients : identifiant de l'application « topo » par hôte d'instance (en plus de
// Codeberg ; tests).
var OAuthClients = map[string]string{}

// OAuthLogin : l'instance sait connecter un compte par OAuth.
type OAuthLogin interface {
	OAuthClientID() string // vide : pas d'application enregistrée sur cette instance
	AuthorizeURL(clientID, redirect, state, challenge string) string
	ExchangeCode(ctx context.Context, clientID, code, redirect, verifier string) (OAuthToken, error)
	RefreshToken(ctx context.Context, clientID, refresh string) (OAuthToken, error)
}

// OAuthToken : jeton obtenu par OAuth.
type OAuthToken struct {
	Access, Refresh string
	Expires         time.Time // zéro : sans expiration annoncée
}

// PKCE : vérificateur et défi (S256).
func PKCE() (verifier, challenge string, err error) {
	var b [48]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(b[:])
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:]), nil
}

func (f forgejo) OAuthClientID() string {
	if f.codeberg() {
		if id := strings.TrimSpace(os.Getenv("TOPO_CODEBERG_CLIENT_ID")); id != "" {
			return id
		}
		return CodebergClientID
	}
	return OAuthClients[strings.ToLower(f.host)]
}

func (f forgejo) AuthorizeURL(clientID, redirect, state, challenge string) string {
	q := url.Values{"client_id": {clientID}, "redirect_uri": {redirect}, "response_type": {"code"}, "state": {state},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"}}
	return f.base + "/login/oauth/authorize?" + q.Encode()
}

func (f forgejo) ExchangeCode(ctx context.Context, clientID, code, redirect, verifier string) (OAuthToken, error) {
	return f.oauthToken(ctx, url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"redirect_uri": {redirect}, "code_verifier": {verifier}})
}

func (f forgejo) RefreshToken(ctx context.Context, clientID, refresh string) (OAuthToken, error) {
	return f.oauthToken(ctx, url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {refresh}})
}

func (f forgejo) oauthToken(ctx context.Context, form url.Values) (OAuthToken, error) {
	if cleartext(f.base) {
		return OAuthToken{}, errCleartext
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", f.base+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return OAuthToken{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := f.http.Do(req)
	if err != nil {
		return OAuthToken{}, i18n.Errorf("%s injoignable : %w", f.Name(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var v struct {
		Access    string `json:"access_token"`
		Refresh   string `json:"refresh_token"`
		ExpiresIn int64  `json:"expires_in"`
		Error     string `json:"error"`
		Desc      string `json:"error_description"`
	}
	_ = json.Unmarshal(b, &v)
	if resp.StatusCode != 200 || v.Access == "" {
		msg := v.Desc
		if msg == "" {
			msg = v.Error
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		if resp.StatusCode == 400 || resp.StatusCode == 401 {
			return OAuthToken{}, fmt.Errorf("%w (%s : %s)", &authError{forge: f.Name()}, f.Name(), msg)
		}
		return OAuthToken{}, i18n.Errorf("%s : connexion refusée (%s)", f.Name(), msg)
	}
	t := OAuthToken{Access: v.Access, Refresh: v.Refresh}
	if v.ExpiresIn > 0 {
		t.Expires = time.Now().Add(time.Duration(v.ExpiresIn) * time.Second)
	}
	return t, nil
}
