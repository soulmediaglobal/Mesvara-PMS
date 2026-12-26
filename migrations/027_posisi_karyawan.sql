-- Halaman "Setting Posisi Karyawan". Jabatan ketikan diganti pilihan dari daftar ini.
CREATE TABLE positions (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT REFERENCES users (id) -- kosong berarti isi awal
);
CREATE UNIQUE INDEX positions_name_key ON positions (lower(name));
INSERT INTO positions (name) VALUES ('Manajer'), ('Admin'), ('PIC Property'), ('Cleaning Service'), ('Tukang Kebun'), ('Teknisi'), ('Keamanan');
INSERT INTO positions (name) SELECT job FROM employees WHERE job IS NOT NULL ORDER BY id ON CONFLICT (lower(name)) DO NOTHING;

ALTER TABLE employees ADD COLUMN position_id BIGINT REFERENCES positions (id);
UPDATE employees e SET position_id = p.id FROM positions p WHERE lower(p.name) = lower(e.job);
ALTER TABLE employees DROP COLUMN job;
CREATE INDEX employees_position_idx ON employees (position_id);
