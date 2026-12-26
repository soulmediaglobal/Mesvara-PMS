-- Tab Booking: asal booking dari listing OTA, komisi, dan harga konfigurasi yang dikunci di tiap booking.
ALTER TABLE bookings
    ADD COLUMN listing_id   BIGINT REFERENCES unit_listings (id), -- kosong berarti langsung, atau booking lama yang belum terhubung
    ADD COLUMN ota_code     TEXT, -- nomor booking dari OTA
    ADD COLUMN commission   INT CHECK (commission BETWEEN 0 AND 9999), -- seperseratus persen, tidak ikut berubah saat komisi listing diganti
    ADD COLUMN config_total BIGINT CHECK (config_total > 0); -- total menurut Pengaturan Harga Sewa saat booking dicatat. Kosong berarti belum bisa dihitung
CREATE INDEX bookings_listing_idx ON bookings (listing_id);

-- Total lama yang bukan special price memang diambil dari base price.
UPDATE bookings SET config_total = total WHERE kind = 'tamu' AND rate <> 'special';
