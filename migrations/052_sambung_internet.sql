-- Provider internet di Profile menunjuk ke vendor di Konfigurasi, jadi namanya ikut berubah kalau diganti di sana.
-- purpose menandai kategori yang dipakai form lain. Namanya boleh diganti, tapi kategorinya tidak bisa dihapus.
ALTER TABLE vendor_categories ADD COLUMN purpose TEXT UNIQUE CHECK (purpose IN ('internet'));
UPDATE vendor_categories SET purpose = 'internet' WHERE id = (SELECT id FROM vendor_categories WHERE lower(name) = 'internet');
-- Kalau namanya sudah diganti, dikenali dari provider bawaannya.
UPDATE vendor_categories SET purpose = 'internet' WHERE NOT EXISTS (SELECT 1 FROM vendor_categories WHERE purpose = 'internet')
    AND id = (SELECT category_id FROM vendors WHERE lower(name) IN ('indihome', 'biznet', 'citranet', 'myrepublic', 'first media') GROUP BY category_id ORDER BY count(*) DESC, category_id LIMIT 1);
INSERT INTO vendor_categories (name, purpose) SELECT 'Internet', 'internet' WHERE NOT EXISTS (SELECT 1 FROM vendor_categories WHERE purpose = 'internet');

ALTER TABLE unit_configs ADD COLUMN internet_vendor_id BIGINT REFERENCES vendors (id);
CREATE INDEX unit_configs_vendor_idx ON unit_configs (internet_vendor_id);
-- Kolom internet_provider yang lama hanya dibaca kalau vendornya belum dipilih.
UPDATE unit_configs u SET internet_vendor_id = v.id
FROM vendors v JOIN vendor_categories c ON c.id = v.category_id AND c.purpose = 'internet'
WHERE lower(btrim(u.internet_provider)) = lower(v.name);
