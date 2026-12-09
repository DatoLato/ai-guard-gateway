-- 0001_init: базовая схема шлюза.
CREATE TABLE IF NOT EXISTS api_keys (
	id         TEXT PRIMARY KEY,
	key_hash   TEXT NOT NULL UNIQUE,
	name       TEXT NOT NULL,
	enabled    BOOLEAN NOT NULL DEFAULT TRUE,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS request_logs (
	id          BIGSERIAL PRIMARY KEY,
	api_key_id  TEXT,
	path        TEXT,
	model       TEXT,
	status_code INT,
	prompt_tokens     INT,
	completion_tokens INT,
	duration_ms INT,
	error       TEXT,
	created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_request_logs_created ON request_logs (created_at);
CREATE INDEX IF NOT EXISTS idx_request_logs_key     ON request_logs (api_key_id);
