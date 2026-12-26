-- Nama yang terdaftar di rekening listrik. Nomor pelanggannya di electric_meter.
ALTER TABLE unit_configs ADD COLUMN electric_name TEXT;
