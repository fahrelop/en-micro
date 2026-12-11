-- Certificate facts of the final HTTPS response (validity is not enforced when scanning).
ALTER TABLE results ADD COLUMN tls jsonb;
