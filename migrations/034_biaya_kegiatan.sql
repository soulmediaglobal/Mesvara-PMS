-- Biaya transfer di Kegiatan dan Maintenance. cost tetap nominal kegiatannya, jadi yang keluar = cost + fee kalau biayanya ditambahkan.
ALTER TABLE unit_activities
    ADD COLUMN fee       BIGINT NOT NULL DEFAULT 0 CHECK (fee >= 0),
    ADD COLUMN fee_added BOOLEAN NOT NULL DEFAULT FALSE;
