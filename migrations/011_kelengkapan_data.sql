-- Management Property, tab Kelengkapan data: ruangan, fasilitas, dan foto per property.
ALTER TABLE villa_units ADD COLUMN rooms_created BOOLEAN NOT NULL DEFAULT FALSE; -- kamar tidur awal sudah dibuat, supaya yang dihapus staf tidak muncul lagi

CREATE TABLE unit_rooms (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    unit_id    BIGINT NOT NULL REFERENCES villa_units (id) ON DELETE CASCADE, -- yang sudah berisi dijaga di saveUnits
    name       TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('Kamar tidur', 'Kamar mandi', 'Ruang bersama', 'Dapur', 'Area luar')),
    version    INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT NOT NULL REFERENCES users (id)
);
CREATE INDEX unit_rooms_unit_idx ON unit_rooms (unit_id);

CREATE TABLE unit_room_facilities (
    room_id BIGINT NOT NULL REFERENCES unit_rooms (id) ON DELETE CASCADE,
    pos     INT NOT NULL,
    name    TEXT NOT NULL,
    detail  TEXT, -- misalnya merek, ukuran, atau provider
    PRIMARY KEY (room_id, pos)
);

CREATE TABLE unit_room_photos (
    file_id BIGINT PRIMARY KEY REFERENCES villa_files (id), -- satu foto hanya untuk satu ruangan
    room_id BIGINT NOT NULL REFERENCES unit_rooms (id) ON DELETE CASCADE,
    pos     INT NOT NULL -- 0 adalah sampul
);
CREATE INDEX unit_room_photos_room_idx ON unit_room_photos (room_id);
