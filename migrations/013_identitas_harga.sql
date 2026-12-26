-- Management Property: tab Identitas dan tab Cara sewa & harga.
CREATE TABLE unit_configs (
    unit_id    BIGINT PRIMARY KEY REFERENCES villa_units (id) ON DELETE CASCADE, -- yang sudah berisi dijaga di saveUnits
    version    INT NOT NULL DEFAULT 1, -- mencegah dua orang saling menimpa
    capacity   INT CHECK (capacity > 0),
    check_in   TIME, -- WIB
    check_out  TIME,
    deposit    BIGINT CHECK (deposit > 0), -- rupiah, kosong berarti tidak ada
    rules      TEXT,
    rent_mode  TEXT CHECK (rent_mode IN ('utuh', 'kamar', 'dua')), -- dua: utuh dan per kamar
    updated_at TIMESTAMPTZ,
    updated_by BIGINT REFERENCES users (id)
);

-- Harga standar, hanya pembanding. room_id kosong berarti disewa utuh.
CREATE TABLE unit_prices (
    unit_id BIGINT NOT NULL REFERENCES villa_units (id) ON DELETE CASCADE,
    room_id BIGINT REFERENCES unit_rooms (id) ON DELETE CASCADE,
    weekday BIGINT CHECK (weekday > 0),
    weekend BIGINT CHECK (weekend > 0), -- menginap Jumat malam dan Sabtu malam
    weekly  BIGINT CHECK (weekly > 0),
    monthly BIGINT CHECK (monthly > 0),
    yearly  BIGINT CHECK (yearly > 0),
    UNIQUE NULLS NOT DISTINCT (unit_id, room_id)
);
CREATE INDEX unit_prices_room_idx ON unit_prices (room_id);
