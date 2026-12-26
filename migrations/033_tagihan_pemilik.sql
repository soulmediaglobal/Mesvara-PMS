-- Dompet pemilik dihapus. Uang villa yang dipegang pemilik dihitung sebagai tagihan, bukan saldo.
ALTER TABLE unit_listings ADD COLUMN pay_owner BOOLEAN NOT NULL DEFAULT FALSE; -- OTA mencairkan langsung ke rekening pemilik
ALTER TABLE bookings ADD COLUMN pay_owner BOOLEAN NOT NULL DEFAULT FALSE; -- dikunci saat booking dicatat, seperti komisi
ALTER TABLE cash_books ADD COLUMN opening_due BIGINT NOT NULL DEFAULT 0; -- tagihan ke pemilik di tanggal mulai. Minus: manajemen yang harus transfer
ALTER TABLE unit_activities ADD COLUMN owner_side BOOLEAN NOT NULL DEFAULT FALSE; -- dibayar pemilik dari uang villa
ALTER TABLE cash_entries
    ADD COLUMN owner_side BOOLEAN NOT NULL DEFAULT FALSE, -- uangnya diterima atau dibayar pemilik, tidak lewat dompet
    ADD COLUMN account_id BIGINT REFERENCES owner_accounts (id), -- rekening pemilik yang dituju, hanya informasi
    DROP CONSTRAINT cash_entries_kind_check,
    ADD CONSTRAINT cash_entries_kind_check CHECK (kind IN ('masuk', 'keluar', 'pindah', 'cair', 'bagi', 'titip', 'titip_kembali', 'titip_pakai', 'bayar', 'kembali', 'penyesuaian', 'setor'));

-- Isi lama yang tidak punya tempat lagi disimpan di sini, tidak dibaca aplikasi.
CREATE TABLE owner_pocket_archive (
    id     BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source TEXT NOT NULL, -- pockets atau cash_entries
    data   JSONB NOT NULL
);
INSERT INTO owner_pocket_archive (source, data) SELECT 'pockets', to_jsonb(p) FROM pockets p WHERE party = 'pemilik' ORDER BY id;
INSERT INTO owner_pocket_archive (source, data) SELECT 'cash_entries', to_jsonb(e) FROM cash_entries e
    WHERE EXISTS (SELECT 1 FROM pockets WHERE party = 'pemilik' AND id IN (e.from_id, e.to_id)) ORDER BY id;

CREATE TEMP TABLE moved ON COMMIT DROP AS
    SELECT e.id, e.kind, e.category, f.id IS NOT NULL AS from_owner, t.id IS NOT NULL AS to_owner, t.account_id
    FROM cash_entries e LEFT JOIN pockets f ON f.id = e.from_id AND f.party = 'pemilik' LEFT JOIN pockets t ON t.id = e.to_id AND t.party = 'pemilik'
    WHERE f.id IS NOT NULL OR t.id IS NOT NULL;
-- Saldo yang disesuaikan, dan uang yang hanya berputar di dompet pemilik, tidak mengubah tagihan.
DELETE FROM cash_entries e USING moved m WHERE e.id = m.id AND (m.kind = 'penyesuaian' OR (m.kind = 'pindah' AND m.from_owner AND m.to_owner) OR (m.kind = 'titip' AND m.category = 'Dana Pemilik' AND m.to_owner)
    OR (m.kind = 'titip_kembali' AND m.category = 'Dana Pemilik' AND m.from_owner));
UPDATE cash_entries e SET
    kind = CASE WHEN m.kind = 'pindah' THEN CASE WHEN m.from_owner THEN 'setor' ELSE 'bagi' END ELSE m.kind END,
    category = CASE WHEN m.kind = 'pindah' THEN CASE WHEN m.from_owner THEN NULL ELSE 'Pemilik' END ELSE e.category END,
    from_id = CASE WHEN m.from_owner THEN NULL ELSE e.from_id END,
    to_id = CASE WHEN m.to_owner THEN NULL ELSE e.to_id END,
    account_id = m.account_id,
    owner_side = CASE
        WHEN m.kind IN ('pindah', 'titip', 'titip_kembali') THEN COALESCE(m.category = 'Deposit Tamu', FALSE)
        WHEN m.kind = 'keluar' THEN e.payer <> 'Pemilik'
        WHEN m.kind = 'bagi' THEN m.from_owner
        ELSE TRUE END
FROM moved m WHERE e.id = m.id;
UPDATE cash_entries SET category = 'Investasi Tambahan' WHERE kind = 'titip' AND category = 'Dana Pemilik';
UPDATE unit_activities a SET owner_side = a.payer <> 'Pemilik', pocket_id = NULL FROM pockets p WHERE p.id = a.pocket_id AND p.party = 'pemilik';

DELETE FROM pockets WHERE party = 'pemilik';
ALTER TABLE pockets
    DROP CONSTRAINT pockets_account_check,
    DROP CONSTRAINT pockets_party_check,
    DROP COLUMN account_id,
    ADD CONSTRAINT pockets_party_check CHECK (party IN ('manajemen', 'ota') AND (party = 'ota') = (kind = 'ota'));
ALTER TABLE cash_entries ADD CONSTRAINT cash_entries_owner_check CHECK (NOT owner_side OR from_id IS NULL OR to_id IS NULL);
