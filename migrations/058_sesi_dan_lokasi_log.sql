-- Log Aktivitas: aktivitas dari satu login bisa dikumpulkan, dan IP punya perkiraan kota.
ALTER TABLE sessions ADD COLUMN id BIGINT GENERATED ALWAYS AS IDENTITY;
ALTER TABLE audit_log ADD COLUMN session_id BIGINT; -- sessions.id, tanpa REFERENCES karena sesinya dihapus saat keluar. Kosong untuk catatan lama
CREATE INDEX audit_log_session_idx ON audit_log (session_id);

-- Hasil pencarian ke layanan luar, sekali untuk tiap IP. Isinya hanya perkiraan. Tanpa trigger audit_row karena diisi otomatis.
CREATE TABLE ip_places (
    ip       TEXT PRIMARY KEY,
    place    TEXT, -- kosong berarti tidak ketemu
    tried_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
