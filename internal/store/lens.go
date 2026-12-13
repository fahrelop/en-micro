package store

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

// ---------- public accounts ----------

// LensUser is a public en-micro lens account.
type LensUser struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Plan      string    `json:"plan"`
	CreatedAt time.Time `json:"created_at"`
}

// ErrInvalidInput marks user input the API should answer with 400.
var ErrInvalidInput = errors.New("invalid input")

// dummyHash equalizes login timing for unknown emails.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)

// NormalizeEmail validates and lower-cases an email address.
func NormalizeEmail(email string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(email))
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || len(e) > 254 || !strings.Contains(e[strings.LastIndexByte(e, '@')+1:], ".") {
		return "", fmt.Errorf("%w: enter a valid email address", ErrInvalidInput)
	}
	return e, nil
}

// CheckPassword enforces the password policy.
func CheckPassword(p string) error {
	if len(p) < 10 || len(p) > 128 {
		return fmt.Errorf("%w: password must be 10 to 128 characters", ErrInvalidInput)
	}
	return nil
}

// CreateLensUser registers an account.
func (s *Store) CreateLensUser(ctx context.Context, email, password string) (LensUser, error) {
	e, err := NormalizeEmail(email)
	if err != nil {
		return LensUser{}, err
	}
	if err := CheckPassword(password); err != nil {
		return LensUser{}, err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return LensUser{}, err
	}
	u := LensUser{ID: NewID("lu"), Email: e, Plan: "free"}
	err = s.Pool.QueryRow(ctx, `INSERT INTO lens_users(id,email,password_hash) VALUES ($1,$2,$3) RETURNING created_at`, u.ID, e, string(h)).Scan(&u.CreatedAt)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return LensUser{}, fmt.Errorf("%w: this email is already registered", ErrConflict)
	}
	return u, err
}

// SetLensPassword resets an account's password (operator tool) and ends its sessions.
func (s *Store) SetLensPassword(ctx context.Context, email, password string) error {
	if err := CheckPassword(password); err != nil {
		return err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(ctx, `UPDATE lens_users SET password_hash=$2 WHERE email=$1 RETURNING id`, strings.ToLower(strings.TrimSpace(email)), string(h)).Scan(&id); err != nil {
			return notFound(err)
		}
		_, err := tx.Exec(ctx, `DELETE FROM lens_sessions WHERE user_id=$1`, id)
		return err
	})
}

// SetLensDisabled blocks or unblocks an account; blocking ends its sessions.
func (s *Store) SetLensDisabled(ctx context.Context, email string, disabled bool) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(ctx, `UPDATE lens_users SET disabled=$2 WHERE email=$1 RETURNING id`, strings.ToLower(strings.TrimSpace(email)), disabled).Scan(&id); err != nil {
			return notFound(err)
		}
		if !disabled {
			return nil
		}
		_, err := tx.Exec(ctx, `DELETE FROM lens_sessions WHERE user_id=$1`, id)
		return err
	})
}

// LensLogin checks a password and opens a session.
func (s *Store) LensLogin(ctx context.Context, email, password string, ttl time.Duration) (string, LensUser, error) {
	var u LensUser
	var hash *string // NULL for accounts that sign in with Google or GitHub only
	var disabled bool
	err := s.Pool.QueryRow(ctx, `SELECT id,email,plan,created_at,password_hash,disabled FROM lens_users WHERE email=$1`,
		strings.ToLower(strings.TrimSpace(email))).Scan(&u.ID, &u.Email, &u.Plan, &u.CreatedAt, &hash, &disabled)
	if err != nil || hash == nil {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return "", LensUser{}, ErrNotFound
	}
	if bcrypt.CompareHashAndPassword([]byte(*hash), []byte(password)) != nil || disabled {
		return "", LensUser{}, ErrNotFound
	}
	tok := RandomToken()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO lens_sessions VALUES ($1,$2,now()+$3::interval)`, hashToken(tok), u.ID, fmt.Sprintf("%d seconds", int(ttl.Seconds()))); err != nil {
		return "", LensUser{}, err
	}
	return tok, u, nil
}

const lensUserCols = `u.id,u.email,u.plan,u.created_at`

// LensSessionUser resolves a session cookie.
func (s *Store) LensSessionUser(ctx context.Context, token string) (LensUser, error) {
	var u LensUser
	err := s.Pool.QueryRow(ctx, `SELECT `+lensUserCols+` FROM lens_sessions x JOIN lens_users u ON u.id=x.user_id
		WHERE x.token_hash=$1 AND x.expires_at > now() AND NOT u.disabled`, hashToken(token)).Scan(&u.ID, &u.Email, &u.Plan, &u.CreatedAt)
	return u, notFound(err)
}

// LensLogout ends a session.
func (s *Store) LensLogout(ctx context.Context, token string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM lens_sessions WHERE token_hash=$1`, hashToken(token))
	return err
}

