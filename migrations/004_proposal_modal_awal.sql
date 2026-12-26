-- Tahap 3, Proposal Modal Awal. Kolom boleh kosong karena data bisa disimpan setengah jadi.
-- Barisnya diperbarui, bukan dibuat ulang, karena tahap 5 akan menambahkan biaya aktual dan nota ke baris yang sama.
CREATE TABLE proposal_items (
    id       BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    villa_id BIGINT NOT NULL REFERENCES villas (id),
    pos      INT NOT NULL,
    name     TEXT,
    qty      INT CHECK (qty > 0),
    price    BIGINT CHECK (price > 0), -- estimasi harga satuan, rupiah
    status   TEXT CHECK (status IN ('ada', 'owner', 'manajemen')), -- sudah ada, owner beli sendiri, kita belikan
    note     TEXT
);
CREATE INDEX proposal_items_villa_idx ON proposal_items (villa_id);

-- Uang titipan owner untuk membeli barang. Bukan pendapatan manajemen.
CREATE TABLE owner_transfers (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    villa_id       BIGINT NOT NULL REFERENCES villas (id),
    pos            INT NOT NULL,
    sent_on        DATE,
    amount         BIGINT CHECK (amount > 0), -- rupiah
    sender         TEXT,
    bank           TEXT, -- rekening tujuan
    account_number TEXT,
    account_holder TEXT,
    proof_id       BIGINT UNIQUE REFERENCES villa_files (id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by     BIGINT NOT NULL REFERENCES users (id)
);
CREATE INDEX owner_transfers_villa_idx ON owner_transfers (villa_id);
