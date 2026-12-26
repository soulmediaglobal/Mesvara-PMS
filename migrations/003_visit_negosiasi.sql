-- Tahap 2, Visit/Negosiasi. Kolom boleh kosong karena data bisa disimpan setengah jadi.
CREATE TABLE villa_files (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    villa_id   BIGINT NOT NULL REFERENCES villas (id),
    file_name  TEXT NOT NULL UNIQUE, -- nama file di folder foto
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by BIGINT NOT NULL REFERENCES users (id)
);
CREATE INDEX villa_files_villa_idx ON villa_files (villa_id);

CREATE TABLE visits (
    villa_id    BIGINT PRIMARY KEY REFERENCES villas (id),
    held_on     DATE,
    owner_share NUMERIC(5, 2) CHECK (owner_share > 0 AND owner_share < 100), -- persen, sisanya untuk manajemen
    notes       TEXT
);

CREATE TABLE visit_rooms (
    id       BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    villa_id BIGINT NOT NULL REFERENCES visits (villa_id),
    name     TEXT
);
CREATE INDEX visit_rooms_villa_idx ON visit_rooms (villa_id);

CREATE TABLE visit_photos (
    file_id BIGINT PRIMARY KEY REFERENCES villa_files (id),
    room_id BIGINT NOT NULL REFERENCES visit_rooms (id) ON DELETE CASCADE,
    pos     INT NOT NULL
);
CREATE INDEX visit_photos_room_idx ON visit_photos (room_id);

CREATE TABLE people (
    id    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name  TEXT NOT NULL,
    fixed BOOLEAN NOT NULL DEFAULT FALSE -- pilihan awal, tidak ikut hilang saat tidak dipakai
);
CREATE UNIQUE INDEX people_name_key ON people (lower(name));
INSERT INTO people (name, fixed) VALUES ('Agastya', TRUE), ('Fellyzania', TRUE);

CREATE TABLE visit_people (
    villa_id  BIGINT NOT NULL REFERENCES visits (villa_id),
    person_id BIGINT NOT NULL REFERENCES people (id),
    pos       INT NOT NULL,
    PRIMARY KEY (villa_id, person_id)
);
CREATE INDEX visit_people_person_idx ON visit_people (person_id);

CREATE TABLE visit_costs (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    villa_id   BIGINT NOT NULL REFERENCES visits (villa_id),
    name       TEXT,
    amount     BIGINT CHECK (amount > 0), -- rupiah
    receipt_id BIGINT UNIQUE REFERENCES villa_files (id)
);
CREATE INDEX visit_costs_villa_idx ON visit_costs (villa_id);
