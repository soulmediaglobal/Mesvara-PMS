-- Sumber permintaan di pendaftaran menunjuk ke daftar di Konfigurasi, jadi namanya ikut berubah kalau diganti di sana.
-- Kolom source yang lama dibiarkan. Isinya hanya dipakai kalau sumbernya tidak ketemu di daftar.
ALTER TABLE villas ADD COLUMN source_id BIGINT REFERENCES property_options (id);
CREATE INDEX villas_source_idx ON villas (source_id);

-- Dicocokkan lewat urutan pilihan bawaan, bukan namanya, karena namanya bisa sudah diganti di Konfigurasi.
UPDATE villas v SET source_id = o.id
FROM (SELECT id, row_number() OVER (ORDER BY id) AS pos FROM property_options WHERE list = 'sumber' AND builtin) o
JOIN unnest(ARRAY['Instagram Utama Mesvara', 'Instagram Fely', 'Instagram Agas', 'Whatsapp Admin', 'Whatsapp Fely', 'Whatsapp Agas', 'Offline Meeting'])
    WITH ORDINALITY AS n (name, pos) ON n.pos = o.pos
WHERE v.source = n.name;
