-- Halaman profile karyawan: foto, alamat, kontak darurat, kontrak, gaji, rekening, dan dokumen.
ALTER TABLE employees
    ADD COLUMN photo_id        BIGINT REFERENCES candidate_files (id),
    ADD COLUMN address         TEXT,
    ADD COLUMN emergency_name  TEXT,
    ADD COLUMN emergency_phone TEXT, -- selalu berawalan +
    ADD COLUMN contract_from   DATE,
    ADD COLUMN contract_until  DATE, -- hanya untuk Kontrak
    ADD COLUMN probation_until DATE, -- hanya untuk Tetap
    ADD COLUMN pay             BIGINT CHECK (pay > 0), -- rupiah
    ADD COLUMN pay_per         TEXT CHECK (pay_per IN ('bulan', 'hari', 'kunjungan')),
    ADD COLUMN bank            TEXT,
    ADD COLUMN account_number  TEXT,
    ADD COLUMN account_holder  TEXT,
    ADD CHECK (contract_until > contract_from);

-- Filenya di candidate_files, sama dengan dokumen calon karyawan.
CREATE TABLE employee_documents (
    file_id     BIGINT PRIMARY KEY REFERENCES candidate_files (id),
    employee_id BIGINT NOT NULL REFERENCES employees (id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('cv', 'ktp', 'contract')),
    pos         INT NOT NULL
);
CREATE INDEX employee_documents_employee_idx ON employee_documents (employee_id);
CREATE TRIGGER audit_row AFTER INSERT OR UPDATE OR DELETE ON employee_documents FOR EACH ROW EXECUTE FUNCTION audit_row();

-- Calon yang sudah jadi karyawan: dokumen, kontrak, dan rekeningnya pindah ke halaman karyawan, supaya hanya ada satu tempat.
-- Gaji disalin, karena yang di rekrutmen adalah catatan penawarannya.
UPDATE employees e SET contract_from = c.contract_from, contract_until = c.contract_until, probation_until = c.probation_until,
    pay = c.pay, pay_per = c.pay_per, bank = c.bank, account_number = c.account_number, account_holder = c.account_holder
    FROM candidates c WHERE c.employee_id = e.id;
INSERT INTO employee_documents (file_id, employee_id, kind, pos)
    SELECT d.file_id, c.employee_id, d.kind, d.pos FROM candidate_documents d JOIN candidates c ON c.id = d.candidate_id WHERE c.employee_id IS NOT NULL;
DELETE FROM candidate_documents d USING candidates c WHERE c.id = d.candidate_id AND c.employee_id IS NOT NULL;
UPDATE candidates SET contract_from = NULL, contract_until = NULL, probation_until = NULL, bank = NULL, account_number = NULL, account_holder = NULL WHERE employee_id IS NOT NULL;
