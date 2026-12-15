-- Gno (Adena) login: challenge nonces already exchanged for a session. A login
-- challenge is stateless (server-signed), so this table is what makes each
-- signed challenge single-use, across restarts and instances. The nonce is
-- the standard base64 of the 32 challenge bytes. A row can be deleted once
-- expires_at (unix seconds, the challenge expiry) has passed: by then the
-- challenge it came from is refused as expired anyway.
CREATE TABLE IF NOT EXISTS adena_used_nonces (
    nonce      TEXT    PRIMARY KEY,
    expires_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_adena_used_nonces_expires_at
    ON adena_used_nonces (expires_at);
