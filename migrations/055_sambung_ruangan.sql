-- Kategori ruangan menunjuk ke daftar di Konfigurasi, jadi bisa ditambah dan namanya ikut berubah kalau diganti di sana.
-- Kolom kind tetap diisi saat disimpan. Untuk Kamar Tidur dan Area Lain isinya selalu sama dengan di Konfigurasi, karena namanya dikunci,
-- jadi aturan sewa per kamar dan subkategori tetap membacanya. Untuk kategori lain yang tampil selalu nama dari kind_id.
ALTER TABLE unit_rooms DROP CONSTRAINT unit_rooms_kind_check;
ALTER TABLE unit_rooms ADD COLUMN kind_id BIGINT REFERENCES property_options (id);
CREATE INDEX unit_rooms_kind_idx ON unit_rooms (kind_id);

-- Dicocokkan lewat urutan pilihan bawaan, bukan namanya, karena namanya bisa sudah diganti di Konfigurasi.
UPDATE unit_rooms r SET kind_id = o.id
FROM (SELECT id, row_number() OVER (ORDER BY id) AS pos FROM property_options WHERE list = 'ruangan' AND builtin) o
JOIN unnest(ARRAY['Kamar Tidur', 'Ruang Tamu', 'Kamar Mandi', 'Ruang Makan', 'Luar Ruangan', 'Ruang Hiburan', 'Area Lain']) WITH ORDINALITY AS n (name, pos) ON n.pos = o.pos
WHERE r.kind = n.name;
ALTER TABLE unit_rooms ALTER COLUMN kind_id SET NOT NULL;
