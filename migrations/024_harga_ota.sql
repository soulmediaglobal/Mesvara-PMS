-- Tab Pengaturan Harga Sewa: komisi dan harga pasang per listing OTA, dan riwayat perubahannya.
ALTER TABLE unit_listings
    ADD COLUMN commission  INT CHECK (commission BETWEEN 0 AND 9999), -- seperseratus persen, 1750 berarti 17,5%. Kosong berarti belum diisi
    ADD COLUMN set_weekday BIGINT CHECK (set_weekday > 0), -- harga pasang yang diketik sendiri. Kosong berarti dihitung otomatis
    ADD COLUMN set_weekend BIGINT CHECK (set_weekend > 0);

-- Siapa mengubah harga atau komisi apa dan kapan. Hanya ditambah, tidak pernah diubah.
CREATE TABLE unit_price_log (
    id       BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    unit_id  BIGINT NOT NULL REFERENCES villa_units (id) ON DELETE CASCADE, -- yang sudah berisi dijaga di saveUnits
    ota      TEXT, -- kosong berarti harga standar
    sold     TEXT NOT NULL, -- 'Utuh' atau nama kamarnya saat itu
    field    TEXT NOT NULL CHECK (field IN ('weekday', 'weekend', 'weekly', 'monthly', 'yearly', 'commission', 'setWeekday', 'setWeekend')),
    previous BIGINT,
    value    BIGINT,
    at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    by       BIGINT NOT NULL REFERENCES users (id)
);
CREATE INDEX unit_price_log_unit_idx ON unit_price_log (unit_id);
CREATE INDEX unit_price_log_ota_idx ON unit_price_log (ota) WHERE field = 'commission';
