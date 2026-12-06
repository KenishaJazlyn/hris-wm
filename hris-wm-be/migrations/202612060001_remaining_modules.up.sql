CREATE TABLE people_cases (
 id text PRIMARY KEY, kind text NOT NULL CHECK(kind IN ('loan','legal','referral')),
 request_number text NOT NULL UNIQUE, owner_id text NOT NULL REFERENCES users(id),
 title text NOT NULL, status text NOT NULL, version integer NOT NULL DEFAULT 1,
 details jsonb NOT NULL DEFAULT '{}'::jsonb, idempotency_key text NOT NULL,
 submitted_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(owner_id,kind,idempotency_key)
);
CREATE INDEX people_cases_owner_idx ON people_cases(owner_id,kind,submitted_at DESC);
CREATE INDEX people_cases_queue_idx ON people_cases(kind,status,submitted_at);
CREATE TABLE people_case_events (
 id text PRIMARY KEY, case_id text NOT NULL REFERENCES people_cases(id),
 actor_id text NOT NULL REFERENCES users(id), action text NOT NULL,
 from_status text, to_status text NOT NULL, note text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE people_case_files (
 id text PRIMARY KEY, case_id text NOT NULL REFERENCES people_cases(id),
 category text NOT NULL, filename text NOT NULL, mime text NOT NULL,
 size_bytes bigint NOT NULL CHECK(size_bytes > 0), content bytea NOT NULL,
 uploader_id text NOT NULL REFERENCES users(id), created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX people_case_files_case_idx ON people_case_files(case_id);
CREATE TABLE referral_incentives (
 case_id text PRIMARY KEY REFERENCES people_cases(id), eligibility text NOT NULL DEFAULT 'Pending' CHECK(eligibility IN ('Pending','Eligible','Ineligible')),
 payment_status text NOT NULL DEFAULT 'Not Paid' CHECK(payment_status IN ('Not Paid','Paid')),
 version integer NOT NULL DEFAULT 1, updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE referral_incentive_events (
 id text PRIMARY KEY, case_id text NOT NULL REFERENCES referral_incentives(case_id),
 actor_id text NOT NULL REFERENCES users(id), from_eligibility text NOT NULL,
 to_eligibility text NOT NULL, from_payment text NOT NULL, to_payment text NOT NULL,
 note text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_loan_create','loan.create','Create own loan requests'),('perm_loan_read_own','loan.read_own','Read own loan requests'),
 ('perm_loan_read_queue','loan.read_queue','Read loan review queue'),('perm_loan_review','loan.review','Review loan requests'),
 ('perm_legal_create','legal.create','Create own legal requests'),('perm_legal_read_own','legal.read_own','Read own legal requests'),
 ('perm_legal_read_queue','legal.read_queue','Read legal review queue'),('perm_legal_review','legal.review','Process legal requests'),
 ('perm_referral_create','referral.create','Create own referrals'),('perm_referral_read_own','referral.read_own','Read own referrals'),
 ('perm_referral_read_queue','referral.read_queue','Read referral queue'),('perm_referral_review','referral.review','Review referrals and incentives')
ON CONFLICT(permission_key) DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
WHERE r.role_key IN ('employee','hr_staff','ga_staff','line_manager','superadmin')
AND p.permission_key IN ('loan.create','loan.read_own','legal.create','legal.read_own','referral.create','referral.read_own')
ON CONFLICT DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
WHERE r.role_key IN ('hr_staff','superadmin')
AND p.permission_key IN ('loan.read_queue','loan.review','legal.read_queue','legal.review','referral.read_queue','referral.review')
ON CONFLICT DO NOTHING;
-- Legal processing is an explicit HR Staff grant; it can be reassigned in the permission matrix.
