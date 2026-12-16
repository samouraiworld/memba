-- Adena OIDC micro-IdP (internal/idp). Times are unix seconds. Every row is
-- deleted once expires_at has passed (hourly prune, with adena_used_nonces).
-- Like adena_used_nonces, these tables are single-use only within one database:
-- memba runs one Fly machine.

-- One sign-in attempt: the broker's /authorize request bound to a browser
-- (cookie_hash = sha256 hex of the __Host-memba_idp_tx cookie), a wallet
-- address and chain, and the exact payload the wallet signs. id is the
-- broker_tx_id (base64url of 32 random bytes). payload_nonce is the payload's
-- nonce, consumed in adena_used_nonces. expires_at = created_at + 120 s.
-- client_net is a keyed hash (HMAC-SHA256) of the client's network (IPv4 /32,
-- IPv6 /64), never the address: start caps the live started attempts per
-- network.
CREATE TABLE IF NOT EXISTS idp_auth_requests (
    id             TEXT    PRIMARY KEY,
    client_id      TEXT    NOT NULL,
    redirect_uri   TEXT    NOT NULL,
    state          TEXT    NOT NULL,
    oidc_nonce     TEXT    NOT NULL,
    code_challenge TEXT    NOT NULL,
    scopes         TEXT    NOT NULL,
    cookie_hash    TEXT    NOT NULL,
    address        TEXT    NOT NULL,
    chain_id       TEXT    NOT NULL,
    payload        TEXT    NOT NULL,
    payload_nonce  TEXT    NOT NULL UNIQUE,
    status         TEXT    NOT NULL CHECK (status IN ('started', 'signed', 'aborted')),
    created_at     INTEGER NOT NULL,
    expires_at     INTEGER NOT NULL,
    client_net     TEXT    NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_idp_auth_requests_expires_at
    ON idp_auth_requests (expires_at);

CREATE INDEX IF NOT EXISTS idx_idp_auth_requests_client_net
    ON idp_auth_requests (client_net, status, expires_at);

-- Authorization codes: code_hash = sha256 hex of 256 random bits. Single use
-- (deleted by the /token exchange that reads it), 60 s.
CREATE TABLE IF NOT EXISTS idp_codes (
    code_hash      TEXT    PRIMARY KEY,
    request_id     TEXT    NOT NULL,
    client_id      TEXT    NOT NULL,
    redirect_uri   TEXT    NOT NULL,
    code_challenge TEXT    NOT NULL,
    oidc_nonce     TEXT    NOT NULL,
    sub            TEXT    NOT NULL,
    address        TEXT    NOT NULL,
    chain_id       TEXT    NOT NULL,
    auth_time      INTEGER NOT NULL,
    expires_at     INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_idp_codes_expires_at
    ON idp_codes (expires_at);

-- The memba session one signature may open (scopes holding memba-session),
-- once the Keycloak callback proves the same broker_tx_id and gno_address.
-- expires_at = signature + 5 min while pending. kc_iss/kc_sub/kc_sid are
-- stored at mint for a later logout; whoever mints moves expires_at to the
-- end of the session it opens, so the prune keeps the row that long.
CREATE TABLE IF NOT EXISTS idp_pending_sessions (
    broker_tx_id TEXT    PRIMARY KEY,
    address      TEXT    NOT NULL,
    chain_id     TEXT    NOT NULL,
    status       TEXT    NOT NULL CHECK (status IN ('pending', 'minted', 'aborted')),
    expires_at   INTEGER NOT NULL,
    minted_at    INTEGER,
    kc_iss       TEXT,
    kc_sub       TEXT,
    kc_sid       TEXT
);

CREATE INDEX IF NOT EXISTS idx_idp_pending_sessions_expires_at
    ON idp_pending_sessions (expires_at);
