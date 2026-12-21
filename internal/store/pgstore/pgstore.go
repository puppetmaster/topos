// Package pgstore : store.Store sur PostgreSQL (service hébergé, docs/hebergement.md
// § 4). Un Store est un espace (table workspaces) ; ses documents texte sont en base,
// ses binaires (photos…) dans un blob.Store (S3) adressé par empreinte. La version
// d'un document est une date en nanosecondes strictement croissante : le miroir local
// la pose comme date de modification (store/mirror).
//
// Chaque écriture est une transaction : contrôle de version (SELECT … FOR UPDATE),
// écriture, révision (historique), puis NOTIFY topo_doc au commit pour les autres
// instances. Réservé à cmd/croquis-host : cmd/croquis n'importe jamais ce paquet.
package pgstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/blob"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate applique les migrations du schéma (goose, embarquées dans le binaire).
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, sub)
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}

// ErrNoWorkspace : espace inconnu.
var ErrNoWorkspace = errors.New("espace inconnu")

// Channel : canal NOTIFY des écritures ; charge utile JSON Notice.
const Channel = "topo_doc"

// Notice : une écriture faite par une instance. Path "" : plusieurs documents
// (renommage, suppression de dossier) : resynchroniser tout l'espace.
type Notice struct {
	Workspace string `json:"ws"`
	Path      string `json:"path"`
	Version   string `json:"v"`
}

// CreateWorkspace crée un espace (slug : minuscules, chiffres, tirets).
func CreateWorkspace(ctx context.Context, pool *pgxpool.Pool, slug, name string) error {
	_, err := pool.Exec(ctx, `INSERT INTO workspaces (slug, name) VALUES ($1, $2)`, slug, name)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return fmt.Errorf("espace %q : %w", slug, store.ErrExists)
	}
	return err
}

// Store : un espace en base.
type Store struct {
	pool            *pgxpool.Pool
	tx              pgx.Tx // non nul : dans Tx
	ws              string // id de l'espace
	slug            string
	blobs           blob.Store
	pendingBlobKeys *[]string
}

// Open ouvre l'espace slug ; blobs reçoit les binaires (nil : en base, table blob_data).
func Open(ctx context.Context, pool *pgxpool.Pool, slug string, blobs blob.Store) (*Store, error) {
	var id string
	err := pool.QueryRow(ctx, `SELECT id::text FROM workspaces WHERE slug = $1`, slug).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w : %s", ErrNoWorkspace, slug)
	}
	if err != nil {
		return nil, err
	}
	if blobs == nil {
		blobs = NewBlobs(pool) // sans stockage objet : binaires en base (blob_data)
	}
	return &Store{pool: pool, ws: id, slug: slug, blobs: blobs}, nil
}

// ID : identifiant de l'espace (celui des Notice).
func (s *Store) ID() string { return s.ws }

// binary : documents rangés dans le stockage objet.
var binaryExt = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".gif": "image/gif",
	".pdf": "application/pdf", ".ttf": "font/ttf", ".otf": "font/otf", ".woff": "font/woff", ".woff2": "font/woff2",
}

func binaryType(p string) (string, bool) {
	t, ok := binaryExt[strings.ToLower(path.Ext(p))]
	return t, ok
}

// run exécute fn dans la transaction courante, ou dans une nouvelle.
func (s *Store) run(ctx context.Context, fn func(tx pgx.Tx) error) error {
	if s.tx != nil {
		return fn(s.tx)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Sérialise les écritures standalone d'un même espace. Tx prend déjà ce
		// verrou à son entrée, avant d'appeler les méthodes du Store.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, s.ws); err != nil {
			return err
		}
		return fn(tx)
	})
}

func ver(n int64) store.Version { return store.Version(strconv.FormatInt(n, 10)) }

func next(old int64) int64 {
	n := time.Now().UnixNano()
	if n <= old {
		n = old + 1
	}
	return n
}

func (s *Store) notify(ctx context.Context, tx pgx.Tx, p string, v store.Version) error {
	b, _ := json.Marshal(Notice{Workspace: s.ws, Path: p, Version: string(v)})
	_, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, Channel, string(b))
	return err
}

