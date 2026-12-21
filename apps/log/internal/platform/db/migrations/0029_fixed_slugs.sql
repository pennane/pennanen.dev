ALTER TABLE item ADD COLUMN slug_standing TEXT NOT NULL DEFAULT 'provisional' CHECK (slug_standing IN ('awaiting-titles', 'provisional', 'fixed'));

UPDATE item SET slug_standing = 'awaiting-titles' WHERE kind = 'work';
