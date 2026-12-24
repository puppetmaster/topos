package auth_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

var seq atomic.Int64

func setup(t *testing.T) (*auth.Service, *pgxpool.Pool, string) {
	t.Helper()
	dsn := os.Getenv("TOPO_TEST_PG")
	if dsn == "" {
		t.Skip("TOPO_TEST_PG absent (base PostgreSQL de test)")
	}
	ctx := context.Background()
	p, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if err := pgstore.Migrate(ctx, p); err != nil {
		t.Fatal(err)
	}
	slug := fmt.Sprintf("a-%d-%d", time.Now().UnixNano()%1e9, seq.Add(1))
	if err := pgstore.CreateWorkspace(ctx, p, slug, "Club"); err != nil {
		t.Fatal(err)
	}
	return auth.New(p), p, slug
}

func mail(tag string) string {
	return fmt.Sprintf("%s-%d-%d@exemple.org", tag, time.Now().UnixNano(), seq.Add(1))
}

func TestAccountLifecycle(t *testing.T) {
	s, _, slug := setup(t)
	ctx := context.Background()
	wsID, _, err := s.WorkspaceID(ctx, slug)
	if err != nil {
		t.Fatal(err)
	}

	// premier compte (ligne de commande) : sans mot de passe, lien pour le choisir
	ownerMail := mail("Proprio")
	owner, err := s.CreateUser(ctx, ownerMail, "  Anne   Proprio ", false)
	if err != nil || owner.Name != "Anne Proprio" {
		t.Fatalf("création : %+v %v", owner, err)
	}
	if _, err := s.CreateUser(ctx, ownerMail, "Doublon", false); !errors.Is(err, auth.ErrExists) {
		t.Errorf("doublon : %v", err)
	}
	if _, _, err := s.Login(ctx, ownerMail, "nimporte-quoi-123"); !errors.Is(err, auth.ErrBadLogin) {
		t.Errorf("connexion sans mot de passe : %v", err)
	}
	rt, err := s.ResetToken(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ResetPassword(ctx, rt, "court"); !errors.Is(err, auth.ErrWeakPassword) {
		t.Errorf("mot de passe faible : %v", err)
	}
	if _, _, err := s.ResetPassword(ctx, rt, "un-mot-de-passe-solide"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ResetPassword(ctx, rt, "un-autre-mot-de-passe"); !errors.Is(err, auth.ErrBadToken) {
		t.Errorf("lien réutilisé : %v", err)
	}
	tok, u, err := s.Login(ctx, ownerMail, "un-mot-de-passe-solide")
	if err != nil || u.ID != owner.ID {
		t.Fatalf("connexion : %v", err)
	}
	if su, err := s.Session(ctx, tok); err != nil || su.ID != owner.ID {
		t.Errorf("session : %v", err)
	}

	// rôles : le premier doit être propriétaire, il en reste toujours un
	if err := s.Grant(ctx, wsID, owner.ID, auth.Grant{Role: auth.Editor, ScopeKind: auth.ScopeWorkspace}, ""); !errors.Is(err, auth.ErrLastOwner) {
		t.Errorf("espace sans propriétaire : %v", err)
	}
	if err := s.Grant(ctx, wsID, owner.ID, auth.Grant{Role: auth.Owner, ScopeKind: auth.ScopeWorkspace}, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Grant(ctx, wsID, owner.ID, auth.Grant{Role: auth.Admin, ScopeKind: auth.ScopeSite, ScopeSlug: "x"}, ""); !errors.Is(err, auth.ErrBadRole) {
		t.Errorf("admin restreint à un site : %v", err)
	}

	// invitation d'un nouveau compte, restreinte à un site
	guestMail := mail("invite")
	it, err := s.Invite(ctx, wsID, guestMail, auth.Grant{Role: auth.Editor, ScopeKind: auth.ScopeSite, ScopeSlug: "vigie"}, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	in, exists, err := s.InvitationInfo(ctx, it)
	if err != nil || exists || in.WorkspaceSlug != slug || in.Grant.ScopeSlug != "vigie" {
		t.Fatalf("invitation : %+v %v %v", in, exists, err)
	}
	gtok, guest, err := s.Accept(ctx, it, nil, "Bruno", "mot-de-passe-du-guide")
	if err != nil || gtok == "" {
		t.Fatalf("acceptation : %v", err)
	}
	if _, _, err := s.Accept(ctx, it, nil, "Bruno", "mot-de-passe-du-guide"); !errors.Is(err, auth.ErrBadToken) {
		t.Errorf("invitation réutilisée : %v", err)
	}
	gs, err := s.Grants(ctx, guest.ID, wsID)
	if err != nil || len(gs) != 1 {
		t.Fatalf("rôles de l'invité : %v %v", gs, err)
	}
	if !auth.Allow(false, gs, auth.Access{Action: auth.Edit, Site: "vigie"}) || auth.Allow(false, gs, auth.Access{Action: auth.Edit, Site: "mur"}) {
		t.Error("droits de l'invité")
	}

	// invitation d'un compte existant : seul ce compte, connecté, peut l'accepter
	it2, err := s.Invite(ctx, wsID, guestMail, auth.Grant{Role: auth.Viewer, ScopeKind: auth.ScopeWorkspace}, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Accept(ctx, it2, &owner, "", ""); !errors.Is(err, auth.ErrWrongAccount) {
		t.Errorf("acceptée par un autre compte : %v", err)
	}
	it3, _ := s.Invite(ctx, wsID, guestMail, auth.Grant{Role: auth.Viewer, ScopeKind: auth.ScopeWorkspace}, owner.ID)
	if _, _, err := s.Accept(ctx, it3, &guest, "", ""); err != nil {
		t.Errorf("acceptée par le bon compte : %v", err)
	}
	ms, err := s.Members(ctx, wsID)
	if err != nil || len(ms) != 3 {
		t.Errorf("membres : %d %v", len(ms), err)
	}
	if err := s.Revoke(ctx, wsID, owner.ID, auth.ScopeWorkspace, "", owner.ID); !errors.Is(err, auth.ErrLastOwner) {
		t.Errorf("dernier propriétaire retiré : %v", err)
	}
	wl, err := s.Workspaces(ctx, guest)
	if err != nil || len(wl) != 1 || len(wl[0].Grants) != 2 {
		t.Errorf("espaces de l'invité : %+v %v", wl, err)
	}

	// changement de mot de passe : les anciennes sessions sont fermées
	rt2, _ := s.ResetToken(ctx, owner.ID)
	if _, _, err := s.ResetPassword(ctx, rt2, "nouveau-mot-de-passe"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, tok); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("ancienne session encore valide : %v", err)
	}
	if err := s.Logout(ctx, gtok); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, gtok); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("session après déconnexion : %v", err)
	}
}

// SetPassword (ligne de commande) : nouveau mot de passe, sessions fermées.
func TestSetPassword(t *testing.T) {
	s, _, _ := setup(t)
	ctx := context.Background()
	m := mail("pw")
	u, err := s.CreateUser(ctx, m, "Pia", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPassword(ctx, u.ID, "court"); !errors.Is(err, auth.ErrWeakPassword) {
		t.Errorf("mot de passe faible : %v", err)
	}
	if err := s.SetPassword(ctx, u.ID, "premier-mot-de-passe"); err != nil {
		t.Fatal(err)
	}
	tok, _, err := s.Login(ctx, m, "premier-mot-de-passe")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPassword(ctx, u.ID, "second-mot-de-passe"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, tok); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("session gardée : %v", err)
	}
	if _, _, err := s.Login(ctx, m, "second-mot-de-passe"); err != nil {
		t.Errorf("nouveau mot de passe : %v", err)
	}
	if err := s.SetPassword(ctx, "00000000-0000-0000-0000-000000000000", "un-mot-de-passe-long"); !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("compte inconnu : %v", err)
	}
}

// Invitation vers l'adresse d'un compte désactivé : ErrExists (message prévu), jamais
// l'erreur brute de la base (contrainte d'unicité).
func TestAcceptDisabledAccount(t *testing.T) {
	s, _, slug := setup(t)
	ctx := context.Background()
	wsID, _, err := s.WorkspaceID(ctx, slug)
	if err != nil {
		t.Fatal(err)
	}
	m := mail("off")
	u, err := s.CreateUser(ctx, m, "Off", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetDisabled(ctx, u.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	tok, err := s.Invite(ctx, wsID, m, auth.Grant{Role: auth.Viewer, ScopeKind: auth.ScopeWorkspace}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Accept(ctx, tok, nil, "Off", "un-mot-de-passe-long"); !errors.Is(err, auth.ErrExists) {
		t.Errorf("compte désactivé : %v", err)
	}
}

// Un jeton invalide ne doit déclencher aucun calcul argon2id.
func TestResetBadTokenNoHash(t *testing.T) {
	s, _, _ := setup(t)
	ctx := context.Background()
	before := auth.HashCalls()
	for i := 0; i < 5; i++ {
		if _, _, err := s.ResetPassword(ctx, fmt.Sprintf("jeton-inventé-%d", i), "un-mot-de-passe-solide"); !errors.Is(err, auth.ErrBadToken) {
			t.Fatalf("jeton inventé : %v", err)
		}
	}
	if n := auth.HashCalls() - before; n != 0 {
		t.Fatalf("%d hachages pour des jetons invalides", n)
	}
}

// Une réinitialisation révoque les autres liens encore valides du compte ; la purge
// supprime les jetons morts.
func TestResetRevokesOtherLinks(t *testing.T) {
	s, p, _ := setup(t)
	ctx := context.Background()
	u, err := s.CreateUser(ctx, mail("Revoque"), "Rémi", false)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.ResetToken(ctx, u.ID)
	b, _ := s.ResetToken(ctx, u.ID)
	if _, _, err := s.ResetPassword(ctx, a, "un-mot-de-passe-solide"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ResetPassword(ctx, b, "un-autre-mot-de-passe"); !errors.Is(err, auth.ErrBadToken) {
		t.Fatalf("second lien encore valide : %v", err)
	}
	if _, err := p.Exec(ctx, `UPDATE password_resets SET expires_at = now() - interval '1 hour' WHERE user_id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM password_resets WHERE user_id = $1`, u.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("liens restants après purge : %d %v", n, err)
	}
}
