package auth

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Durées de validité.
const (
	SessionTTL    = 30 * 24 * time.Hour
	InvitationTTL = 7 * 24 * time.Hour
	ResetTTL      = 2 * time.Hour
)

// Erreurs.
var (
	ErrBadLogin     = i18n.New("adresse ou mot de passe incorrect")
	ErrNoSession    = i18n.New("session absente ou expirée")
	ErrBadToken     = i18n.New("lien invalide, expiré ou déjà utilisé")
	ErrExists       = i18n.New("ce compte existe déjà")
	ErrNotFound     = i18n.New("introuvable")
	ErrBadEmail     = i18n.New("adresse e-mail invalide")
	ErrBadName      = i18n.New("nom invalide (1 à 80 caractères)")
	ErrLastOwner    = i18n.New("l'espace doit garder au moins un propriétaire")
	ErrBadRole      = i18n.New("rôle ou portée invalide")
	ErrWrongAccount = i18n.New("cette invitation est destinée à une autre adresse")
)

// User : un compte.
type User struct {
	ID           string
	Email        string
	Name         string
	ServiceAdmin bool
}

// Service : comptes et rôles en base.
type Service struct{ pool *pgxpool.Pool }

// New : service sur la base pool (schéma : pgstore.Migrate).
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// token : jeton aléatoire (pour le lien ou le cookie) et son empreinte (pour la base).
func token() (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, digest(t), nil
}

