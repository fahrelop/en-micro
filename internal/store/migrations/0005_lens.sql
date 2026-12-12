-- Public accounts of en-micro lens. Separate from admin_users/sessions: a public
-- account can never authenticate to the admin API.
CREATE TABLE lens_users (
    id            text PRIMARY KEY,
    email         text NOT NULL UNIQUE,   -- lower case
    password_hash text NOT NULL,          -- bcrypt
    plan          text NOT NULL DEFAULT 'free',
    disabled      boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE lens_sessions (
    token_hash text PRIMARY KEY,          -- sha256 of the cookie value
    user_id    text NOT NULL REFERENCES lens_users ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE INDEX lens_sessions_expiry ON lens_sessions (expires_at);

-- One API key per user; rotating replaces it. Only the hash is stored.
CREATE TABLE lens_api_keys (
    key_hash     text PRIMARY KEY,
    user_id      text NOT NULL UNIQUE REFERENCES lens_users ON DELETE CASCADE,
    prefix       text NOT NULL,           -- first characters, shown on the account page
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz
);

-- Daily usage per account, for plan limits.
CREATE TABLE lens_usage (
    user_id text NOT NULL REFERENCES lens_users ON DELETE CASCADE,
    day     date NOT NULL,
    queries bigint NOT NULL DEFAULT 0,
    results bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day)
);
