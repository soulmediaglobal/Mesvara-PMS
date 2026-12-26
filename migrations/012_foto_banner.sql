-- Foto banner di halaman konfigurasi property. Kosong berarti otomatis: foto ruangan pertama, lalu foto visit.
ALTER TABLE villa_units ADD COLUMN banner_id BIGINT REFERENCES villa_files (id);