func digest(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

// NormEmail vérifie et normalise une adresse (minuscules, espaces retirés).
func NormEmail(e string) (string, error) {
	e = strings.ToLower(strings.TrimSpace(e))
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || len(e) > 254 {
		return "", ErrBadEmail
	}
	return e, nil
}

func normName(n string) (string, error) {
	n = strings.Join(strings.Fields(n), " ")
	if n == "" || utf8.RuneCountInString(n) > 80 {
		return "", ErrBadName
	}
	return n, nil
}

func uniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// CreateUser crée un compte sans mot de passe (à choisir par ResetToken).
func (s *Service) CreateUser(ctx context.Context, email, name string, serviceAdmin bool) (User, error) {
	email, err := NormEmail(email)
	if err != nil {
		return User{}, err
	}
	if name, err = normName(name); err != nil {
		return User{}, err
	}
	u := User{Email: email, Name: name, ServiceAdmin: serviceAdmin}
	err = s.pool.QueryRow(ctx, `INSERT INTO users (email, name, service_admin) VALUES ($1, $2, $3) RETURNING id::text`, email, name, serviceAdmin).Scan(&u.ID)
	if uniqueViolation(err) {
		return User{}, ErrExists
	}
	return u, err
}

// UserByEmail : le compte d'une adresse.
func (s *Service) UserByEmail(ctx context.Context, email string) (User, error) {
	email, err := NormEmail(email)
	if err != nil {
		return User{}, err
	}
	var u User
	err = s.pool.QueryRow(ctx, `SELECT id::text, email, name, service_admin FROM users WHERE email = $1 AND disabled_at IS NULL`, email).
		Scan(&u.ID, &u.Email, &u.Name, &u.ServiceAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// Login vérifie adresse et mot de passe et ouvre une session ; renvoie le jeton du
// cookie. Durée identique que le compte existe ou non.
func (s *Service) Login(ctx context.Context, email, pw string) (string, User, error) {
	var u User
	var hash *string
	e, _ := NormEmail(email)
	err := s.pool.QueryRow(ctx, `SELECT id::text, email, name, service_admin, password_hash FROM users WHERE email = $1 AND disabled_at IS NULL`, e).
		Scan(&u.ID, &u.Email, &u.Name, &u.ServiceAdmin, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", User{}, err
	}
	h := dummyHash
	if err == nil && hash != nil {
		h = *hash
	}
	ok, cerr := CheckPassword(h, pw)
	if err != nil || hash == nil || cerr != nil || !ok {
		return "", User{}, ErrBadLogin
	}
	t, err := s.openSession(ctx, u.ID)
	if err != nil {
		return "", User{}, err
	}
	s.Audit(ctx, "", u.ID, "login", "")
	return t, u, nil
}

func (s *Service) openSession(ctx context.Context, userID string) (string, error) {
	t, h, err := token()
	if err != nil {
		return "", err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, h, userID, time.Now().Add(SessionTTL))
	return t, err
}

// Session : le compte d'un jeton de session valide.
func (s *Service) Session(ctx context.Context, tok string) (User, error) {
	if tok == "" || len(tok) > 100 {
		return User{}, ErrNoSession
	}
	var u User
	err := s.pool.QueryRow(ctx, `SELECT u.id::text, u.email, u.name, u.service_admin FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND u.disabled_at IS NULL`, digest(tok)).Scan(&u.ID, &u.Email, &u.Name, &u.ServiceAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSession
	}
	return u, err
}

// Logout ferme la session.
func (s *Service) Logout(ctx context.Context, tok string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, digest(tok))
	return err
}

// ResetToken : lien de choix (ou de changement) du mot de passe d'un compte.
func (s *Service) ResetToken(ctx context.Context, userID string) (string, error) {
	t, h, err := token()
	if err != nil {
		return "", err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, h, userID, time.Now().Add(ResetTTL))
	return t, err
}

// ResetPassword applique un lien de réinitialisation : nouveau mot de passe, toutes
// les sessions du compte fermées, nouvelle session ouverte (jeton renvoyé).
func (s *Service) ResetPassword(ctx context.Context, tok, pw string) (string, User, error) {
	// le jeton est contrôlé avant le calcul argon2id (coûteux) : un jeton inventé ne coûte qu'une lecture
	var ok bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM password_resets WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now())`,
		digest(tok)).Scan(&ok); err != nil {
		return "", User{}, err
	}
	if !ok {
		return "", User{}, ErrBadToken
	}
	hash, err := HashPassword(pw)
	if err != nil {
		return "", User{}, err
	}
	var u User
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var uid string
		err := tx.QueryRow(ctx, `UPDATE password_resets SET used_at = now() WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now() RETURNING user_id::text`,
			digest(tok)).Scan(&uid)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBadToken
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1 AND disabled_at IS NULL RETURNING id::text, email, name, service_admin`, uid, hash).
			Scan(&u.ID, &u.Email, &u.Name, &u.ServiceAdmin); err != nil {
			return ErrBadToken
		}
		// les autres liens de réinitialisation encore valides du compte tombent avec celui-ci
		if _, err := tx.Exec(ctx, `UPDATE password_resets SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`, uid); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, uid)
		return err
	})
	if err != nil {
		return "", User{}, err
	}
	t, err := s.openSession(ctx, u.ID)
	s.Audit(ctx, "", u.ID, "password", "")
	return t, u, err
}

// Purge supprime les jetons morts : liens de réinitialisation et invitations expirés ou
// utilisés, sessions expirées. Renvoie le nombre de lignes supprimées.
func (s *Service) Purge(ctx context.Context) (int64, error) {
	var n int64
	for _, q := range []string{
		`DELETE FROM password_resets WHERE used_at IS NOT NULL OR expires_at < now()`,
		`DELETE FROM invitations WHERE used_at IS NOT NULL OR expires_at < now()`,
		`DELETE FROM sessions WHERE expires_at < now()`,
	} {
		tag, err := s.pool.Exec(ctx, q)
		if err != nil {
			return n, err
		}
		n += tag.RowsAffected()
	}
	return n, nil
}

// ---- espaces et rôles ----

// Workspace : un espace vu par un compte.
type Workspace struct {
	ID, Slug, Name string
	Grants         []Grant
}

