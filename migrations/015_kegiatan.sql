-- Management Property, tab Kegiatan & maintenance. Dicatat manual, tanpa jadwal rutin.
CREATE TABLE unit_activities (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    unit_id     BIGINT NOT NULL REFERENCES villa_units (id), -- property yang punya catatan tidak bisa dihapus
    done_on     DATE NOT NULL,
    description TEXT NOT NULL,
    cost        BIGINT CHECK (cost > 0), -- rupiah
    payer       TEXT CHECK (payer IN ('Pemilik', 'Manajemen')),
    proof_id    BIGINT UNIQUE REFERENCES villa_files (id), -- foto atau PDF
    version     INT NOT NULL DEFAULT 1,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by  BIGINT NOT NULL REFERENCES users (id),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT NOT NULL REFERENCES users (id),
    CHECK ((cost IS NULL) = (payer IS NULL))
);
CREATE INDEX unit_activities_unit_idx ON unit_activities (unit_id, done_on);
