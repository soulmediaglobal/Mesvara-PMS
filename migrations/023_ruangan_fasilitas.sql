-- Tab Ruangan dan Fasilitas: kategori ruangan baru, dan fasilitas jadi daftar barang per property.
ALTER TABLE unit_rooms DROP CONSTRAINT unit_rooms_kind_check;
ALTER TABLE unit_rooms ADD COLUMN subkind TEXT; -- hanya untuk Area Lain, misalnya Kolam Renang
UPDATE unit_rooms SET subkind = 'Dapur' WHERE kind = 'Dapur';
UPDATE unit_rooms SET kind = CASE kind
    WHEN 'Kamar tidur' THEN 'Kamar Tidur'
    WHEN 'Kamar mandi' THEN 'Kamar Mandi'
    WHEN 'Ruang bersama' THEN 'Ruang Tamu'
    WHEN 'Area luar' THEN 'Luar Ruangan'
    WHEN 'Dapur' THEN 'Area Lain' END;
ALTER TABLE unit_rooms
    ADD CONSTRAINT unit_rooms_kind_check CHECK (kind IN ('Kamar Tidur', 'Ruang Tamu', 'Kamar Mandi', 'Ruang Makan', 'Luar Ruangan', 'Ruang Hiburan', 'Area Lain')),
    ADD CONSTRAINT unit_rooms_subkind_check CHECK ((kind = 'Area Lain') = (subkind IS NOT NULL));

CREATE TABLE unit_items (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    unit_id    BIGINT NOT NULL REFERENCES villa_units (id), -- property yang punya fasilitas tidak bisa dihapus
    room_id    BIGINT REFERENCES unit_rooms (id) ON DELETE SET NULL, -- kosong berarti bisa dipakai di mana saja
    name       TEXT NOT NULL,
    brand      TEXT,
    qty        INT NOT NULL DEFAULT 1 CHECK (qty > 0),
    version    INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT NOT NULL REFERENCES users (id)
);
CREATE INDEX unit_items_unit_idx ON unit_items (unit_id);
CREATE INDEX unit_items_room_idx ON unit_items (room_id);

-- Fasilitas yang sudah diisi pindah ke daftar baru bersama ruangannya. Detailnya jadi merek.
INSERT INTO unit_items (unit_id, room_id, name, brand, updated_by)
SELECT r.unit_id, r.id, f.name, f.detail, r.updated_by FROM unit_room_facilities f JOIN unit_rooms r ON r.id = f.room_id ORDER BY f.room_id, f.pos;
DROP TABLE unit_room_facilities;
