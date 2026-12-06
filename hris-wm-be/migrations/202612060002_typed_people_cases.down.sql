ALTER TABLE people_cases ADD COLUMN details jsonb NOT NULL DEFAULT '{}'::jsonb;
UPDATE people_cases p SET details=jsonb_build_object('name',d.name,'nik',d.nik,'position',d.position,'division',d.division,'hireDate',d.hire_date,'monthlySalary',d.monthly_salary,'purpose',d.purpose,'amount',d.amount,'tenor',d.tenor_months,'paymentPlan',d.payment_plan,'consent',d.consent,'consentVersion',d.consent_version,'consentedAt',d.consented_at,'consentedBy',d.consented_by,'tenureMonths',d.tenure_months) FROM loan_case_details d WHERE d.case_id=p.id;
UPDATE people_cases p SET details=jsonb_build_object('name',d.name,'whatsapp',d.whatsapp,'division',d.division,'email',d.email,'subject',d.subject,'requestType',d.request_type,'description',d.description,'urgency',d.urgency,'completeInfoAt',d.complete_info_at) FROM legal_case_details d WHERE d.case_id=p.id;
UPDATE people_cases p SET details=jsonb_build_object('candidateName',d.candidate_name,'position',d.position,'contact',d.contact,'relationship',d.relationship) FROM referral_case_details d WHERE d.case_id=p.id;
DROP TABLE referral_case_details;
DROP TABLE legal_case_details;
DROP TABLE loan_case_details;
