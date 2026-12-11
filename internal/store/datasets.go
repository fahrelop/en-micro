package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Dataset is a normalized domain list.
type Dataset struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Source            string          `json:"source"`
	Status            string          `json:"status"`
	Domains           int64           `json:"domains"`
	DuplicatesRemoved int64           `json:"duplicates_removed"`
	InvalidRows       int64           `json:"invalid_rows"`
	Bytes             int64           `json:"bytes"`
	SHA256            *string         `json:"sha256"`
	S3Key             *string         `json:"s3_key"`
	Provenance        json.RawMessage `json:"provenance"`
	Error             *string         `json:"error"`
	CreatedAt         time.Time       `json:"created_at"`
	ReadyAt           *time.Time      `json:"ready_at"`
}

const datasetCols = `id,name,source,status,domains,duplicates_removed,invalid_rows,bytes,sha256,s3_key,provenance,error,created_at,ready_at`

func scanDataset(row pgx.Row) (Dataset, error) {
	var d Dataset
	err := row.Scan(&d.ID, &d.Name, &d.Source, &d.Status, &d.Domains, &d.DuplicatesRemoved, &d.InvalidRows, &d.Bytes, &d.SHA256, &d.S3Key, &d.Provenance, &d.Error, &d.CreatedAt, &d.ReadyAt)
	return d, notFound(err)
}

// CreateDataset inserts a dataset in "importing" state.
func (s *Store) CreateDataset(ctx context.Context, name, source string, provenance any) (Dataset, error) {
	prov, _ := json.Marshal(provenance)
	if provenance == nil {
		prov = []byte("{}")
	}
	return scanDataset(s.Pool.QueryRow(ctx, `INSERT INTO datasets(id,name,source,status,provenance) VALUES ($1,$2,$3,'importing',$4) RETURNING `+datasetCols,
		NewID("ds"), name, source, prov))
}

// GetDataset returns one dataset.
func (s *Store) GetDataset(ctx context.Context, id string) (Dataset, error) {
	return scanDataset(s.Pool.QueryRow(ctx, `SELECT `+datasetCols+` FROM datasets WHERE id=$1`, id))
}

// ListDatasets lists datasets, newest first.
func (s *Store) ListDatasets(ctx context.Context, status, q string, limit int, cursor string) ([]Dataset, string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+datasetCols+` FROM datasets
		WHERE ($1='' OR status=$1) AND ($2='' OR name ILIKE '%'||$2||'%') AND ($3='' OR id < $3)
		ORDER BY id DESC LIMIT $4`, status, q, cursor, limit+1)
	if err != nil {
		return nil, "", err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Dataset, error) { return scanDataset(r) })
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > limit {
		out = out[:limit]
		next = out[limit-1].ID
	}
	return out, next, nil
}

// LoadDomains streams normalized hosts into the dataset, removing
// duplicates. next returns ("", false) at the end.
func (s *Store) LoadDomains(ctx context.Context, datasetID string, next func() (string, bool)) (kept, dupes int64, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `CREATE TEMP TABLE staging (seq bigint, host text) ON COMMIT DROP`); err != nil {
			return err
		}
		var seq int64
		n, err := tx.CopyFrom(ctx, pgx.Identifier{"staging"}, []string{"seq", "host"}, pgx.CopyFromFunc(func() ([]any, error) {
			h, ok := next()
			if !ok {
				return nil, nil
			}
			seq++
			return []any{seq, h}, nil
		}))
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO dataset_domains(dataset_id,seq,host)
			SELECT $1, row_number() OVER (ORDER BY first), host FROM (SELECT host, min(seq) AS first FROM staging GROUP BY host) d`, datasetID)
		if err != nil {
			return err
		}
		kept = tag.RowsAffected()
		dupes = n - kept
		return nil
	})
	return
}

// DatasetStored marks a dataset ready with its storage receipt.
func (s *Store) DatasetStored(ctx context.Context, id string, domains, dupes, invalid, bytes int64, sha, key string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE datasets SET status='ready', domains=$2, duplicates_removed=$3, invalid_rows=$4, bytes=$5, sha256=$6, s3_key=$7, ready_at=now(), error=NULL WHERE id=$1`,
		id, domains, dupes, invalid, bytes, sha, key)
	return err
}

// DatasetFailed records an import failure.
func (s *Store) DatasetFailed(ctx context.Context, id string, cause error) error {
	msg := cause.Error()
	if len(msg) > 500 {
		msg = msg[:500]
	}
	_, err := s.Pool.Exec(ctx, `UPDATE datasets SET status='failed', error=$2 WHERE id=$1`, id, msg)
	return err
}

// IterDomains calls fn for each host in seq order.
func (s *Store) IterDomains(ctx context.Context, datasetID string, fn func(string) error) error {
	rows, err := s.Pool.Query(ctx, `SELECT host FROM dataset_domains WHERE dataset_id=$1 ORDER BY seq`, datasetID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var h string
	for rows.Next() {
		if err := rows.Scan(&h); err != nil {
			return err
		}
		if err := fn(h); err != nil {
			return err
		}
	}
	return rows.Err()
}

// SampleDomains returns the first n hosts.
func (s *Store) SampleDomains(ctx context.Context, id string, n int) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT host FROM dataset_domains WHERE dataset_id=$1 ORDER BY seq LIMIT $2`, id, n)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// DeleteDataset deletes a dataset not used by an active campaign.
func (s *Store) DeleteDataset(ctx context.Context, id string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var busy bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM campaigns WHERE $1 = ANY(dataset_ids) AND status IN ('queued','running','paused','stopping'))`, id).Scan(&busy); err != nil {
			return err
		}
		if busy {
			return fmt.Errorf("%w: dataset is used by an active campaign", ErrConflict)
		}
		tag, err := tx.Exec(ctx, `DELETE FROM datasets WHERE id=$1`, id)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

// DatasetByKey finds a dataset previously imported from a storage key.
func (s *Store) DatasetByKey(ctx context.Context, key string) (*string, error) {
	var id string
	err := s.Pool.QueryRow(ctx, `SELECT id FROM datasets WHERE provenance->>'s3_key'=$1 AND status<>'failed' ORDER BY created_at DESC LIMIT 1`, key).Scan(&id)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return &id, err
}
