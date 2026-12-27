-- Vendor mengikuti sub menunya: satu vendor satu bidang. Ditambah alamat dan link Google Maps, dan kontaknya bisa lebih dari satu.
ALTER TABLE vendors
    ADD COLUMN field   TEXT, -- salah satu vendorFields di vendor.go
    ADD COLUMN wilayah TEXT REFERENCES wilayah (code), -- kodeposnya ikut dari sini
    ADD COLUMN address TEXT,
    ADD COLUMN map_url TEXT;
CREATE TABLE vendor_contacts (
    vendor_id BIGINT NOT NULL REFERENCES vendors (id) ON DELETE CASCADE,
    pos       INT NOT NULL,
    name      TEXT,
    phone     TEXT, -- bentuk +62812…
    kind      TEXT, -- contactKinds di vendor.go
    PRIMARY KEY (vendor_id, pos)
);

-- Email dan bidang di luar sub menu pindah ke catatan.
UPDATE vendors SET note = concat_ws('. ', note, 'Email: ' || email,
    'Bidang lain: ' || NULLIF(array_to_string(ARRAY(SELECT f FROM unnest(fields) f WHERE f NOT IN ('Internet', 'Service AC', 'Service Kolam Renang', 'Maintenance Listrik')), ', '), ''))
    WHERE email IS NOT NULL OR NOT fields <@ ARRAY['Internet', 'Service AC', 'Service Kolam Renang', 'Maintenance Listrik'];
UPDATE vendors SET fields = ARRAY(SELECT f FROM unnest(fields) WITH ORDINALITY x (f, pos) WHERE f IN ('Internet', 'Service AC', 'Service Kolam Renang', 'Maintenance Listrik') ORDER BY pos)
    WHERE fields && ARRAY['Internet', 'Service AC', 'Service Kolam Renang', 'Maintenance Listrik'];

-- Vendor dengan beberapa bidang disalin ke tiap sub menunya.
DROP INDEX vendors_name;
UPDATE vendors SET field = fields[1];
INSERT INTO vendors (name, fields, field, contact, phone, note, active, updated_at, updated_by)
SELECT v.name, v.fields, x.f, v.contact, v.phone, v.note, v.active, v.updated_at, v.updated_by FROM vendors v, unnest(v.fields) WITH ORDINALITY x (f, pos) WHERE x.pos > 1;
INSERT INTO vendor_contacts (vendor_id, pos, name, phone) SELECT id, 0, contact, phone FROM vendors WHERE contact IS NOT NULL OR phone IS NOT NULL;

ALTER TABLE vendors ALTER COLUMN field SET NOT NULL, DROP COLUMN fields, DROP COLUMN contact, DROP COLUMN phone, DROP COLUMN email;
CREATE UNIQUE INDEX vendors_name ON vendors (field, lower(name));
