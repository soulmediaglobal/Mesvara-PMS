-- Management Property, tab Booking: tamu dan blokir tanggal. Bentrok diperiksa di booking.go sambil mengunci villa_units.
CREATE TABLE bookings (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    unit_id      BIGINT NOT NULL REFERENCES villa_units (id), -- property dan ruangan yang punya booking tidak bisa dihapus
    room_id      BIGINT REFERENCES unit_rooms (id), -- kosong berarti utuh
    kind         TEXT NOT NULL CHECK (kind IN ('tamu', 'blokir')),
    start_on     DATE NOT NULL, -- check-in, atau hari pertama diblokir
    end_on       DATE NOT NULL, -- check-out, atau sehari setelah hari terakhir diblokir
    guest_name   TEXT,
    guest_phone  TEXT,
    guests       INT CHECK (guests > 0),
    source       TEXT,
    rate         TEXT CHECK (rate IN ('harian', 'mingguan', 'bulanan', 'tahunan', 'special')), -- dasar totalnya
    total        BIGINT CHECK (total > 0), -- rupiah, tidak ikut berubah saat harga standar diganti
    reason       TEXT, -- alasan blokir
    notes        TEXT,
    version      INT NOT NULL DEFAULT 1,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by   BIGINT NOT NULL REFERENCES users (id),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by   BIGINT NOT NULL REFERENCES users (id),
    cancelled_at TIMESTAMPTZ, -- yang dibatalkan tetap tercatat
    cancelled_by BIGINT REFERENCES users (id),
    CHECK (end_on > start_on),
    CHECK (kind = 'blokir' OR (guest_name IS NOT NULL AND rate IS NOT NULL))
);
CREATE INDEX bookings_unit_idx ON bookings (unit_id, start_on);
CREATE INDEX bookings_room_idx ON bookings (room_id);
