-- Owner Mesvara ada di daftar orang yang sama supaya bisa ditugaskan, tapi bukan karyawan dan tidak lewat rekrutmen.
ALTER TABLE employees ADD COLUMN owner BOOLEAN NOT NULL DEFAULT FALSE;
-- Agastya dan Fellyzania, dikonfirmasi Ray 25 Desember 2026.
UPDATE employees SET owner = TRUE WHERE person_id IN (SELECT id FROM people WHERE fixed);
