-- Menu "Manajemen Pengguna": akun login dengan jenis akses. Yang dari pegawai memakai nama dan nomor HP di data karyawan.
ALTER TABLE users DROP CONSTRAINT users_role_check;
UPDATE users SET role = CASE role WHEN 'admin' THEN 'Admin' WHEN 'staf' THEN 'Staf Lain' ELSE role END;
ALTER TABLE users
    ADD CONSTRAINT users_role_check CHECK (role IN ('super_admin', 'Admin', 'Finance', 'Operasional', 'Cleaning Service', 'Staf Lain', 'owner')), -- sama dengan accessTypes di account.go. owner: pemilik property, belum bisa masuk
    ADD COLUMN name        TEXT, -- kosong untuk yang dari pegawai
    ADD COLUMN phone       TEXT, -- kosong untuk yang dari pegawai
    ADD COLUMN must_change BOOLEAN NOT NULL DEFAULT FALSE, -- password awal, wajib diganti saat masuk
    ADD COLUMN version     INT NOT NULL DEFAULT 1,
    ADD COLUMN updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN updated_by  BIGINT REFERENCES users (id);
COMMENT ON COLUMN users.email IS 'Dipakai untuk login. Yang dari pegawai selalu sama dengan employees.email';

ALTER TABLE employees
    ADD COLUMN email   TEXT,
    ADD COLUMN user_id BIGINT UNIQUE REFERENCES users (id); -- akun loginnya, satu pegawai satu akun
-- Yang masuk lewat rekrutmen sudah punya email di sana.
UPDATE employees e SET email = c.email FROM candidates c WHERE c.employee_id = e.id;

ALTER TABLE auth_log ADD COLUMN actor_id BIGINT REFERENCES users (id); -- siapa yang mengubah akun ini
