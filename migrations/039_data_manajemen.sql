-- Menu "Konfigurasi", bagian "Data Manajemen". Hanya satu baris untuk seluruh aplikasi, dibuat saat pertama kali disimpan.
CREATE TABLE management (
    id         BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    name       TEXT NOT NULL,
    phone      TEXT, -- bentuk +62812…
    email      TEXT,
    wilayah    TEXT REFERENCES wilayah (code), -- kodeposnya ikut dari sini
    address    TEXT, -- jalan, nomor, RT/RW, patokan
    map_url    TEXT,
    pic_name   TEXT,
    pic_phone  TEXT,
    pic_email  TEXT,
    version    INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT NOT NULL REFERENCES users (id)
);
