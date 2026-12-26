-- Angka awal untuk kurva balik modal pemilik, sebelum pencatatan dimulai. Kosong berarti belum diisi, berbeda dari 0.
ALTER TABLE cash_books
    ADD COLUMN opening_invest BIGINT CHECK (opening_invest >= 0), -- investasi pemilik sampai tanggal mulai, menggantikan angka tahap 3
    ADD COLUMN opening_shared BIGINT CHECK (opening_shared >= 0); -- hak bagi hasil pemilik sebelum tanggal mulai
