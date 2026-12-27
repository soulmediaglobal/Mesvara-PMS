-- Menu "Log Aktivitas". Isinya hanya bertambah, dan tidak bisa diubah atau dihapus dari aplikasi.
CREATE TABLE audit_log (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    tag        TEXT NOT NULL CHECK (tag IN ('Login', 'Logout', 'Add Data', 'Edit Data', 'Remove Data', 'View Password')), -- sama dengan auditTags di audit.go
    failed     BOOLEAN NOT NULL DEFAULT FALSE, -- login yang ditolak
    important  BOOLEAN NOT NULL DEFAULT FALSE,
    user_id    BIGINT, -- sengaja tanpa REFERENCES, supaya catatannya berdiri sendiri
    username   TEXT NOT NULL DEFAULT '', -- nama saat itu. Kosong berarti akunnya tidak dikenal
    menu       TEXT NOT NULL,
    place      TEXT NOT NULL DEFAULT '', -- menu, sub menu, dan tab, dipisah " › "
    subject    TEXT NOT NULL DEFAULT '',
    changes    JSONB NOT NULL DEFAULT '[]', -- isi sebelum dan sesudah, sudah dalam bentuk yang dibaca orang
    ip         TEXT,
    user_agent TEXT
);
CREATE INDEX audit_log_at_idx ON audit_log (at);

CREATE FUNCTION audit_log_locked() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'log aktivitas tidak bisa diubah atau dihapus';
END $$;
CREATE TRIGGER audit_log_locked BEFORE UPDATE OR DELETE ON audit_log FOR EACH ROW EXECUTE FUNCTION audit_log_locked();

-- Tempat singgah baris yang berubah. Diisi trigger, lalu dirangkum dan dikosongkan inTx sebelum disimpan, jadi selalu kosong dari luar.
CREATE TABLE audit_raw (
    id  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tbl TEXT NOT NULL,
    old JSONB,
    new JSONB
);

-- Hanya mencatat perubahan dari aplikasi. Migrasi dan skrip dari Terminal tidak ikut.
CREATE FUNCTION audit_row() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF COALESCE(current_setting('app.audit', TRUE), '') <> 'on' THEN
        RETURN NULL;
    END IF;
    IF TG_OP = 'INSERT' THEN
        INSERT INTO audit_raw (tbl, new) VALUES (TG_TABLE_NAME, to_jsonb(NEW));
    ELSIF TG_OP = 'DELETE' THEN
        INSERT INTO audit_raw (tbl, old) VALUES (TG_TABLE_NAME, to_jsonb(OLD));
    ELSIF OLD IS DISTINCT FROM NEW THEN
        INSERT INTO audit_raw (tbl, old, new) VALUES (TG_TABLE_NAME, to_jsonb(OLD), to_jsonb(NEW));
    END IF;
    RETURN NULL;
END $$;

-- Tabel baru wajib diberi trigger ini di migrasinya sendiri. Yang dikecualikan sama dengan auditSkip di audit.go, dan dijaga TestLogMencakupSemua.
DO $$
DECLARE t TEXT;
BEGIN
    FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename NOT IN (
        'audit_log', 'audit_raw', 'schema_migrations', 'wilayah', 'sessions', 'login_attempts', 'auth_log', 'villa_files', 'candidate_files',
        'owner_account_log', 'unit_price_log', 'social_password_views', 'team_history', 'owner_pocket_archive')
    LOOP
        EXECUTE format('CREATE TRIGGER audit_row AFTER INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION audit_row()', t);
    END LOOP;
END $$;

-- Riwayat login dan perubahan akun yang sudah ada ikut tampil. IP-nya apa adanya.
INSERT INTO audit_log (at, tag, failed, important, user_id, username, menu, place, subject, ip, user_agent)
SELECT l.at,
    CASE WHEN l.event LIKE 'login%' THEN 'Login' WHEN l.event = 'akun_dibuat' THEN 'Add Data' ELSE 'Edit Data' END,
    l.event IN ('login_gagal', 'login_ditahan'),
    l.event NOT LIKE 'login%',
    COALESCE(l.actor_id, l.user_id), COALESCE(a.username, u.username, ''),
    CASE WHEN l.event LIKE 'login%' THEN 'Login' WHEN l.event = 'password_diatur' THEN 'Terminal' ELSE 'Manajemen Pengguna' END,
    CASE WHEN l.event LIKE 'login%' THEN 'Login' WHEN l.event = 'password_diatur' THEN 'Terminal' ELSE 'Manajemen Pengguna' END,
    CASE l.event
        WHEN 'login_berhasil' THEN 'Berhasil masuk'
        WHEN 'login_gagal' THEN CASE WHEN l.user_id IS NULL THEN 'Akun tidak dikenal' ELSE 'Password salah' END
        WHEN 'login_ditahan' THEN 'Ditahan, akun sedang terkunci'
        WHEN 'akun_dibuat' THEN 'Akun dibuat'
        WHEN 'akun_diubah' THEN 'Akun diubah'
        WHEN 'akun_aktif' THEN 'Akun diaktifkan lagi'
        WHEN 'akun_nonaktif' THEN 'Akun dinonaktifkan'
        WHEN 'password_direset' THEN 'Password di-reset'
        WHEN 'password_diganti' THEN 'Password diganti'
        WHEN 'password_diatur' THEN 'Password diatur lewat Terminal'
        ELSE l.event END || CASE WHEN l.event LIKE 'login%' OR u.username IS NULL THEN '' ELSE ' · ' || u.username END,
    l.ip, l.user_agent
FROM auth_log l LEFT JOIN users u ON u.id = l.user_id LEFT JOIN users a ON a.id = l.actor_id ORDER BY l.id;
