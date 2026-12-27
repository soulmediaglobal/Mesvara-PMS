-- Kegiatan dan Maintenance: siapa yang mengerjakan, dari vendor di Konfigurasi. Kosong berarti dikerjakan sendiri atau oleh yang tidak terdaftar.
ALTER TABLE unit_activities ADD COLUMN vendor_id BIGINT REFERENCES vendors (id);
CREATE INDEX unit_activities_vendor_idx ON unit_activities (vendor_id);
