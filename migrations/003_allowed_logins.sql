-- Таблица разрешённых логинов с платформы.
-- Добавлять вручную: INSERT INTO allowed_logins (login) VALUES ('ivanov_ivan');
CREATE TABLE IF NOT EXISTS allowed_logins (
    id         BIGSERIAL PRIMARY KEY,
    login      TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Колонка привязки логина к пользователю (уже есть в users как school_nick,
-- добавляем UNIQUE-ограничение чтобы один логин нельзя было привязать дважды)
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS school_nick TEXT UNIQUE;