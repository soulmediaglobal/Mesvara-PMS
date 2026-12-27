-- Menu "Konfigurasi", bagian "Vendor": pihak luar yang dipanggil atau dibayar per layanan. Berdiri sendiri, belum terhubung ke data property.
CREATE TABLE vendors (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT NOT NULL,
    fields     TEXT[] NOT NULL CHECK (cardinality(fields) > 0), -- bidang, pilihan awalnya vendorFields di vendor.go
    contact    TEXT, -- nama orang yang dihubungi
    phone      TEXT,
    email      TEXT,
    note       TEXT,
    active     BOOLEAN NOT NULL DEFAULT TRUE,
    version    INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT REFERENCES users (id) -- kosong untuk isi awal yang belum pernah diubah
);
CREATE UNIQUE INDEX vendors_name ON vendors (lower(name));

-- Provider internet pindah dari Pengaturan Property ke sini.
INSERT INTO vendors (name, fields, active) SELECT name, ARRAY['Internet'], active FROM property_options WHERE list = 'provider' ORDER BY id;
DELETE FROM property_options WHERE list = 'provider';
