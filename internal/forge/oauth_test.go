package forge

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// OAuth : défi S256 du vérificateur, adresse d'autorisation, échange du code et renouvellement ;
// un code refusé est une erreur d'accès.
func TestOAuth(t *testing.T) {
	v, c, err := PKCE()
	sum := sha256.Sum256([]byte(v))
	if err != nil || len(v) < 43 || c != base64.RawURLEncoding.EncodeToString(sum[:]) {
		t.Fatalf("PKCE : %q %q %v", v, c, err)
	}
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.PostForm.Get("grant_type") == "authorization_code" && r.PostForm.Get("code") == "bon":
			_, _ = w.Write([]byte(`{"access_token":"a1","refresh_token":"r1","token_type":"bearer","expires_in":3600}`))
		case r.PostForm.Get("grant_type") == "refresh_token" && r.PostForm.Get("refresh_token") == "r1":
			_, _ = w.Write([]byte(`{"access_token":"a2","refresh_token":"r2","expires_in":3600}`))
		default:
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"code inconnu"}`))
		}
	}))
	defer srv.Close()
	f := NewForgejo(srv.URL, srv.Client()).(forgejo)
	u := f.AuthorizeURL("cid", "http://127.0.0.1:9/oauth/callback", "st", c)
	for _, want := range []string{"/login/oauth/authorize?", "client_id=cid", "code_challenge_method=S256", "state=st", "response_type=code"} {
		if !strings.Contains(u, want) {
			t.Errorf("autorisation sans %q : %s", want, u)
		}
	}
	ctx := context.Background()
	tok, err := f.ExchangeCode(ctx, "cid", "bon", "http://127.0.0.1:9/oauth/callback", v)
	if err != nil || tok.Access != "a1" || tok.Refresh != "r1" || time.Until(tok.Expires) < 50*time.Minute {
		t.Fatalf("échange : %+v %v", tok, err)
	}
	if got.Get("code_verifier") != v || got.Get("client_id") != "cid" || got.Get("client_secret") != "" {
		t.Errorf("requête d'échange : %v", got)
	}
	if tok, err = f.RefreshToken(ctx, "cid", "r1"); err != nil || tok.Access != "a2" || tok.Refresh != "r2" {
		t.Fatalf("renouvellement : %+v %v", tok, err)
	}
	if _, err := f.ExchangeCode(ctx, "cid", "faux", "x", v); !errors.Is(err, ErrAuth) || !strings.Contains(err.Error(), "code inconnu") {
		t.Errorf("code refusé : %v", err)
	}
	// identifiant de l'application : Codeberg, ou la table par hôte
	if NewForgejo("https://git.exemple.org", nil).(forgejo).OAuthClientID() != "" {
		t.Error("instance inconnue avec identifiant")
	}
	t.Setenv("TOPO_CODEBERG_CLIENT_ID", "cb")
	if NewForgejo("https://codeberg.org", nil).(forgejo).OAuthClientID() != "cb" {
		t.Error("identifiant de Codeberg")
	}
}