// isDir : dossier explicite ou préfixe d'un document.
func (s *Store) isDir(ctx context.Context, tx pgx.Tx, p string) (bool, error) {
	if p == "" {
		return true, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM dirs WHERE workspace_id = $1 AND path = $2)
		OR EXISTS (SELECT 1 FROM documents WHERE workspace_id = $1 AND starts_with(path, $3))`, s.ws, p, p+"/").Scan(&ok)
	return ok, err
}

func parent(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

// keepParent : un dossier vidé reste (comme sur disque).
func (s *Store) keepParent(ctx context.Context, tx pgx.Tx, p string) error {
	if d := parent(p); d != "" {
		_, err := tx.Exec(ctx, `INSERT INTO dirs (workspace_id, path) VALUES ($1, $2) ON CONFLICT DO NOTHING`, s.ws, d)
		return err
	}
	return nil
}

func (s *Store) Read(ctx context.Context, p string) ([]byte, store.Version, error) {
	p, err := store.CleanPath(p, false)
	if err != nil {
		return nil, "", err
	}
	q := s.querier()
	var data []byte
	var key *string
	var v int64
	err = q.QueryRow(ctx, `SELECT data, blob_key, version FROM documents WHERE workspace_id = $1 AND path = $2`, s.ws, p).Scan(&data, &key, &v)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", store.ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	if key != nil {
		if data, err = s.blobs.Get(ctx, *key); err != nil {
			return nil, "", fmt.Errorf("binaire de %s : %w", p, err)
		}
	}
	return data, ver(v), nil
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (s *Store) querier() querier {
	if s.tx != nil {
		return s.tx
	}
	return s.pool
}

func (s *Store) Write(ctx context.Context, p string, data []byte, base store.Version) (store.Version, error) {
	p, err := store.CleanPath(p, false)
	if err != nil {
		return "", err
	}
	var key *string
	var localPending []string
	pendingKeys := &localPending
	if s.pendingBlobKeys != nil {
		pendingKeys = s.pendingBlobKeys
	}
	var out store.Version
	err = s.run(ctx, func(tx pgx.Tx) error {
		var old []byte
		var oldKey *string
		var oldV int64
		err := tx.QueryRow(ctx, `SELECT data, blob_key, version FROM documents WHERE workspace_id = $1 AND path = $2 FOR UPDATE`,
			s.ws, p).Scan(&old, &oldKey, &oldV)
		exists := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !exists {
			if d, err := s.isDir(ctx, tx, p); err != nil {
				return err
			} else if d {
				return store.ErrExists
			}
		}
		switch {
		case base == store.Absent && exists:
			return store.ErrExists
		case base != store.Absent && base != store.Any && (!exists || ver(oldV) != base):
			return store.ErrConflict
		}
		if _, ok := binaryType(p); ok && s.blobs != nil {
			sum := sha256.Sum256(data)
			k := s.ws + "/" + hex.EncodeToString(sum[:])
			if oldKey != nil && k == *oldKey {
				key = oldKey
			} else {
				key = &k
			}
		}
		if exists && ((key == nil && oldKey == nil && bytes.Equal(old, data)) || (key != nil && oldKey != nil && *key == *oldKey)) {
			out = ver(oldV)
			return nil
		}
		// quota de l'espace : taille totale des documents après l'écriture
		var used, quota int64
		if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT sum(size) FROM documents WHERE workspace_id = $1), 0), quota_bytes
			FROM workspaces WHERE id = $1`, s.ws).Scan(&used, &quota); err != nil {
			return err
		}
		var oldSize int64
		if exists {
			oldSize = int64(len(old))
			if oldKey != nil {
				_ = tx.QueryRow(ctx, `SELECT size FROM documents WHERE workspace_id = $1 AND path = $2`, s.ws, p).Scan(&oldSize)
			}
		}
		if grow := int64(len(data)) - oldSize; grow > 0 && used+grow > quota {
			return store.ErrQuota
		}
		if ct, ok := binaryType(p); ok && s.blobs != nil {
			if oldKey == nil || *key != *oldKey {
				if err := s.blobs.Put(ctx, *key, data, ct); err != nil {
					return err
				}
				*pendingKeys = append(*pendingKeys, *key)
			}
		}
		n := next(oldV)
		var stored []byte
		if key == nil {
			stored = data
			if stored == nil {
				stored = []byte{}
			}
		}
		meta := []byte("{}")
		if key == nil {
			if m := metaOf(p, data); m != nil {
				meta = m
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO documents (workspace_id, path, version, data, blob_key, size, meta, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, now())
			ON CONFLICT (workspace_id, path) DO UPDATE SET version = $3, data = $4, blob_key = $5, size = $6, meta = $7, updated_at = now()`,
			s.ws, p, n, stored, key, len(data), meta); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO revisions (workspace_id, path, version, data, blob_key) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT DO NOTHING`, s.ws, p, n, stored, key); err != nil {
			return err
		}
		out = ver(n)
		return s.notify(ctx, tx, p, out)
	})
	if err != nil && s.tx == nil {
		for _, key := range *pendingKeys {
			s.cleanupBlob(ctx, key)
		}
	}
	return out, err
}

