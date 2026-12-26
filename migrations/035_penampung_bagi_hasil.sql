-- Dompet manajemen yang khusus menampung jatah bagi hasil manajemen, supaya tidak tercampur dengan uang operasional villa.
ALTER TABLE pockets ADD COLUMN for_share BOOLEAN NOT NULL DEFAULT FALSE CHECK (NOT for_share OR party = 'manajemen');
UPDATE pockets SET for_share = TRUE WHERE party = 'manajemen' AND name ILIKE '%bagi hasil%';
