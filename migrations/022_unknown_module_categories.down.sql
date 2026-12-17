BEGIN;

ALTER TABLE unknown_module_occurrence DROP COLUMN floor_ids;

-- Restore the single-value category column, taking the first category of the
-- array as the representative value.
ALTER TABLE unknown_module ADD COLUMN category TEXT NOT NULL DEFAULT 'estrutura';

UPDATE unknown_module
SET category = COALESCE(NULLIF(categories->>0, ''), 'estrutura');

ALTER TABLE unknown_module DROP COLUMN categories;

COMMIT;
