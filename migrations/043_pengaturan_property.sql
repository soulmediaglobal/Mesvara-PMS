-- Menu "Konfigurasi", bagian "Pengaturan Property": daftar pilihan yang dipakai di form property.
-- Langkah 1: berdiri sendiri. Form yang ada masih memakai daftar di kode, dan disambungkan satu per satu nanti.
CREATE TABLE property_options (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    list       TEXT NOT NULL CHECK (list IN ('sumber', 'jenis', 'ruangan', 'fasilitas', 'barang', 'ota', 'provider')),
    name       TEXT NOT NULL,
    builtin    BOOLEAN NOT NULL DEFAULT FALSE, -- isi awal dari kode, tidak bisa dihapus
    fixed_name BOOLEAN NOT NULL DEFAULT FALSE, -- namanya dipakai hitungan atau logo, tidak bisa diganti
    required   BOOLEAN NOT NULL DEFAULT FALSE, -- tidak bisa dinonaktifkan
    active     BOOLEAN NOT NULL DEFAULT TRUE,
    version    INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT REFERENCES users (id) -- kosong untuk isi awal yang belum pernah diubah
);
CREATE UNIQUE INDEX property_options_name ON property_options (list, lower(name));

-- Urutannya sama dengan daftar di kode.
INSERT INTO property_options (list, name, builtin)
SELECT x.list, n.name, TRUE FROM (VALUES
    (1, 'sumber', ARRAY['Instagram Utama Mesvara', 'Instagram Fely', 'Instagram Agas', 'Whatsapp Admin', 'Whatsapp Fely', 'Whatsapp Agas', 'Offline Meeting']),
    (2, 'jenis', ARRAY['Villa', 'Cottage', 'Resort', 'Guesthouse', 'Coliving', 'Apartemen']),
    (3, 'ruangan', ARRAY['Kamar Tidur', 'Ruang Tamu', 'Kamar Mandi', 'Ruang Makan', 'Luar Ruangan', 'Ruang Hiburan', 'Area Lain']),
    (4, 'fasilitas', ARRAY['Kamar mandi dalam', 'Kamar mandi luar', 'Kolam renang', 'Dapur', 'Ruang tamu', 'AC', 'Air panas', 'WiFi', 'TV', 'Taman', 'Parkir mobil']),
    (5, 'barang', ARRAY['AC', 'TV', 'Kulkas', 'Setrika', 'Dispenser', 'Water Heater', 'Mesin Cuci', 'Kipas Angin', 'Rice Cooker', 'Microwave', 'Kompor', 'Hair Dryer']),
    (6, 'ota', ARRAY['Vilacation', 'Airbnb', 'Booking.com', 'Agoda', 'Traveloka', 'Tiket.com', 'Trip.com', 'Lainnya']),
    (7, 'provider', ARRAY['IndiHome', 'Biznet', 'Citranet', 'MyRepublic', 'First Media'])
) AS x (pos, list, names), unnest(x.names) WITH ORDINALITY AS n (name, pos) ORDER BY x.pos, n.pos;

-- Kamar Tidur menentukan sewa per kamar, Area Lain menentukan subkategori, dan nama OTA terhubung ke dompet dan logo.
UPDATE property_options SET fixed_name = TRUE WHERE list = 'ota' OR (list = 'ruangan' AND name IN ('Kamar Tidur', 'Area Lain'));
UPDATE property_options SET required = TRUE WHERE list = 'ruangan' AND fixed_name;
