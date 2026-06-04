ALTER TABLE rendered_artifacts
ADD COLUMN written_page_count INTEGER NOT NULL DEFAULT 1 CHECK (written_page_count > 0);

UPDATE rendered_artifacts
SET written_page_count = page_count
WHERE written_page_count = 1;

ALTER TABLE rendered_artifacts
ADD CONSTRAINT rendered_artifacts_written_page_count_lte_mailpiece_count
CHECK (written_page_count <= page_count);
