-- en-micro initial schema.

CREATE TABLE admin_users (
    username      text PRIMARY KEY,
    password_hash text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash text PRIMARY KEY,
    username   text NOT NULL REFERENCES admin_users ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

CREATE TABLE settings (
    key   text PRIMARY KEY,
    value jsonb NOT NULL
);

CREATE TABLE datasets (
    id                 text PRIMARY KEY,
    name               text NOT NULL,
    source             text NOT NULL,          -- upload | s3 | url | commoncrawl | ct
    status             text NOT NULL,          -- importing | ready | failed
    domains            bigint NOT NULL DEFAULT 0,
    duplicates_removed bigint NOT NULL DEFAULT 0,
    invalid_rows       bigint NOT NULL DEFAULT 0,
    bytes              bigint NOT NULL DEFAULT 0,
    sha256             text,
    s3_key             text,
    provenance         jsonb NOT NULL DEFAULT '{}',
    error              text,
    created_at         timestamptz NOT NULL DEFAULT now(),
    ready_at           timestamptz
);

-- Normalized, de-duplicated hosts of a dataset, numbered 1..N.
CREATE TABLE dataset_domains (
    dataset_id text NOT NULL REFERENCES datasets ON DELETE CASCADE,
    seq        bigint NOT NULL,
    host       text NOT NULL,
    PRIMARY KEY (dataset_id, seq)
);

CREATE TABLE campaigns (
    id          text PRIMARY KEY,
    name        text NOT NULL,
    status      text NOT NULL,                 -- queued|running|paused|stopping|stopped|completed|failed
    dataset_ids text[] NOT NULL,
    options     jsonb NOT NULL DEFAULT '{}',
    total       bigint NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    started_at  timestamptz,
    finished_at timestamptz
);

-- Work unit: a contiguous range of one dataset's hosts.
CREATE TABLE blocks (
    id            bigserial PRIMARY KEY,
    campaign_id   text NOT NULL REFERENCES campaigns ON DELETE CASCADE,
    dataset_id    text NOT NULL,
    seq_from      bigint NOT NULL,
    seq_to        bigint NOT NULL,             -- inclusive
    state         smallint NOT NULL DEFAULT 0, -- 0 pending, 1 leased, 2 done
    agent_id      text,
    generation    int NOT NULL DEFAULT 0,
    lease_expires timestamptz,
    done_count    int NOT NULL DEFAULT 0,
    attempts      int NOT NULL DEFAULT 0
);
CREATE INDEX blocks_pending ON blocks (campaign_id, id) WHERE state = 0;
CREATE INDEX blocks_leased ON blocks (lease_expires) WHERE state = 1;

CREATE TABLE results (
    campaign_id text NOT NULL REFERENCES campaigns ON DELETE CASCADE,
    host        text NOT NULL,
    outcome     text NOT NULL,
    status      int,
    final_url   text,
    ip          inet,
    headers     jsonb,
    wordpress   jsonb,
    timing      jsonb,
    fetched_at  timestamptz NOT NULL,
    PRIMARY KEY (campaign_id, host)
);
CREATE INDEX results_outcome ON results (campaign_id, outcome);

CREATE TABLE campaign_outcomes (
    campaign_id text NOT NULL REFERENCES campaigns ON DELETE CASCADE,
    outcome     text NOT NULL,
    count       bigint NOT NULL,
    PRIMARY KEY (campaign_id, outcome)
);

-- Per-minute throughput for charts and rates.
CREATE TABLE campaign_minutes (
    campaign_id text NOT NULL REFERENCES campaigns ON DELETE CASCADE,
    minute      timestamptz NOT NULL,
    done        bigint NOT NULL DEFAULT 0,
    wordpress   bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (campaign_id, minute)
);

-- Latest WordPress observation per canonical host (leading www. stripped).
CREATE TABLE wp_inventory (
    host        text PRIMARY KEY,
    verdict     text NOT NULL,                 -- verified | probable
    version     text,
    components  text[] NOT NULL DEFAULT '{}',
    ip          inet,
    server      text,
    campaign_id text,
    first_seen  timestamptz NOT NULL,
    last_seen   timestamptz NOT NULL
);
CREATE INDEX wp_inventory_verdict ON wp_inventory (verdict);
CREATE INDEX wp_inventory_version ON wp_inventory (version text_pattern_ops);
CREATE INDEX wp_inventory_components ON wp_inventory USING gin (components);

CREATE TABLE agents (
    id             text PRIMARY KEY,
    name           text NOT NULL,
    token_hash     text NOT NULL UNIQUE,
    droplet_id     bigint,
    ip             text,
    version        text,
    last_heartbeat timestamptz,
    stats          jsonb NOT NULL DEFAULT '{}',
    revoked        boolean NOT NULL DEFAULT false,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE exports (
    id          text PRIMARY KEY,
    kind        text NOT NULL,
    status      text NOT NULL,                 -- running | verified | failed
    domains     bigint NOT NULL DEFAULT 0,
    bytes       bigint NOT NULL DEFAULT 0,
    sha256      text,
    s3_key      text,
    error       text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);

CREATE TABLE optout (
    id         bigserial PRIMARY KEY,
    pattern    text NOT NULL UNIQUE,           -- registrable domain or host; matches itself and subdomains
    reason     text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit (
    id         bigserial PRIMARY KEY,
    actor      text NOT NULL,
    action     text NOT NULL,
    target     text,
    details    jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- DigitalOcean droplets created by the fleet manager (kept after deletion for cost history).
CREATE TABLE fleet_droplets (
    droplet_id     bigint PRIMARY KEY,
    name           text NOT NULL,
    region         text NOT NULL,
    size           text NOT NULL,
    price_hourly   numeric(10,5) NOT NULL DEFAULT 0,
    agent_id       text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);

-- Billing (architecture only; USDT payments implemented last).
CREATE TABLE billing_plans (
    id            text PRIMARY KEY,
    name          text NOT NULL,
    price_usdt    numeric(12,2) NOT NULL,
    credits       bigint NOT NULL,
    period_days   int NOT NULL
);
CREATE TABLE billing_accounts (
    id         text PRIMARY KEY,
    email      text UNIQUE,
    plan_id    text REFERENCES billing_plans,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE billing_invoices (
    id              text PRIMARY KEY,
    account_id      text NOT NULL REFERENCES billing_accounts,
    amount_usdt     numeric(18,6) NOT NULL,
    network         text NOT NULL,             -- trc20 | erc20 | bep20 ...
    deposit_address text NOT NULL,
    status          text NOT NULL,             -- pending | confirming | paid | expired
    tx_hash         text,
    confirmations   int NOT NULL DEFAULT 0,
    created_at      timestamptz NOT NULL DEFAULT now(),
    paid_at         timestamptz
);
CREATE TABLE billing_ledger (
    id         bigserial PRIMARY KEY,
    account_id text NOT NULL REFERENCES billing_accounts,
    delta      bigint NOT NULL,
    reason     text NOT NULL,
    invoice_id text REFERENCES billing_invoices,
    created_at timestamptz NOT NULL DEFAULT now()
);
