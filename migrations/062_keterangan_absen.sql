-- Keterangan hari untuk absen: sakit, izin, cuti, atau libur. Diisi Admin, satu per karyawan per hari.
CREATE TABLE attendance_days (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    employee_id BIGINT NOT NULL REFERENCES employees (id) ON DELETE CASCADE,
    work_date   DATE NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('sakit', 'izin', 'cuti', 'libur')),
    note        TEXT,
    letter      TEXT, -- file foto surat dokter. Surat untuk beberapa hari memakai file yang sama
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT REFERENCES users (id),
    UNIQUE (employee_id, work_date),
    CHECK (letter IS NULL OR kind = 'sakit')
);
CREATE INDEX attendance_days_date_idx ON attendance_days (work_date);
CREATE TRIGGER audit_row AFTER INSERT OR UPDATE OR DELETE ON attendance_days FOR EACH ROW EXECUTE FUNCTION audit_row();
