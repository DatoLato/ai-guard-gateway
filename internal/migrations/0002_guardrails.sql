-- 0002_guardrails: поля аудита для блокирующих фильтров.
ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS blocked_reason TEXT;
ALTER TABLE request_logs ADD COLUMN IF NOT EXISTS guardrails_mode TEXT;