// WorkspaceID : identifiant d'un espace par son slug.
func (s *Service) WorkspaceID(ctx context.Context, slug string) (string, string, error) {
	var id, name string
	err := s.pool.QueryRow(ctx, `SELECT id::text, name FROM workspaces WHERE slug = $1`, slug).Scan(&id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return id, name, err
}

// Grants : les rôles d'un compte dans un espace.
func (s *Service) Grants(ctx context.Context, userID, wsID string) ([]Grant, error) {
	rows, err := s.pool.Query(ctx, `SELECT role, scope_kind, scope_slug FROM memberships WHERE user_id = $1 AND workspace_id = $2`, userID, wsID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Grant, error) {
		var g Grant
		var role string
		err := r.Scan(&role, &g.ScopeKind, &g.ScopeSlug)
		g.Role = Role(role)
		return g, err
	})
}

// Workspaces : les espaces d'un compte (tous pour un administrateur du service).
func (s *Service) Workspaces(ctx context.Context, u User) ([]Workspace, error) {
	q := `SELECT w.id::text, w.slug, w.name FROM workspaces w
		WHERE $2 OR EXISTS (SELECT 1 FROM memberships m WHERE m.workspace_id = w.id AND m.user_id = $1) ORDER BY w.name`
	rows, err := s.pool.Query(ctx, q, u.ID, u.ServiceAdmin)
	if err != nil {
		return nil, err
	}
	ws, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Workspace, error) {
		var w Workspace
		return w, r.Scan(&w.ID, &w.Slug, &w.Name)
	})
	if err != nil {
		return nil, err
	}
	for i := range ws {
		if ws[i].Grants, err = s.Grants(ctx, u.ID, ws[i].ID); err != nil {
			return nil, err
		}
	}
	return ws, nil
}

func validGrant(g Grant) error {
	if !g.Role.Valid() {
		return ErrBadRole
	}
	switch g.ScopeKind {
	case ScopeWorkspace:
		if g.ScopeSlug != "" {
			return ErrBadRole
		}
	case ScopeTopo, ScopeSite:
		if g.ScopeSlug == "" || len(g.ScopeSlug) > 100 || g.Role.AtLeast(Admin) {
			return ErrBadRole // administrer se fait sur l'espace entier
		}
	default:
		return ErrBadRole
	}
	return nil
}

// Member : un rôle d'un compte dans un espace.
type Member struct {
	User
	Grant
}

// Members : les membres d'un espace, par nom.
func (s *Service) Members(ctx context.Context, wsID string) ([]Member, error) {
	rows, err := s.pool.Query(ctx, `SELECT u.id::text, u.email, u.name, u.service_admin, m.role, m.scope_kind, m.scope_slug
		FROM memberships m JOIN users u ON u.id = m.user_id WHERE m.workspace_id = $1 ORDER BY u.name, m.scope_kind, m.scope_slug`, wsID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Member, error) {
		var m Member
		var role string
		err := r.Scan(&m.ID, &m.Email, &m.Name, &m.ServiceAdmin, &role, &m.ScopeKind, &m.ScopeSlug)
		m.Role = Role(role)
		return m, err
	})
}

