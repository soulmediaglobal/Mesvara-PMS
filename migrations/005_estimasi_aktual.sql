-- Tahap 3: estimasi dikunci sebagai patokan, lalu aktual diisi per barang di kolom terpisah.
CREATE TABLE proposals (
    villa_id  BIGINT PRIMARY KEY REFERENCES villas (id),
    locked_at TIMESTAMPTZ, -- kosong: estimasi masih bisa diubah
    locked_by BIGINT REFERENCES users (id)
);

ALTER TABLE proposal_items
    ADD COLUMN extra         BOOLEAN NOT NULL DEFAULT FALSE, -- barang susulan di luar estimasi
    ADD COLUMN actual_status TEXT CHECK (actual_status IN ('ada', 'owner', 'manajemen', 'batal')), -- kosong: belum diisi
    ADD COLUMN actual_qty    INT CHECK (actual_qty > 0),
    ADD COLUMN actual_price  BIGINT CHECK (actual_price > 0), -- harga satuan sebenarnya, rupiah
    ADD COLUMN receipt_id    BIGINT UNIQUE REFERENCES villa_files (id);

-- Villa yang sudah melewati tahap 3 dianggap sudah menyimpan estimasinya.
INSERT INTO proposals (villa_id, locked_at, locked_by)
SELECT DISTINCT ON (villa_id) villa_id, finished_at, finished_by
FROM villa_stages WHERE stage = 3 AND finished_at IS NOT NULL
ORDER BY villa_id, id DESC;
