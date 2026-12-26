-- Section "Dompet" di tab Profile: tiap dompet punya pihak (pemilik, manajemen, ota) dan jenis (bank, kas, ewallet).
ALTER TABLE pockets
    DROP CONSTRAINT pockets_kind_check,
    ADD COLUMN party      TEXT,
    ADD COLUMN account_id BIGINT REFERENCES owner_accounts (id), -- rekening pemilik, isinya dibaca dari owner_accounts
    ALTER COLUMN opening DROP NOT NULL, -- kosong berarti saldo awal belum diisi
    ALTER COLUMN opening DROP DEFAULT,
    ADD UNIQUE (unit_id, account_id);
UPDATE pockets SET party = CASE kind WHEN 'pemilik' THEN 'pemilik' WHEN 'ota' THEN 'ota' ELSE 'manajemen' END;
UPDATE pockets SET kind = 'bank' WHERE kind = 'pemilik';
UPDATE pockets SET name = 'Dompet ' || ota WHERE kind = 'ota';
UPDATE pockets p SET opening = NULL WHERE opening = 0 AND NOT EXISTS (SELECT 1 FROM cash_books WHERE unit_id = p.unit_id);
ALTER TABLE pockets
    ALTER COLUMN party SET NOT NULL,
    ADD CONSTRAINT pockets_kind_check CHECK (kind IN ('bank', 'kas', 'ewallet', 'ota')),
    ADD CONSTRAINT pockets_party_check CHECK (party IN ('pemilik', 'manajemen', 'ota') AND (party = 'ota') = (kind = 'ota')),
    ADD CONSTRAINT pockets_account_check CHECK (account_id IS NULL OR (party = 'pemilik' AND kind = 'bank'));
