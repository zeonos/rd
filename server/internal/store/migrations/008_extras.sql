-- Device kind (server | pc; '' = decided from the OS), the health summary
-- from the last inventory, and opening hours per location (offline alerts
-- for PCs are only sent inside them).
ALTER TABLE devices ADD COLUMN kind   TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN health TEXT NOT NULL DEFAULT '';
ALTER TABLE device_groups ADD COLUMN hours TEXT NOT NULL DEFAULT '';
