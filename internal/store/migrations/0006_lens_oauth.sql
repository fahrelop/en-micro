-- Sign-in with Google and GitHub. An account may have several identities;
-- accounts created through a provider have no password.
CREATE TABLE lens_identities (
    provider      text NOT NULL,             -- google | github
    subject       text NOT NULL,             -- the provider's stable user id
    user_id       text NOT NULL REFERENCES lens_users ON DELETE CASCADE,
    email         text NOT NULL,             -- verified email at the last sign-in
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_login_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, subject)
);
CREATE INDEX lens_identities_user ON lens_identities (user_id);

ALTER TABLE lens_users ALTER COLUMN password_hash DROP NOT NULL;
-- true once a provider has confirmed the address; password sign-ups are unverified.
ALTER TABLE lens_users ADD COLUMN email_verified boolean NOT NULL DEFAULT false;
