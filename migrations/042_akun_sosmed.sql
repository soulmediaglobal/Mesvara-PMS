-- Menu "Konfigurasi", bagian "Akun Social Media". Berdiri sendiri, tidak terhubung ke data lain.
CREATE TABLE social_accounts (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    channel    TEXT NOT NULL, -- dari socialChannels (social_account.go), atau yang diketik
    url        TEXT NOT NULL,
    username   TEXT NOT NULL, -- tanpa @ di depan
    password   BYTEA, -- terenkripsi, lihat vault.go. Kosong berarti belum diisi
    version    INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT NOT NULL REFERENCES users (id)
);
CREATE UNIQUE INDEX social_accounts_username ON social_accounts (lower(channel), lower(username));

-- Siapa yang membuka password, dan kapan. Tetap ada walau akunnya dihapus.
CREATE TABLE social_password_views (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id BIGINT REFERENCES social_accounts (id) ON DELETE SET NULL,
    account    TEXT NOT NULL, -- channel dan username saat dibuka
    user_id    BIGINT NOT NULL REFERENCES users (id),
    at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX social_password_views_account ON social_password_views (account_id, id);
