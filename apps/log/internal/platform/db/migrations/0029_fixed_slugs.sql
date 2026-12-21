ALTER TABLE item ADD COLUMN slug_standing TEXT NOT NULL DEFAULT 'provisional' CHECK (slug_standing IN ('provisional', 'fixed'));
