-- Menu "Konfigurasi", bagian "Rekening Manajemen". Sengaja berdiri sendiri: belum terhubung ke dompet (pockets) dan arus kas.
CREATE TABLE management_accounts (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    bank         TEXT NOT NULL, -- nama pendek di bankList (bank_list.go), atau yang diketik lewat "bank lain"
    number       TEXT NOT NULL,
    holder       TEXT NOT NULL,
    purpose      TEXT NOT NULL CHECK (purpose IN ('operasional', 'penampung', 'lainnya')),
    purpose_note TEXT, -- hanya untuk 'lainnya'
    opened_on    DATE, -- tanggal saldo awal
    opening      BIGINT CHECK (opening >= 0), -- rupiah. Kosong berarti belum diisi, berbeda dari 0
    version      INT NOT NULL DEFAULT 1,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by   BIGINT NOT NULL REFERENCES users (id),
    CHECK ((purpose = 'lainnya') = (purpose_note IS NOT NULL)),
    CHECK ((opened_on IS NULL) = (opening IS NULL))
);
CREATE UNIQUE INDEX management_accounts_number ON management_accounts (lower(bank), number);
