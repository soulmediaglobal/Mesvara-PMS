-- Rekrutmen: alur calon karyawan dalam 6 tahap. Di tahap 6 calon otomatis masuk daftar karyawan.
CREATE TABLE candidates (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    stage            INT NOT NULL DEFAULT 1 CHECK (stage BETWEEN 1 AND 6),
    -- Tahap 1, Lamaran Masuk
    name             TEXT NOT NULL,
    phone            TEXT, -- selalu berawalan +
    email            TEXT,
    position_id      BIGINT REFERENCES positions (id),
    status           TEXT CHECK (status IN ('Tetap', 'Kontrak', 'Harian', 'Vendor')), -- Harian dan Vendor melewati tahap 2 dan 5
    source           TEXT,
    applied_on       DATE,
    notes            TEXT,
    -- Tahap 2, Interview
    interview_on     DATE,
    interview_time   TIME,
    interviewer      TEXT,
    interview_notes  TEXT,
    interview_result TEXT CHECK (interview_result IN ('Lolos', 'Tidak lolos')),
    -- Tahap 3, Penawaran
    pay              BIGINT CHECK (pay > 0), -- rupiah
    pay_per          TEXT CHECK (pay_per IN ('bulan', 'hari', 'kunjungan')),
    start_on         DATE,
    answer           TEXT CHECK (answer IN ('Setuju', 'Menolak')),
    -- Tahap 4, Dokumen dan Kontrak. File ada di candidate_documents.
    bank             TEXT,
    account_number   TEXT,
    account_holder   TEXT,
    contract_from    DATE,
    contract_until   DATE, -- hanya untuk Kontrak
    probation_until  DATE, -- hanya untuk Tetap
    -- Kosong berarti prosesnya masih berjalan
    outcome          TEXT CHECK (outcome IN ('Tidak lolos', 'Mengundurkan diri', 'Simpan untuk nanti')),
    outcome_reason   TEXT,
    outcome_at       TIMESTAMPTZ,
    employee_id      BIGINT UNIQUE REFERENCES employees (id) ON DELETE SET NULL,
    version          INT NOT NULL DEFAULT 1,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by       BIGINT NOT NULL REFERENCES users (id),
    CHECK (contract_until > contract_from)
);
CREATE INDEX candidates_position_idx ON candidates (position_id);

CREATE TABLE candidate_stages (
    candidate_id BIGINT NOT NULL REFERENCES candidates (id) ON DELETE CASCADE,
    stage        INT NOT NULL,
    finished_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_by  BIGINT NOT NULL REFERENCES users (id),
    PRIMARY KEY (candidate_id, stage)
);

-- Filenya di folder foto, terpisah dari file property karena berisi data pribadi.
CREATE TABLE candidate_files (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    file_name     TEXT NOT NULL UNIQUE,
    content_type  TEXT NOT NULL,
    original_name TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by    BIGINT NOT NULL REFERENCES users (id)
);
CREATE TABLE candidate_documents (
    file_id      BIGINT PRIMARY KEY REFERENCES candidate_files (id),
    candidate_id BIGINT NOT NULL REFERENCES candidates (id) ON DELETE CASCADE,
    kind         TEXT NOT NULL CHECK (kind IN ('cv', 'ktp', 'contract')),
    pos          INT NOT NULL
);
CREATE INDEX candidate_documents_candidate_idx ON candidate_documents (candidate_id);

-- Tahap 5, Onboarding
CREATE TABLE candidate_tasks (
    candidate_id BIGINT NOT NULL REFERENCES candidates (id) ON DELETE CASCADE,
    pos          INT NOT NULL,
    name         TEXT NOT NULL,
    done         BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (candidate_id, pos)
);

ALTER TABLE employees DROP CONSTRAINT employees_status_check;
ALTER TABLE employees ADD CONSTRAINT employees_status_check CHECK (status IN ('Tetap', 'Kontrak', 'Harian', 'Vendor'));
