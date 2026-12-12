-- Searchable index: the latest observation of every canonical host (leading
-- www. stripped) that answered HTTP. Not pruned by results retention; an
-- opt-out deletes the host's rows. Response bodies are never stored here.
CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA public;

CREATE TABLE assets (
    host          text PRIMARY KEY,
    ip            inet,
    status        int,
    final_url     text,
    server        text,
    powered_by    text,
    content_type  text,
    tls           jsonb,
    cms           text,                       -- strongest CMS slug, NULL when none
    cms_verdict   text,                       -- verified | probable
    techs         text[] NOT NULL DEFAULT '{}', -- every detected technology slug
    tech_versions jsonb  NOT NULL DEFAULT '{}', -- slug -> version, where known
    components    text[] NOT NULL DEFAULT '{}', -- WordPress plugin:/theme: slugs
    campaign_id   text,
    first_seen    timestamptz NOT NULL,
    last_seen     timestamptz NOT NULL
);
CREATE INDEX assets_techs ON assets USING gin (techs);
CREATE INDEX assets_components ON assets USING gin (components);
CREATE INDEX assets_host_trgm ON assets USING gin (host public.gin_trgm_ops);
CREATE INDEX assets_ip ON assets (ip);
CREATE INDEX assets_last_seen ON assets (last_seen DESC, host);
