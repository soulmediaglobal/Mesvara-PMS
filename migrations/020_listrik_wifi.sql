-- Tab Profile, Data Property: listrik dan internet. Semuanya opsional.
ALTER TABLE unit_configs
    ADD COLUMN electric_meter    TEXT, -- nomor meter atau ID pelanggan, hanya angka
    ADD COLUMN internet_provider TEXT,
    ADD COLUMN wifi_name         TEXT,
    ADD COLUMN wifi_password     TEXT; -- untuk diberikan ke tamu, jadi disimpan apa adanya
