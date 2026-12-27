-- PIC manajemen bisa lebih dari satu. Yang pertama (pos 0) kontak utama. PIC yang sudah diisi pindah jadi yang pertama.
CREATE TABLE management_pics (
    management_id BOOLEAN NOT NULL DEFAULT TRUE REFERENCES management (id) ON DELETE CASCADE,
    pos           INT NOT NULL,
    name          TEXT, -- wajib saat disimpan, kosong hanya untuk data lama
    phone         TEXT, -- bentuk +62812…
    email         TEXT,
    PRIMARY KEY (management_id, pos)
);
INSERT INTO management_pics (pos, name, phone, email)
SELECT 0, pic_name, pic_phone, pic_email FROM management WHERE COALESCE(pic_name, pic_phone, pic_email) IS NOT NULL;
ALTER TABLE management DROP COLUMN pic_name, DROP COLUMN pic_phone, DROP COLUMN pic_email;
