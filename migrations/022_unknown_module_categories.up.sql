BEGIN;

-- A user-created technology may belong to more than one category (e.g. a
-- system that is both structure and sealing). Replace the single-value
-- category column with a JSONB array, mirroring how "references" is stored.
ALTER TABLE unknown_module ADD COLUMN categories JSONB NOT NULL DEFAULT '[]'::jsonb;

-- Migrate existing rows: wrap the former single category in an array and
-- normalize the legacy plural "vedações" to the current "vedação".
UPDATE unknown_module
SET categories = jsonb_build_array(
    CASE WHEN category = 'vedações' THEN 'vedação' ELSE category END
);

ALTER TABLE unknown_module DROP COLUMN category;

-- Floors (pavimentos) of the unit that a user-created technology occurrence
-- relates to, mirroring how conventional modules associate with floors.
ALTER TABLE unknown_module_occurrence
    ADD COLUMN floor_ids JSONB NOT NULL DEFAULT '[]'::jsonb;

COMMIT;
