-- Menu Karyawan, dan tab Tim pengelola di Management Property.
CREATE TABLE employees (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT NOT NULL,
    phone      TEXT, -- selalu berawalan +
    job        TEXT,
    active     BOOLEAN NOT NULL DEFAULT TRUE, -- yang keluar dinonaktifkan, tidak dihapus
    version    INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT NOT NULL REFERENCES users (id)
);

CREATE TABLE unit_team (
    unit_id     BIGINT NOT NULL REFERENCES villa_units (id) ON DELETE CASCADE,
    pos         INT NOT NULL,
    role        TEXT NOT NULL,
    employee_id BIGINT NOT NULL REFERENCES employees (id),
    PRIMARY KEY (unit_id, pos)
);
CREATE INDEX unit_team_employee_idx ON unit_team (employee_id);
