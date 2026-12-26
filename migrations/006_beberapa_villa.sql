-- Satu pendaftaran (tabel villas) bisa berisi beberapa villa. Id-nya tetap, supaya nanti bisa dipakai kalender booking.
CREATE TABLE villa_units (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    villa_id   BIGINT NOT NULL REFERENCES villas (id),
    pos        INT NOT NULL,
    name       TEXT,
    rooms      INT CHECK (rooms > 0),
    facilities TEXT[] NOT NULL DEFAULT '{}'
);
CREATE INDEX villa_units_villa_idx ON villa_units (villa_id);

INSERT INTO villa_units (villa_id, pos, name) SELECT id, 0, name FROM villas WHERE name IS NOT NULL ORDER BY id;

COMMENT ON COLUMN villas.name IS 'Gabungan nama dari villa_units, diperbarui setiap kali disimpan';
