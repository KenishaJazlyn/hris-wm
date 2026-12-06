UPDATE idp_requests SET training_date=CURRENT_DATE WHERE training_date IS NULL;
ALTER TABLE idp_requests ALTER COLUMN training_date SET NOT NULL;