// LensAPIKeyPrefix starts every API key, so leaked keys are easy to recognize.
const LensAPIKeyPrefix = "eml_"

// RotateLensAPIKey creates (or replaces) the account's API key and returns it
// once; only its hash is kept.
func (s *Store) RotateLensAPIKey(ctx context.Context, userID string) (string, error) {
	key := LensAPIKeyPrefix + RandomToken()
	_, err := s.Pool.Exec(ctx, `INSERT INTO lens_api_keys(key_hash,user_id,prefix) VALUES ($1,$2,$3)
		ON CONFLICT (user_id) DO UPDATE SET key_hash=EXCLUDED.key_hash, prefix=EXCLUDED.prefix, created_at=now(), last_used_at=NULL`,
		hashToken(key), userID, key[:len(LensAPIKeyPrefix)+6])
	return key, err
}

// LensAPIKeyInfo describes an account's key without revealing it.
type LensAPIKeyInfo struct {
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

// GetLensAPIKey returns the account's key info, or nil when it has none.
func (s *Store) GetLensAPIKey(ctx context.Context, userID string) (*LensAPIKeyInfo, error) {
	var k LensAPIKeyInfo
	err := s.Pool.QueryRow(ctx, `SELECT prefix, created_at, last_used_at FROM lens_api_keys WHERE user_id=$1`, userID).Scan(&k.Prefix, &k.CreatedAt, &k.LastUsedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return &k, err
}

// LensAPIKeyUser resolves an API key.
func (s *Store) LensAPIKeyUser(ctx context.Context, key string) (LensUser, error) {
	var u LensUser
	if !strings.HasPrefix(key, LensAPIKeyPrefix) {
		return u, ErrNotFound
	}
	err := s.Pool.QueryRow(ctx, `UPDATE lens_api_keys k SET last_used_at=now()
		FROM lens_users u WHERE k.key_hash=$1 AND u.id=k.user_id AND NOT u.disabled
		RETURNING `+lensUserCols, hashToken(key)).Scan(&u.ID, &u.Email, &u.Plan, &u.CreatedAt)
	return u, notFound(err)
}

// LensUsage is one account's usage on one UTC day.
type LensUsage struct {
	Queries int64 `json:"queries"`
	Results int64 `json:"results"`
}

// GetLensUsage returns today's usage.
func (s *Store) GetLensUsage(ctx context.Context, userID string) (LensUsage, error) {
	var u LensUsage
	err := s.Pool.QueryRow(ctx, `SELECT queries, results FROM lens_usage WHERE user_id=$1 AND day=(now() AT TIME ZONE 'utc')::date`, userID).Scan(&u.Queries, &u.Results)
	if err == pgx.ErrNoRows {
		err = nil
	}
	return u, err
}

// AddLensUsage records one query and its results, returning today's totals.
func (s *Store) AddLensUsage(ctx context.Context, userID string, results int) (LensUsage, error) {
	var u LensUsage
	err := s.Pool.QueryRow(ctx, `INSERT INTO lens_usage(user_id,day,queries,results) VALUES ($1,(now() AT TIME ZONE 'utc')::date,1,$2)
		ON CONFLICT (user_id,day) DO UPDATE SET queries=lens_usage.queries+1, results=lens_usage.results+EXCLUDED.results
		RETURNING queries, results`, userID, results).Scan(&u.Queries, &u.Results)
	return u, err
}

// PruneLens deletes expired sessions and usage older than 90 days.
func (s *Store) PruneLens(ctx context.Context) error {
	if _, err := s.Pool.Exec(ctx, `DELETE FROM lens_sessions WHERE expires_at < now()`); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, `DELETE FROM lens_usage WHERE day < (now() AT TIME ZONE 'utc')::date - 90`)
	return err
}

// ---------- search ----------

// ErrQueryTimeout means a search ran past its time budget.
var ErrQueryTimeout = errors.New("query took too long")

// SearchTimeout bounds every search statement.
const SearchTimeout = 5 * time.Second

// SearchPage is one page of search results.
type SearchPage struct {
	Items  []Asset `json:"items"`
	Total  int64   `json:"total"`
	Capped bool    `json:"total_capped"` // there are more than Total
}

func searchTx(ctx context.Context, s *Store, fn func(pgx.Tx) error) error {
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL statement_timeout = %d`, SearchTimeout.Milliseconds())); err != nil {
			return err
		}
		return fn(tx)
	})
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "57014" {
		return ErrQueryTimeout
	}
	return err
}

// SearchAssets runs a compiled query (placeholders $1..$n are args). The total
// is counted up to countCap.
func (s *Store) SearchAssets(ctx context.Context, where string, args []any, limit, offset int, countCap int) (SearchPage, error) {
	p := SearchPage{Items: []Asset{}}
	n := len(args)
	err := searchTx(ctx, s, func(tx pgx.Tx) error {
		if limit > 0 {
			rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT %s FROM assets WHERE %s ORDER BY last_seen DESC, host LIMIT $%d OFFSET $%d`, AssetColumns, where, n+1, n+2),
				append(args, limit, offset)...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				a, err := ScanAsset(rows)
				if err != nil {
					return err
				}
				p.Items = append(p.Items, a)
			}
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM (SELECT 1 FROM assets WHERE %s LIMIT $%d) t`, where, n+1), append(args, countCap+1)...).Scan(&p.Total); err != nil {
			return err
		}
		if p.Total > int64(countCap) {
			p.Total, p.Capped = int64(countCap), true
		}
		return nil
	})
	return p, err
}

// Facet is one value and how many matching assets have it.
type Facet struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

// Facets summarizes the matching assets: top technologies, servers and
// status codes, over the first sample matches.
type Facets struct {
	Sampled int64   `json:"sampled"`
	Techs   []Facet `json:"techs"`
	Servers []Facet `json:"servers"`
	Status  []Facet `json:"status_codes"`
}

// AssetFacets computes facets for a compiled query.
func (s *Store) AssetFacets(ctx context.Context, where string, args []any, sample, top int) (Facets, error) {
	f := Facets{Techs: []Facet{}, Servers: []Facet{}, Status: []Facet{}}
	n := len(args)
	err := searchTx(ctx, s, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, fmt.Sprintf(`WITH m AS MATERIALIZED (SELECT techs, server, status FROM assets WHERE %s LIMIT $%d)
			SELECT 'n', '', count(*) FROM m
			UNION ALL SELECT 't', t, count(*) FROM m, unnest(techs) t GROUP BY t
			UNION ALL SELECT 's', lower(split_part(server, '/', 1)), count(*) FROM m WHERE server IS NOT NULL GROUP BY 2
			UNION ALL SELECT 'c', status::text, count(*) FROM m WHERE status IS NOT NULL GROUP BY 2`, where, n+1), append(args, sample)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var kind, value string
			var c int64
			if err := rows.Scan(&kind, &value, &c); err != nil {
				return err
			}
			switch kind {
			case "n":
				f.Sampled = c
			case "t":
				f.Techs = append(f.Techs, Facet{value, c})
			case "s":
				f.Servers = append(f.Servers, Facet{strings.TrimSpace(value), c})
			case "c":
				f.Status = append(f.Status, Facet{value, c})
			}
		}
		return rows.Err()
	})
	for _, l := range []*[]Facet{&f.Techs, &f.Servers, &f.Status} {
		sort.Slice(*l, func(i, j int) bool {
			a, b := (*l)[i], (*l)[j]
			return a.Count > b.Count || (a.Count == b.Count && a.Value < b.Value)
		})
		if len(*l) > top {
			*l = (*l)[:top]
		}
	}
	return f, err
}

// Overview describes the whole index.
type Overview struct {
	Assets   int64     `json:"assets"`
	WithCMS  int64     `json:"with_cms"`
	TopCMS   []Facet   `json:"top_cms"`
	LastSeen time.Time `json:"last_seen"`
}

// AssetOverview counts the index (expensive: cache it).
func (s *Store) AssetOverview(ctx context.Context, top int) (Overview, error) {
	o := Overview{TopCMS: []Facet{}}
	var last *time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT count(*), count(cms), max(last_seen) FROM assets`).Scan(&o.Assets, &o.WithCMS, &last); err != nil {
		return o, err
	}
	if last != nil {
		o.LastSeen = *last
	}
	rows, err := s.Pool.Query(ctx, `SELECT cms, count(*) FROM assets WHERE cms IS NOT NULL GROUP BY cms ORDER BY 2 DESC, 1 LIMIT $1`, top)
	if err != nil {
		return o, err
	}
	o.TopCMS, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Facet, error) {
		var f Facet
		return f, r.Scan(&f.Value, &f.Count)
	})
	return o, err
}