func (s *Store) cleanupBlob(ctx context.Context, key string) {
	ctx = context.WithoutCancel(ctx)
	_ = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, s.ws); err != nil {
			return err
		}
		// un binaire que seule une révision désigne (contenu remplacé depuis) reste : il
		// sert à relire cette version
		var referenced bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM documents WHERE blob_key = $1)
			OR EXISTS (SELECT 1 FROM revisions WHERE blob_key = $1)`, key).Scan(&referenced); err != nil || referenced {
			return err
		}
		return s.blobs.Delete(ctx, key)
	})
}

func (s *Store) Delete(ctx context.Context, p string, base store.Version) error {
	p, err := store.CleanPath(p, false)
	if err != nil {
		return err
	}
	return s.run(ctx, func(tx pgx.Tx) error {
		var v int64
		err := tx.QueryRow(ctx, `SELECT version FROM documents WHERE workspace_id = $1 AND path = $2 FOR UPDATE`, s.ws, p).Scan(&v)
		if errors.Is(err, pgx.ErrNoRows) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		if base != store.Any && ver(v) != base {
			return store.ErrConflict
		}
		if _, err := tx.Exec(ctx, `DELETE FROM documents WHERE workspace_id = $1 AND path = $2`, s.ws, p); err != nil {
			return err
		}
		n := next(v)
		if _, err := tx.Exec(ctx, `INSERT INTO revisions (workspace_id, path, version) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, s.ws, p, n); err != nil {
			return err
		}
		if err := s.keepParent(ctx, tx, p); err != nil {
			return err
		}
		return s.notify(ctx, tx, p, "")
	})
}

func (s *Store) Rename(ctx context.Context, from, to string) error {
	from, err := store.CleanPath(from, false)
	if err != nil {
		return err
	}
	if to, err = store.CleanPath(to, false); err != nil {
		return err
	}
	if store.Within(from, to) {
		return fmt.Errorf("%w : %s déplacé dans lui-même", store.ErrBadPath, from)
	}
	return s.run(ctx, func(tx pgx.Tx) error {
		var isDoc bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM documents WHERE workspace_id = $1 AND path = $2)`, s.ws, from).Scan(&isDoc); err != nil {
			return err
		}
		isDir, err := s.isDir(ctx, tx, from)
		if err != nil {
			return err
		}
		if !isDoc && !isDir {
			return store.ErrNotFound
		}
		var toDoc bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM documents WHERE workspace_id = $1 AND path = $2)`, s.ws, to).Scan(&toDoc); err != nil {
			return err
		}
		toDir, err := s.isDir(ctx, tx, to)
		if err != nil {
			return err
		}
		if toDoc || toDir {
			return store.ErrExists
		}
		if ok, err := s.isDir(ctx, tx, parent(to)); err != nil {
			return err
		} else if !ok {
			return store.ErrNotFound
		}
		// préfixe remplacé : la version des documents ne change pas
		for _, t := range []string{"documents", "dirs"} {
			if _, err := tx.Exec(ctx, `UPDATE `+t+` SET path = $3 || substr(path, length($2) + 1)
				WHERE workspace_id = $1 AND (path = $2 OR starts_with(path, $2 || '/'))`, s.ws, from, to); err != nil {
				return err
			}
		}
		if err := s.keepParent(ctx, tx, from); err != nil {
			return err
		}
		return s.notify(ctx, tx, "", "")
	})
}

func (s *Store) RemoveAll(ctx context.Context, dir string) error {
	dir, err := store.CleanPath(dir, false)
	if err != nil {
		return err
	}
	return s.run(ctx, func(tx pgx.Tx) error {
		for _, t := range []string{"documents", "dirs"} {
			if _, err := tx.Exec(ctx, `DELETE FROM `+t+` WHERE workspace_id = $1 AND (path = $2 OR starts_with(path, $2 || '/'))`, s.ws, dir); err != nil {
				return err
			}
		}
		return s.notify(ctx, tx, "", "")
	})
}

