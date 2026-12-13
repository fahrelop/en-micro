package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrAccountDisabled is returned when a disabled account signs in.
var ErrAccountDisabled = errors.New("account disabled")

// ErrSignupLimited is returned when a sign-in would create an account but
// creating accounts is not allowed right now (per-IP sign-up limit).
var ErrSignupLimited = errors.New("too many new accounts")

// OAuthLogin is the outcome of a provider sign-in.
type OAuthLogin struct {
	Token   string
	User    LensUser
	Created bool // a new account was made
	Linked  bool // the identity was attached to an existing account
}

// LensOAuthLogin signs in with a provider identity whose email the provider
// has verified. In order:
//   - a known identity signs in to its account;
//   - otherwise an account with the same email gets the identity attached;
//   - otherwise a new account is created.
//
// Attaching to an account whose email was never verified (a password sign-up)
// first removes its password, sessions and API key: anyone could have
// registered that address before its owner, and must not keep access once the
// owner proves it is theirs.
func (s *Store) LensOAuthLogin(ctx context.Context, provider, subject, email string, ttl time.Duration, allowCreate bool) (OAuthLogin, error) {
	var out OAuthLogin
	e, err := NormalizeEmail(email)
	if err != nil {
		return out, err
	}
	if provider == "" || subject == "" {
		return out, fmt.Errorf("%w: missing provider identity", ErrInvalidInput)
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var userID string
		var disabled, verified bool
		err := tx.QueryRow(ctx, `SELECT u.id, u.disabled FROM lens_identities i JOIN lens_users u ON u.id=i.user_id
			WHERE i.provider=$1 AND i.subject=$2 FOR UPDATE OF i`, provider, subject).Scan(&userID, &disabled)
		switch {
		case err == nil:
			if _, err := tx.Exec(ctx, `UPDATE lens_identities SET email=$3, last_login_at=now() WHERE provider=$1 AND subject=$2`, provider, subject, e); err != nil {
				return err
			}
		case errors.Is(err, pgx.ErrNoRows):
			err = tx.QueryRow(ctx, `SELECT id, disabled, email_verified FROM lens_users WHERE email=$1 FOR UPDATE`, e).Scan(&userID, &disabled, &verified)
			switch {
			case err == nil:
				out.Linked = true
				if !verified {
					for _, q := range []string{
						`UPDATE lens_users SET password_hash=NULL, email_verified=true WHERE id=$1`,
						`DELETE FROM lens_sessions WHERE user_id=$1`,
						`DELETE FROM lens_api_keys WHERE user_id=$1`,
					} {
						if _, err := tx.Exec(ctx, q, userID); err != nil {
							return err
						}
					}
				}
			case errors.Is(err, pgx.ErrNoRows):
				if !allowCreate {
					return ErrSignupLimited
				}
				userID = NewID("lu")
				out.Created = true
				if _, err := tx.Exec(ctx, `INSERT INTO lens_users(id,email,password_hash,email_verified) VALUES ($1,$2,NULL,true)`, userID, e); err != nil {
					return err
				}
			default:
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO lens_identities(provider,subject,user_id,email) VALUES ($1,$2,$3,$4)`, provider, subject, userID, e); err != nil {
				return err
			}
		default:
			return err
		}
		if disabled {
			return ErrAccountDisabled
		}
		out.Token = RandomToken()
		if _, err := tx.Exec(ctx, `INSERT INTO lens_sessions VALUES ($1,$2,now()+$3::interval)`, hashToken(out.Token), userID,
			fmt.Sprintf("%d seconds", int(ttl.Seconds()))); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT `+lensUserCols+` FROM lens_users u WHERE u.id=$1`, userID).Scan(&out.User.ID, &out.User.Email, &out.User.Plan, &out.User.CreatedAt)
	})
	if err != nil {
		return OAuthLogin{}, err
	}
	return out, nil
}

// LensLoginMethods lists how an account can sign in: "password" and providers.
func (s *Store) LensLoginMethods(ctx context.Context, userID string) ([]string, error) {
	var hasPassword bool
	if err := s.Pool.QueryRow(ctx, `SELECT password_hash IS NOT NULL FROM lens_users WHERE id=$1`, userID).Scan(&hasPassword); err != nil {
		return nil, notFound(err)
	}
	rows, err := s.Pool.Query(ctx, `SELECT provider FROM lens_identities WHERE user_id=$1 ORDER BY provider`, userID)
	if err != nil {
		return nil, err
	}
	methods, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if hasPassword {
		methods = append([]string{"password"}, methods...)
	}
	if methods == nil {
		methods = []string{}
	}
	return methods, err
}
