-- Tipe Super Admin di Data Karyawan: satu profil untuk akun r00t. Hanya r00t yang bisa melihatnya, dijaga di access.go dan account.go.
ALTER TABLE employees ADD COLUMN super BOOLEAN NOT NULL DEFAULT FALSE, ADD CHECK (NOT (super AND owner));
CREATE UNIQUE INDEX employees_super_idx ON employees (super) WHERE super;
-- Emailnya disalin, karena email di data karyawan dan di akun loginnya selalu sama.
INSERT INTO employees (name, email, user_id, super)
    SELECT COALESCE(name, 'Ray'), email, id, TRUE FROM users u WHERE username = 'r00t' AND role = 'super_admin' AND NOT EXISTS (SELECT 1 FROM employees WHERE user_id = u.id);