func (s *Store) Mkdir(ctx context.Context, dir string) error {
	dir, err := store.CleanPath(dir, false)
	if err != nil {
		return err
	}
	return s.run(ctx, func(tx pgx.Tx) error {
		var ps []string
		for d := dir; d != ""; d = parent(d) {
			ps = append(ps, d)
		}
		var blocked bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM documents WHERE workspace_id = $1 AND path = ANY($2))`, s.ws, ps).Scan(&blocked); err != nil {
			return err
		}
		if blocked {
			return store.ErrExists
		}
		_, err := tx.Exec(ctx, `INSERT INTO dirs (workspace_id, path) SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING`, s.ws, ps)
		return err
	})
}

func (s *Store) List(ctx context.Context, dir string) ([]store.Entry, error) {
	dir, err := store.CleanPath(dir, true)
	if err != nil {
		return nil, err
	}
	pre := ""
	if dir != "" {
		pre = dir + "/"
	}
	q := s.querier()
	seen := map[string]store.Entry{}
	child := func(k string) (string, bool) {
		rest := k[len(pre):]
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			return rest[:i], true
		}
		return rest, false
	}
	rows, err := q.Query(ctx, `SELECT path, version, size FROM documents WHERE workspace_id = $1 AND starts_with(path, $2)`, s.ws, pre)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p string
		var v, size int64
		if err := rows.Scan(&p, &v, &size); err != nil {
			rows.Close()
			return nil, err
		}
		if n, sub := child(p); sub {
			seen[n] = store.Entry{Name: n, Dir: true}
		} else {
			seen[n] = store.Entry{Name: n, Size: size, Version: ver(v)}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `SELECT path FROM dirs WHERE workspace_id = $1 AND starts_with(path, $2)`, s.ws, pre)
	if err != nil {
		return nil, err
	}
	explicit := false
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return nil, err
		}
		if n, _ := child(p); n != "" {
			if _, ok := seen[n]; !ok {
				seen[n] = store.Entry{Name: n, Dir: true}
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if dir != "" && len(seen) == 0 {
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM dirs WHERE workspace_id = $1 AND path = $2)`, s.ws, dir).Scan(&explicit); err != nil {
			return nil, err
		}
		if !explicit {
			return nil, store.ErrNotFound
		}
	}
	out := make([]store.Entry, 0, len(seen))
	for _, e := range seen {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Tx : vraie transaction ; tout est annulé si fn échoue.
func (s *Store) Tx(ctx context.Context, fn func(store.Store) error) error {
	if s.tx != nil {
		return fn(s)
	}
	var pending []string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// sérialise les Tx d'un même espace (verrou consultatif, levé au commit)
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, s.ws); err != nil {
			return err
		}
		c := *s
		c.tx = tx
		c.pendingBlobKeys = &pending
		return fn(&c)
	})
	if err != nil {
		for _, key := range pending {
			s.cleanupBlob(ctx, key)
		}
	}
	return err
}

// Listen appelle fn pour chaque écriture notifiée (toutes instances, tous espaces)
// jusqu'à l'annulation de ctx. Une connexion du pool lui est réservée.
func Listen(ctx context.Context, pool *pgxpool.Pool, fn func(Notice)) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "LISTEN "+Channel); err != nil {
		return err
	}
	for {
		n, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var no Notice
		if json.Unmarshal([]byte(n.Payload), &no) == nil {
			fn(no)
		}
	}
}

var _ store.Store = (*Store)(nil)

// Blobs : binaires en base (table blob_data), quand aucun stockage objet n'est configuré.
type Blobs struct{ pool *pgxpool.Pool }

type blobMemReader struct {
	*bytes.Reader
}

func (*blobMemReader) Close() error { return nil }

// NewBlobs : binaires dans la base pool.
func NewBlobs(pool *pgxpool.Pool) *Blobs { return &Blobs{pool: pool} }

func (b *Blobs) Put(ctx context.Context, key string, data []byte, _ string) error {
	if data == nil {
		data = []byte{}
	}
	_, err := b.pool.Exec(ctx, `INSERT INTO blob_data (key, data) VALUES ($1, $2) ON CONFLICT (key) DO UPDATE SET data = $2`, key, data)
	return err
}

func (b *Blobs) Get(ctx context.Context, key string) ([]byte, error) {
	var d []byte
	err := b.pool.QueryRow(ctx, `SELECT data FROM blob_data WHERE key = $1`, key).Scan(&d)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, blob.ErrNotFound
	}
	return d, err
}

func (b *Blobs) Open(ctx context.Context, key string) (blob.ReadSeekCloser, int64, error) {
	d, err := b.Get(ctx, key)
	if err != nil {
		return nil, 0, err
	}
	r := &blobMemReader{Reader: bytes.NewReader(d)}
	return r, int64(len(d)), nil
}

func (b *Blobs) Delete(ctx context.Context, key string) error {
	_, err := b.pool.Exec(ctx, `DELETE FROM blob_data WHERE key = $1`, key)
	return err
}

var _ blob.Store = (*Blobs)(nil)

// Usage : place occupée et quota d'un espace (octets).
func Usage(ctx context.Context, pool *pgxpool.Pool, wsID string) (used, quota int64, err error) {
	err = pool.QueryRow(ctx, `SELECT coalesce((SELECT sum(size) FROM documents WHERE workspace_id = $1), 0), quota_bytes
		FROM workspaces WHERE id = $1`, wsID).Scan(&used, &quota)
	return used, quota, err
}

// SetQuota change le quota d'un espace (octets).
func SetQuota(ctx context.Context, pool *pgxpool.Pool, slug string, quota int64) error {
	ct, err := pool.Exec(ctx, `UPDATE workspaces SET quota_bytes = $2 WHERE slug = $1`, slug, quota)
	if err == nil && ct.RowsAffected() == 0 {
		return ErrNoWorkspace
	}
	return err
}
