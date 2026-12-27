-- Jenis property menunjuk ke daftar di Konfigurasi, jadi namanya ikut berubah kalau diganti di sana.
-- Kolom kind yang lama, dengan aturan 6 jenisnya, dibiarkan dan tidak dipakai lagi.
ALTER TABLE villa_units ADD COLUMN kind_id BIGINT REFERENCES property_options (id);
CREATE INDEX villa_units_kind_idx ON villa_units (kind_id);

-- Dicocokkan lewat urutan pilihan bawaan, bukan namanya, karena namanya bisa sudah diganti di Konfigurasi.
UPDATE villa_units u SET kind_id = o.id
FROM (SELECT id, row_number() OVER (ORDER BY id) AS pos FROM property_options WHERE list = 'jenis' AND builtin) o
JOIN unnest(ARRAY['Villa', 'Cottage', 'Resort', 'Guesthouse', 'Coliving', 'Apartemen']) WITH ORDINALITY AS n (name, pos) ON n.pos = o.pos
WHERE u.kind = n.name;
