-- Tahap 4, Penandatanganan PKS. Kolom boleh kosong karena data bisa disimpan setengah jadi.
ALTER TABLE villa_files
    ADD COLUMN content_type  TEXT NOT NULL DEFAULT 'image/jpeg' CHECK (content_type IN ('image/jpeg', 'application/pdf')),
    ADD COLUMN original_name TEXT; -- hanya untuk PDF

CREATE TABLE agreements (
    villa_id    BIGINT PRIMARY KEY REFERENCES villas (id),
    signed_on   DATE,
    signed_time TIME, -- WIB
    valid_from  DATE,
    valid_until DATE,
    owner_share NUMERIC(5, 2) CHECK (owner_share > 0 AND owner_share < 100), -- persen. Kosong: masih mengikuti tahap 2
    CHECK (valid_until > valid_from)
);

CREATE TABLE agreement_files (
    file_id  BIGINT PRIMARY KEY REFERENCES villa_files (id),
    villa_id BIGINT NOT NULL REFERENCES agreements (villa_id),
    kind     TEXT NOT NULL CHECK (kind IN ('manajemen', 'owner', 'dokumentasi')), -- PKS bertanda tangan manajemen, pemilik, atau foto dokumentasi
    pos      INT NOT NULL,
    tag      TEXT
);
CREATE INDEX agreement_files_villa_idx ON agreement_files (villa_id);
