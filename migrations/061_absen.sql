-- Absen karyawan: jam server, selfie, dan lokasi GPS. Satu baris untuk tiap absen masuk atau pulang.
CREATE TABLE attendance_marks (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    employee_id  BIGINT NOT NULL REFERENCES employees (id) ON DELETE CASCADE,
    work_date    DATE NOT NULL, -- hari kerjanya. Pulang sesudah tengah malam tetap ikut hari masuknya
    kind         TEXT NOT NULL CHECK (kind IN ('masuk', 'pulang')),
    at           TIMESTAMPTZ NOT NULL, -- jam server, bukan jam HP
    device_at    TIMESTAMPTZ, -- jam HP, hanya untuk pembanding
    lat          DOUBLE PRECISION CHECK (lat BETWEEN -90 AND 90),
    lng          DOUBLE PRECISION CHECK (lng BETWEEN -180 AND 180),
    accuracy     INT CHECK (accuracy >= 0), -- meter, dari GPS
    place        TEXT, -- titik lokasi terdekat saat itu. Kosong kalau belum ada titik yang diatur
    distance     INT, -- meter, ke titik itu
    outside      BOOLEAN, -- di luar jangkauan titik itu. Kosong kalau belum ada titik
    file_name    TEXT, -- selfie. Kosong kalau diisi Admin
    original_at  TIMESTAMPTZ, -- jam sebelum dikoreksi
    reason       TEXT, -- alasan koreksi
    corrected_at TIMESTAMPTZ,
    corrected_by BIGINT REFERENCES users (id),
    UNIQUE (employee_id, work_date, kind),
    -- Tanpa selfie dan lokasi hanya boleh kalau diisi Admin dengan alasan.
    CHECK (reason IS NOT NULL OR (file_name IS NOT NULL AND lat IS NOT NULL AND lng IS NOT NULL AND accuracy IS NOT NULL))
);
CREATE INDEX attendance_marks_date_idx ON attendance_marks (work_date);
CREATE TRIGGER audit_row AFTER INSERT OR UPDATE OR DELETE ON attendance_marks FOR EACH ROW EXECUTE FUNCTION audit_row();

-- Tempat kerja yang dianggap wajar untuk absen: villa, kantor, atau tempat lain.
CREATE TABLE attendance_places (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT NOT NULL,
    lat        DOUBLE PRECISION NOT NULL CHECK (lat BETWEEN -90 AND 90),
    lng        DOUBLE PRECISION NOT NULL CHECK (lng BETWEEN -180 AND 180),
    radius     INT NOT NULL CHECK (radius BETWEEN 50 AND 5000), -- meter
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT REFERENCES users (id)
);
CREATE UNIQUE INDEX attendance_places_name_idx ON attendance_places (lower(name));
CREATE TRIGGER audit_row AFTER INSERT OR UPDATE OR DELETE ON attendance_places FOR EACH ROW EXECUTE FUNCTION audit_row();

-- Satu jam kerja untuk semua, selalu satu baris. Hanya untuk pengingat dan keterangan, absennya tidak pernah ditolak karena jam.
CREATE TABLE attendance_settings (
    id         INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    start_time TIME NOT NULL DEFAULT '08:00',
    end_time   TIME NOT NULL DEFAULT '17:00',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT REFERENCES users (id),
    CHECK (end_time > start_time)
);
INSERT INTO attendance_settings DEFAULT VALUES;
CREATE TRIGGER audit_row AFTER INSERT OR UPDATE OR DELETE ON attendance_settings FOR EACH ROW EXECUTE FUNCTION audit_row();
