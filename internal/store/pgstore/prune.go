package pgstore

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/puppetmaster/topos/internal/store/blob"
)

// PruneResult : ce qu'un élagage a supprimé.
type PruneResult struct {
	Revisions int // lignes de la table revisions
	Blobs     int // binaires du stockage objet que plus rien ne désigne
}

// PruneRevisions élague l'historique de tous les espaces : pour chaque document, les keep
// dernières révisions restent toujours ; une révision plus ancienne n'est supprimée que si elle
// a plus de minAge. Les binaires que ni un document ni une révision restante ne désignent plus
// (photo remplacée) sont ensuite supprimés du stockage objet. blobs nil : binaires en base.
// Chaque espace est traité à part, sous le verrou de ses écritures.
func PruneRevisions(ctx context.Context, pool *pgxpool.Pool, blobs blob.Store, keep int, minAge time.Duration) (PruneResult, error) {
	if keep < 1 {
		keep = 1
	}
	if blobs == nil {
		blobs = NewBlobs(pool)
	}
	rows, err := pool.Query(ctx, `SELECT id::text FROM workspaces`)
	if err != nil {
		return PruneResult{}, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return PruneResult{}, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return PruneResult{}, err
	}
	var total PruneResult
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		r, err := pruneWorkspace(ctx, pool, blobs, id, keep, minAge)
		total.Revisions += r.Revisions
		total.Blobs += r.Blobs
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func pruneWorkspace(ctx context.Context, pool *pgxpool.Pool, blobs blob.Store, ws string, keep int, minAge time.Duration) (PruneResult, error) {
	var res PruneResult
	var keys []string
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, ws); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			WITH old AS (
			  SELECT path, version FROM (
			    SELECT path, version, at, row_number() OVER (PARTITION BY path ORDER BY version DESC) AS rn
			    FROM revisions WHERE workspace_id = $1) r
			  WHERE rn > $2 AND at < now() - make_interval(secs => $3))
			DELETE FROM revisions v USING old
			WHERE v.workspace_id = $1 AND v.path = old.path AND v.version = old.version
			RETURNING v.blob_key`, ws, keep, minAge.Seconds())
		if err != nil {
			return err
		}
		defer rows.Close()
		seen := map[string]bool{}
		for rows.Next() {
			res.Revisions++
			var k *string
			if err := rows.Scan(&k); err != nil {
				return err
			}
			if k != nil && !seen[*k] {
				seen[*k] = true
				keys = append(keys, *k)
			}
		}
		return rows.Err()
	})
	if err != nil {
		return PruneResult{}, err
	}
	// binaires orphelins : revérifiés sous le verrou, une écriture ayant pu les reprendre entre-temps
	for _, key := range keys {
		var gone bool
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, ws); err != nil {
				return err
			}
			var referenced bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM documents WHERE blob_key = $1)
				OR EXISTS (SELECT 1 FROM revisions WHERE blob_key = $1)`, key).Scan(&referenced); err != nil || referenced {
				return err
			}
			if err := blobs.Delete(ctx, key); err != nil {
				return err
			}
			gone = true
			return nil
		})
		if err != nil {
			return res, err
		}
		if gone {
			res.Blobs++
		}
	}
	return res, nil
}
