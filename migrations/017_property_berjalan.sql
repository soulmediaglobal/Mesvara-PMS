-- Property yang sudah berjalan sebelum memakai sistem: datanya boleh menyusul, dan tanggal tahapnya bisa mundur.
ALTER TABLE villas
    ADD COLUMN running BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN absent  TEXT[] NOT NULL DEFAULT '{}'; -- yang ditandai "Belum ada", pilihannya absentGroups di running.go

-- Kosong berarti memakai tanggal finished_at. finished_at tetap waktu input aslinya.
ALTER TABLE villa_stages ADD COLUMN finished_on DATE;

-- Perpanjangan PKS. PKS pertama tetap di agreements (tahap 4). Kalau dua PKS bertemu di tanggal yang sama, yang berlaku yang mulai belakangan.
CREATE TABLE renewals (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    villa_id    BIGINT NOT NULL REFERENCES villas (id),
    signed_on   DATE,
    signed_time TIME, -- WIB
    valid_from  DATE NOT NULL,
    valid_until DATE NOT NULL,
    owner_share NUMERIC(5, 2) NOT NULL CHECK (owner_share > 0 AND owner_share < 100), -- persen
    absent      TEXT[] NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by  BIGINT NOT NULL REFERENCES users (id),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL REFERENCES users (id),
    CHECK (valid_until > valid_from)
);
CREATE INDEX renewals_villa_idx ON renewals (villa_id);

CREATE TABLE renewal_files (
    file_id    BIGINT PRIMARY KEY REFERENCES villa_files (id),
    renewal_id BIGINT NOT NULL REFERENCES renewals (id),
    kind       TEXT NOT NULL CHECK (kind IN ('manajemen', 'owner', 'dokumentasi')),
    pos        INT NOT NULL,
    tag        TEXT
);
CREATE INDEX renewal_files_renewal_idx ON renewal_files (renewal_id);

-- Penanggung biaya ketiga: dipotong dari pendapatan property sebelum bagi hasil.
ALTER TABLE unit_activities DROP CONSTRAINT unit_activities_payer_check;
ALTER TABLE unit_activities ADD CONSTRAINT unit_activities_payer_check
    CHECK (payer IN ('Pemilik', 'Manajemen', 'Kas Operasional Property'));
