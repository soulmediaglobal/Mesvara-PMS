-- Sumber permintaan menunjuk ke akun yang sebenarnya, bukan tulisan bebas. Pemilik akun disimpan sekali, di akunnya.
ALTER TABLE social_accounts ADD COLUMN owner_name TEXT; -- orang atau bagian yang memegang akun ini
ALTER TABLE property_options
    ADD COLUMN mode       TEXT CHECK (mode IN ('offline', 'online')), -- kolom ini dan dua di bawahnya hanya untuk list 'sumber'
    ADD COLUMN channel    TEXT, -- sama dengan sourceChannels di property_source.go
    ADD COLUMN account_id BIGINT UNIQUE REFERENCES social_accounts (id); -- kosong: sumber lama yang akunnya belum dihubungkan

UPDATE property_options SET channel = CASE
        WHEN name ILIKE 'whatsapp%' THEN 'WhatsApp' WHEN name ILIKE 'instagram%' THEN 'Instagram' WHEN name ILIKE 'facebook%' THEN 'Facebook'
        WHEN name ILIKE 'tiktok%' THEN 'TikTok' WHEN name ILIKE 'email%' THEN 'Email' END
    WHERE list = 'sumber';
UPDATE property_options SET mode = CASE WHEN channel IS NULL THEN 'offline' ELSE 'online' END WHERE list = 'sumber';

ALTER TABLE property_options
    ADD CONSTRAINT property_options_source_mode CHECK ((list = 'sumber') = (mode IS NOT NULL)),
    ADD CONSTRAINT property_options_source_channel CHECK ((COALESCE(mode, '') = 'online') = (channel IS NOT NULL)),
    ADD CONSTRAINT property_options_source_account CHECK (account_id IS NULL OR channel IS NOT NULL);
