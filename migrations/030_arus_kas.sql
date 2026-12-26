-- Tab "Pencatatan Arus Kas": pocket per property, dan semua uang yang masuk, keluar, dan berpindah.
CREATE TABLE cash_books (
    unit_id    BIGINT PRIMARY KEY REFERENCES villa_units (id) ON DELETE CASCADE,
    started_on DATE NOT NULL, -- catatan sebelum tanggal ini tidak mengubah saldo, karena sudah termasuk saldo awal
    version    INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT NOT NULL REFERENCES users (id)
);

CREATE TABLE pockets (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    unit_id        BIGINT NOT NULL REFERENCES villa_units (id) ON DELETE CASCADE,
    kind           TEXT NOT NULL CHECK (kind IN ('pemilik', 'bank', 'kas', 'ota')),
    name           TEXT NOT NULL,
    ota            TEXT, -- hanya untuk Penampung, dibuat otomatis dari listing dan booking
    bank           TEXT,
    account_number TEXT,
    account_holder TEXT, -- untuk kas tunai: siapa yang memegang
    opening        BIGINT NOT NULL DEFAULT 0, -- saldo awal di tanggal mulai pencatatan
    active         BOOLEAN NOT NULL DEFAULT TRUE,
    version        INT NOT NULL DEFAULT 1,
    CHECK ((kind = 'ota') = (ota IS NOT NULL)),
    UNIQUE (unit_id, ota)
);

CREATE TABLE cash_entries (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    unit_id     BIGINT NOT NULL REFERENCES villa_units (id),
    done_on     DATE NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('masuk', 'keluar', 'pindah', 'cair', 'bagi', 'titip', 'titip_kembali', 'titip_pakai', 'bayar', 'kembali', 'penyesuaian')),
    category    TEXT,
    description TEXT,
    amount      BIGINT NOT NULL CHECK (amount > 0), -- rupiah, yang meninggalkan from_id atau masuk ke to_id
    fee         BIGINT NOT NULL DEFAULT 0 CHECK (fee >= 0), -- biaya pindah pocket, mengurangi yang diterima to_id
    cut         BIGINT NOT NULL DEFAULT 0, -- Potongan OTA saat pencairan. Minus kalau yang diterima lebih banyak
    from_id     BIGINT REFERENCES pockets (id),
    to_id       BIGINT REFERENCES pockets (id),
    payer       TEXT CHECK (payer IN ('Pemilik', 'Manajemen', 'Kas Operasional Property')),
    booking_id  BIGINT REFERENCES bookings (id), -- pembayaran dan pengembalian tamu
    proof_id    BIGINT UNIQUE REFERENCES villa_files (id),
    version     INT NOT NULL DEFAULT 1,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by  BIGINT NOT NULL REFERENCES users (id),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL REFERENCES users (id),
    CHECK (from_id <> to_id)
);
CREATE INDEX cash_entries_unit_idx ON cash_entries (unit_id, done_on);
CREATE INDEX cash_entries_booking_idx ON cash_entries (booking_id);

-- Booking OTA yang sudah dicairkan, dengan nominalnya saat itu.
CREATE TABLE cash_payouts (
    booking_id BIGINT PRIMARY KEY REFERENCES bookings (id),
    entry_id   BIGINT NOT NULL REFERENCES cash_entries (id) ON DELETE CASCADE,
    amount     BIGINT NOT NULL
);
CREATE INDEX cash_payouts_entry_idx ON cash_payouts (entry_id);

ALTER TABLE unit_activities
    ADD COLUMN pocket_id BIGINT REFERENCES pockets (id), -- dibayar dari
    ADD COLUMN category  TEXT;
UPDATE unit_activities SET category = 'Maintenance' WHERE cost IS NOT NULL;

ALTER TABLE bookings
    ADD COLUMN cancel_reason TEXT,
    ADD COLUMN kept          BIGINT CHECK (kept >= 0); -- yang tetap diterima setelah dibatalkan
