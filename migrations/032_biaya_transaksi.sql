-- Biaya di semua transaksi. amount selalu yang meninggalkan asalnya, jadi kalau biayanya ditambahkan, amount sudah termasuk biaya itu.
ALTER TABLE cash_entries ADD COLUMN fee_added BOOLEAN NOT NULL DEFAULT FALSE;
