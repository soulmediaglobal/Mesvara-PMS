-- Menu Karyawan jadi satu daftar orang Mesvara, dengan status kerja dan riwayat penugasan.
ALTER TABLE employees
    ADD COLUMN status    TEXT CHECK (status IN ('Tetap', 'Harian', 'Vendor')),
    ADD COLUMN joined_on DATE,
    ADD COLUMN left_on   DATE,
    -- Nama yang sama di peserta visit dan penanggung jawab persiapan. Kosong hanya untuk nama kembar dari data lama.
    ADD COLUMN person_id BIGINT UNIQUE REFERENCES people (id) ON DELETE SET NULL,
    ALTER COLUMN updated_by DROP NOT NULL, -- kosong berarti dibuat oleh pemasangan ini
    ADD CHECK (left_on >= joined_on);

INSERT INTO people (name) SELECT name FROM employees ORDER BY id ON CONFLICT (lower(name)) DO NOTHING;
UPDATE employees e SET person_id = p.id FROM people p
    WHERE lower(p.name) = lower(e.name) AND NOT EXISTS (SELECT 1 FROM employees x WHERE lower(x.name) = lower(e.name) AND x.id < e.id);
-- Agastya dan Fellyzania sudah jadi pilihan peserta visit, jadi ikut masuk daftar karyawan.
INSERT INTO employees (name, person_id)
    SELECT p.name, p.id FROM people p WHERE p.fixed AND NOT EXISTS (SELECT 1 FROM employees WHERE person_id = p.id) ORDER BY p.name;

-- Penugasan sekarang dan yang sudah selesai. Yang sekarang (ended_on kosong) selalu sama dengan unit_team.
CREATE TABLE team_history (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    unit_id     BIGINT NOT NULL REFERENCES villa_units (id) ON DELETE CASCADE,
    role        TEXT NOT NULL,
    employee_id BIGINT NOT NULL REFERENCES employees (id),
    started_on  DATE, -- kosong berarti belum diketahui
    ended_on    DATE,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT REFERENCES users (id),
    CHECK (ended_on >= started_on)
);
CREATE UNIQUE INDEX team_history_current_idx ON team_history (unit_id, lower(role), employee_id) WHERE ended_on IS NULL;
CREATE INDEX team_history_employee_idx ON team_history (employee_id);
INSERT INTO team_history (unit_id, role, employee_id) SELECT unit_id, role, employee_id FROM unit_team ORDER BY unit_id, pos ON CONFLICT DO NOTHING;