// Grant donne (ou change) un rôle à un compte ; by : auteur (journal).
func (s *Service) Grant(ctx context.Context, wsID, userID string, g Grant, by string) error {
	if err := validGrant(g); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO memberships (workspace_id, user_id, role, scope_kind, scope_slug) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (workspace_id, user_id, scope_kind, scope_slug) DO UPDATE SET role = $3`, wsID, userID, string(g.Role), g.ScopeKind, g.ScopeSlug); err != nil {
			return err
		}
		if err := keepOwner(ctx, tx, wsID); err != nil {
			return err
		}
		return audit(ctx, tx, wsID, by, "grant", fmt.Sprintf("%s %s %s:%s", userID, g.Role, g.ScopeKind, g.ScopeSlug))
	})
}

// Revoke retire un rôle.
func (s *Service) Revoke(ctx context.Context, wsID, userID string, scopeKind, scopeSlug, by string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ct, err := tx.Exec(ctx, `DELETE FROM memberships WHERE workspace_id = $1 AND user_id = $2 AND scope_kind = $3 AND scope_slug = $4`, wsID, userID, scopeKind, scopeSlug)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return ErrNotFound
		}
		if err := keepOwner(ctx, tx, wsID); err != nil {
			return err
		}
		return audit(ctx, tx, wsID, by, "revoke", fmt.Sprintf("%s %s:%s", userID, scopeKind, scopeSlug))
	})
}

// keepOwner : un espace qui avait des propriétaires en garde au moins un.
func keepOwner(ctx context.Context, tx pgx.Tx, wsID string) error {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM memberships WHERE workspace_id = $1 AND role = 'owner' AND scope_kind = 'workspace'`, wsID).Scan(&n); err != nil {
		return err
	}
	var members int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM memberships WHERE workspace_id = $1`, wsID).Scan(&members); err != nil {
		return err
	}
	if n == 0 && members > 0 {
		return ErrLastOwner
	}
	return nil
}

// ---- invitations ----

// Invitation : une invitation en attente.
type Invitation struct {
	WorkspaceID, WorkspaceSlug, WorkspaceName string
	Email                                     string
	Grant                                     Grant
	Expires                                   time.Time
}

// Invite crée une invitation et renvoie le jeton du lien.
func (s *Service) Invite(ctx context.Context, wsID, email string, g Grant, by string) (string, error) {
	email, err := NormEmail(email)
	if err != nil {
		return "", err
	}
	if err := validGrant(g); err != nil {
		return "", err
	}
	t, h, err := token()
	if err != nil {
		return "", err
	}
	var byID *string
	if by != "" {
		byID = &by
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO invitations (token_hash, workspace_id, email, role, scope_kind, scope_slug, invited_by, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, h, wsID, email, string(g.Role), g.ScopeKind, g.ScopeSlug, byID, time.Now().Add(InvitationTTL)); err != nil {
			return err
		}
		return audit(ctx, tx, wsID, by, "invite", email+" "+string(g.Role))
	})
	return t, err
}

// InvitationInfo décrit une invitation valide (page d'acceptation).
func (s *Service) InvitationInfo(ctx context.Context, tok string) (Invitation, bool, error) {
	var in Invitation
	var role string
	err := s.pool.QueryRow(ctx, `SELECT w.id::text, w.slug, w.name, i.email, i.role, i.scope_kind, i.scope_slug, i.expires_at
		FROM invitations i JOIN workspaces w ON w.id = i.workspace_id
		WHERE i.token_hash = $1 AND i.used_at IS NULL AND i.expires_at > now()`, digest(tok)).
		Scan(&in.WorkspaceID, &in.WorkspaceSlug, &in.WorkspaceName, &in.Email, &role, &in.Grant.ScopeKind, &in.Grant.ScopeSlug, &in.Expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invitation{}, false, ErrBadToken
	}
	if err != nil {
		return Invitation{}, false, err
	}
	in.Grant.Role = Role(role)
	var exists bool
	err = s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE email = $1)`, in.Email).Scan(&exists)
	return in, exists, err
}

