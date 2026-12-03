CREATE TABLE divisions (
  id text PRIMARY KEY,
  code text NOT NULL UNIQUE,
  name text NOT NULL UNIQUE,
  status text NOT NULL CHECK (status IN ('Active','Inactive')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO divisions(id,code,name,status) VALUES
 ('division-hrga-legal','HRGA_LEGAL','HRGA & Legal','Active'),
 ('division-operations','OPERATIONS','Operations','Active'),
 ('division-finance-data','FINANCE_DATA','Finance & Data','Active'),
 ('division-brand-communication','BRAND_COMMUNICATION','Brand Communication','Active'),
 ('division-business-development','BUSINESS_DEVELOPMENT','Business Development','Active'),
 ('division-physiotherapist','PHYSIOTHERAPIST','Physiotherapist','Active'),
 ('division-other','OTHER','Lainnya','Active')
ON CONFLICT DO NOTHING;
