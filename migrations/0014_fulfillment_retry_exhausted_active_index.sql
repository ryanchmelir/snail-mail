DROP INDEX IF EXISTS fulfillment_submissions_active_letter_idx;

CREATE UNIQUE INDEX fulfillment_submissions_active_letter_idx
ON fulfillment_submissions(letter_id)
WHERE status IN ('pending', 'submission_unknown', 'retry_exhausted', 'submitted', 'accepted');
