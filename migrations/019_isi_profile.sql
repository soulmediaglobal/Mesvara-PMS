-- Tab Profile: rekening pencairan milik pemilik, nomor HP admin, dan listing OTA.
CREATE TABLE owner_accounts (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id   BIGINT NOT NULL REFERENCES owners (id),
    bank       TEXT NOT NULL, -- pilihannya banks di proposal.go
    number     TEXT NOT NULL,
    holder     TEXT NOT NULL,
    version    INT NOT NULL DEFAULT 1,
    deleted_at TIMESTAMPTZ -- yang dihapus tetap tersimpan untuk riwayat
);
CREATE UNIQUE INDEX owner_accounts_number_key ON owner_accounts (owner_id, bank, number) WHERE deleted_at IS NULL;

-- Siapa mengubah rekening apa dan kapan. Hanya ditambah, tidak pernah diubah.
CREATE TABLE owner_account_log (
    id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id  BIGINT NOT NULL REFERENCES owners (id),
    action    TEXT NOT NULL CHECK (action IN ('tambah', 'ubah', 'hapus', 'utama')),
    account   TEXT NOT NULL, -- isi rekening setelah perubahan
    previous  TEXT,          -- isi sebelumnya, untuk 'ubah'
    unit_name TEXT,          -- property-nya, untuk 'utama'
    at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    by        BIGINT NOT NULL REFERENCES users (id)
);
CREATE INDEX owner_account_log_owner_idx ON owner_account_log (owner_id);

-- Rekening utama hanya berlaku kalau masih milik pemilik property itu. Diperiksa saat dibaca.
ALTER TABLE unit_configs
    ADD COLUMN admin_phone TEXT,
    ADD COLUMN account_id  BIGINT REFERENCES owner_accounts (id);

CREATE TABLE unit_listings (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    unit_id    BIGINT NOT NULL REFERENCES villa_units (id), -- property yang punya listing tidak bisa dihapus
    room_id    BIGINT REFERENCES unit_rooms (id), -- kosong berarti utuh
    ota        TEXT NOT NULL, -- pilihannya bookingSources tanpa "Langsung"
    url        TEXT NOT NULL,
    active     BOOLEAN NOT NULL DEFAULT TRUE,
    version    INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT NOT NULL REFERENCES users (id),
    UNIQUE (unit_id, url)
);
CREATE INDEX unit_listings_room_idx ON unit_listings (room_id);
