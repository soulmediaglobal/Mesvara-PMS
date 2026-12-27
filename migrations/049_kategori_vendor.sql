-- Kategori vendor diatur dari layar, masing-masing satu sub menu dengan urutan id. Sebelumnya tertulis di kode.
CREATE TABLE vendor_categories (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT NOT NULL,
    version    INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT REFERENCES users (id) -- kosong untuk isi awal yang belum pernah diubah
);
CREATE UNIQUE INDEX vendor_categories_name ON vendor_categories (lower(name));
INSERT INTO vendor_categories (name) VALUES ('Internet'), ('Service AC'), ('Service Kolam Renang'), ('Maintenance Listrik');
INSERT INTO vendor_categories (name) SELECT DISTINCT field FROM vendors ON CONFLICT DO NOTHING;

ALTER TABLE vendors ADD COLUMN category_id BIGINT REFERENCES vendor_categories (id);
UPDATE vendors v SET category_id = c.id FROM vendor_categories c WHERE lower(c.name) = lower(v.field);
DROP INDEX vendors_name;
ALTER TABLE vendors ALTER COLUMN category_id SET NOT NULL, DROP COLUMN field;
CREATE UNIQUE INDEX vendors_name ON vendors (category_id, lower(name));
