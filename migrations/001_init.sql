-- Пользователи
CREATE TABLE IF NOT EXISTS users (
    id          BIGSERIAL PRIMARY KEY,
    telegram_id BIGINT      NOT NULL UNIQUE,
    username    VARCHAR(64),          -- @ник в телеграме
    school_nick VARCHAR(64),          -- ник на платформе школы (опционально)
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Сессии (пара приход/уход)
CREATE TABLE IF NOT EXISTS sessions (
    id           BIGSERIAL PRIMARY KEY,
    user_id      BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    arrived_at   TIMESTAMPTZ,         -- фактический приход
    left_at      TIMESTAMPTZ,         -- фактический уход
    est_arrive   TIMESTAMPTZ,         -- примерное время прихода
    est_leave    TIMESTAMPTZ,         -- примерное время ухода
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sessions_user_id    ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_arrived_at ON sessions(arrived_at);
