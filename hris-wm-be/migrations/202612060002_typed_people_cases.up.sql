CREATE TABLE loan_case_details (
 case_id text PRIMARY KEY REFERENCES people_cases(id) ON DELETE CASCADE,
 name text NOT NULL, nik text NOT NULL CHECK (nik ~ '^[0-9]{16}$'), position text NOT NULL,
 division text NOT NULL, hire_date date NOT NULL, monthly_salary bigint NOT NULL CHECK (monthly_salary > 0),
 purpose text NOT NULL, amount bigint NOT NULL CHECK (amount > 0), tenor_months integer NOT NULL CHECK (tenor_months > 0),
 payment_plan text NOT NULL CHECK (payment_plan = 'Potong Gaji Bulanan'),
 consent boolean NOT NULL CHECK (consent), consent_version text NOT NULL,
 consented_at timestamptz NOT NULL, consented_by text NOT NULL REFERENCES users(id),
 tenure_months integer NOT NULL CHECK (tenure_months >= 0)
);
CREATE TABLE legal_case_details (
 case_id text PRIMARY KEY REFERENCES people_cases(id) ON DELETE CASCADE,
 name text NOT NULL, whatsapp text NOT NULL, division text NOT NULL, email text NOT NULL,
 subject text NOT NULL, request_type text NOT NULL, description text NOT NULL,
 urgency text NOT NULL CHECK (urgency IN ('High','Medium','Low')),
 complete_info_at timestamptz NOT NULL
);
CREATE INDEX legal_case_details_urgency_idx ON legal_case_details(urgency);
CREATE TABLE referral_case_details (
 case_id text PRIMARY KEY REFERENCES people_cases(id) ON DELETE CASCADE,
 candidate_name text NOT NULL, position text NOT NULL, contact text NOT NULL, relationship text NOT NULL DEFAULT ''
);
INSERT INTO loan_case_details
SELECT id, details->>'name', details->>'nik', details->>'position', details->>'division',
 (details->>'hireDate')::date, (details->>'monthlySalary')::bigint, details->>'purpose',
 (details->>'amount')::bigint, (details->>'tenor')::integer, details->>'paymentPlan',
 (details->>'consent')::boolean, COALESCE(details->>'consentVersion','loan-v1'),
 COALESCE((details->>'consentedAt')::timestamptz,submitted_at),
 COALESCE(details->>'consentedBy',owner_id),
 COALESCE((details->>'tenureMonths')::integer, GREATEST(0, (date_part('year', age(submitted_at::date,(details->>'hireDate')::date))*12 + date_part('month',age(submitted_at::date,(details->>'hireDate')::date)))::integer))
FROM people_cases WHERE kind='loan';
INSERT INTO legal_case_details
SELECT id,details->>'name',details->>'whatsapp',details->>'division',details->>'email',
 details->>'subject',details->>'requestType',details->>'description',details->>'urgency',
 COALESCE((details->>'completeInfoAt')::timestamptz,submitted_at)
FROM people_cases WHERE kind='legal';
INSERT INTO referral_case_details
SELECT id,details->>'candidateName',details->>'position',details->>'contact',COALESCE(details->>'relationship','')
FROM people_cases WHERE kind='referral';
ALTER TABLE people_cases DROP COLUMN details;
