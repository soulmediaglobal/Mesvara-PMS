-- Tahap 5, Persiapan Operasional: checklist kegiatan. Kolom boleh kosong karena data bisa disimpan setengah jadi.
CREATE TABLE readiness_tasks (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    villa_id   BIGINT NOT NULL REFERENCES villas (id),
    pos        INT NOT NULL,
    name       TEXT,
    detail     TEXT,
    ready_on   DATE,
    ready_time TIME, -- WIB
    ready      BOOLEAN NOT NULL DEFAULT FALSE,
    person_id  BIGINT REFERENCES people (id) -- penanggung jawab
);
CREATE INDEX readiness_tasks_villa_idx ON readiness_tasks (villa_id);
CREATE INDEX readiness_tasks_person_idx ON readiness_tasks (person_id);
