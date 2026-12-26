-- Modal awal pemilik sebelum pencatatan dimulai, untuk property yang sudah berjalan. Hanya catatan, tidak mengubah saldo dompet.
CREATE TABLE owner_investments (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    unit_id        BIGINT NOT NULL REFERENCES villa_units (id), -- property yang punya catatan modal tidak bisa dihapus
    done_on        DATE, -- kosong hanya untuk angka yang dipindah dari cash_books.opening_invest
    amount         BIGINT NOT NULL CHECK (amount > 0), -- rupiah
    note           TEXT,
    sender         TEXT,
    bank           TEXT, -- rekening penerima, hanya informasi
    account_number TEXT,
    account_holder TEXT,
    proof_id       BIGINT UNIQUE REFERENCES villa_files (id),
    version        INT NOT NULL DEFAULT 1,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by     BIGINT NOT NULL REFERENCES users (id),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by     BIGINT NOT NULL REFERENCES users (id)
);
CREATE INDEX owner_investments_unit_idx ON owner_investments (unit_id);

INSERT INTO owner_investments (unit_id, amount, note, created_by, updated_by)
    SELECT unit_id, opening_invest, 'Total investasi sebelum pencatatan', updated_by, updated_by FROM cash_books WHERE opening_invest > 0;
ALTER TABLE cash_books DROP COLUMN opening_invest;

ALTER TABLE cash_entries ADD COLUMN sender TEXT; -- pengirim tambahan investasi pemilik