// Accept utilise une invitation. Compte inexistant : il est créé avec name et pw.
// Compte existant : current doit être ce compte (connecté). Renvoie le jeton d'une
// nouvelle session quand le compte vient d'être créé.
func (s *Service) Accept(ctx context.Context, tok string, current *User, name, pw string) (string, User, error) {
	var u User
	var sess string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var in Invitation
		var role string
		err := tx.QueryRow(ctx, `UPDATE invitations SET used_at = now() WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
			RETURNING workspace_id::text, email, role, scope_kind, scope_slug`, digest(tok)).Scan(&in.WorkspaceID, &in.Email, &role, &in.Grant.ScopeKind, &in.Grant.ScopeSlug)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBadToken
		}
		if err != nil {
			return err
		}
		in.Grant.Role = Role(role)
		err = tx.QueryRow(ctx, `SELECT id::text, email, name, service_admin FROM users WHERE email = $1 AND disabled_at IS NULL`, in.Email).
			Scan(&u.ID, &u.Email, &u.Name, &u.ServiceAdmin)
		switch {
		case err == nil:
			if current == nil || current.ID != u.ID {
				return ErrWrongAccount
			}
		case errors.Is(err, pgx.ErrNoRows):
			if name, err = normName(name); err != nil {
				return err
			}
			hash, err := HashPassword(pw)
			if err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `INSERT INTO users (email, name, password_hash) VALUES ($1, $2, $3) RETURNING id::text, email, name, service_admin`,
				in.Email, name, hash).Scan(&u.ID, &u.Email, &u.Name, &u.ServiceAdmin); err != nil {
				if uniqueViolation(err) { // compte désactivé de cette adresse : il existe, mais ne peut pas accepter
					return ErrExists
				}
				return err
			}
			t, h, err := token()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, h, u.ID, time.Now().Add(SessionTTL)); err != nil {
				return err
			}
			sess = t
		default:
			return err
		}
		// un rôle déjà plus fort sur la même portée n'est pas abaissé
		if _, err := tx.Exec(ctx, `INSERT INTO memberships (workspace_id, user_id, role, scope_kind, scope_slug) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (workspace_id, user_id, scope_kind, scope_slug) DO UPDATE SET role = CASE
			  WHEN array_position(ARRAY['viewer','editor','admin','owner'], EXCLUDED.role) > array_position(ARRAY['viewer','editor','admin','owner'], memberships.role)
			  THEN EXCLUDED.role ELSE memberships.role END`,
			in.WorkspaceID, u.ID, string(in.Grant.Role), in.Grant.ScopeKind, in.Grant.ScopeSlug); err != nil {
			return err
		}
		return audit(ctx, tx, in.WorkspaceID, u.ID, "accept", in.Email)
	})
	return sess, u, err
}

// ---- journal ----

func audit(ctx context.Context, tx pgx.Tx, wsID, userID, action, target string) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_log (workspace_id, user_id, action, target) VALUES (NULLIF($1, '')::uuid, NULLIF($2, '')::uuid, $3, $4)`,
		wsID, userID, action, target)
	return err
}

// Audit inscrit une action au journal (erreur ignorée : le journal ne bloque rien).
func (s *Service) Audit(ctx context.Context, wsID, userID, action, target string) {
	_, _ = s.pool.Exec(ctx, `INSERT INTO audit_log (workspace_id, user_id, action, target) VALUES (NULLIF($1, '')::uuid, NULLIF($2, '')::uuid, $3, $4)`,
		wsID, userID, action, target)
}

// ---- administration du service ----

// UserRow : un compte vu par l'administrateur du service.
type UserRow struct {
	User
	Disabled bool
	Spaces   int
}

// Users : tous les comptes, par nom.
func (s *Service) Users(ctx context.Context) ([]UserRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT u.id::text, u.email, u.name, u.service_admin, u.disabled_at IS NOT NULL,
		(SELECT count(DISTINCT workspace_id) FROM memberships m WHERE m.user_id = u.id) FROM users u ORDER BY u.name, u.email`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (UserRow, error) {
		var x UserRow
		return x, r.Scan(&x.ID, &x.Email, &x.Name, &x.ServiceAdmin, &x.Disabled, &x.Spaces)
	})
}

// SetDisabled désactive (ou réactive) un compte ; désactivé, ses sessions sont fermées.
func (s *Service) SetDisabled(ctx context.Context, userID string, disabled bool, by string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ct, err := tx.Exec(ctx, `UPDATE users SET disabled_at = CASE WHEN $2 THEN now() ELSE NULL END WHERE id = $1`, userID, disabled)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return ErrNotFound
		}
		if disabled {
			if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
				return err
			}
		}
		return audit(ctx, tx, "", by, map[bool]string{true: "disable", false: "enable"}[disabled], userID)
	})
}

// SetPassword fixe le mot de passe d'un compte (ligne de commande de l'administrateur ;
// environnement de développement) ; ses sessions sont fermées.
func (s *Service) SetPassword(ctx context.Context, userID, pw string) error {
	hash, err := HashPassword(pw)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ct, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, userID, hash)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
			return err
		}
		return audit(ctx, tx, "", "", "password", userID)
	})
}
