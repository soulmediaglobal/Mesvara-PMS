-- Fasilitas dan barang tampil sebagai satu daftar, "Fasilitas & Barang". Kolom list jadi jenisnya: 'fasilitas' cukup ada atau tidak,
-- 'barang' punya jumlah, merek, dan lokasi. Satu nama hanya boleh ada di salah satunya.
DELETE FROM property_options WHERE list = 'fasilitas' AND builtin AND name IN
    ('Kamar mandi dalam', 'Kamar mandi luar', 'Kolam renang', 'Dapur', 'Ruang tamu', -- sudah ada di kategori ruangan
     'WiFi',        -- sudah ada di provider internet
     'Air panas');  -- sama dengan Water Heater
DELETE FROM property_options f USING property_options b WHERE f.list = 'fasilitas' AND b.list = 'barang' AND lower(f.name) = lower(b.name); -- AC dan TV
CREATE UNIQUE INDEX property_options_facility ON property_options (lower(name)) WHERE list IN ('fasilitas', 'barang');
