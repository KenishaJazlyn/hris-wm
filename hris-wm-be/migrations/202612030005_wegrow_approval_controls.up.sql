ALTER TABLE wegrow_seed_credits ADD COLUMN IF NOT EXISTS approved_seeds numeric(14,2) NOT NULL DEFAULT 0 CHECK (approved_seeds >= 0);
UPDATE wegrow_seed_credits SET approved_seeds = seeds WHERE approved_seeds = 0;
