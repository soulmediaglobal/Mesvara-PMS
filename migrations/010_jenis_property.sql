-- Satu pendaftaran bisa berisi property dengan jenis berbeda. Yang sudah ada semuanya villa.
ALTER TABLE villa_units ADD COLUMN kind TEXT
    CHECK (kind IN ('Villa', 'Cottage', 'Resort', 'Guesthouse', 'Coliving', 'Apartemen'));
UPDATE villa_units SET kind = 'Villa';

UPDATE agreement_files SET tag = 'Penandatangan pemilik property'
WHERE kind = 'dokumentasi' AND tag = 'Penandatangan pemilik villa';
