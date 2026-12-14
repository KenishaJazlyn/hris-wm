CREATE TABLE employee_emergency_contacts (
  id bigserial PRIMARY KEY,
  employee_id text NOT NULL REFERENCES employee_directory(id) ON DELETE CASCADE,
  contact_name text NOT NULL,
  relationship text NOT NULL DEFAULT '',
  phone_number text NOT NULL,
  alternative_phone_number text NOT NULL DEFAULT '',
  sort_order integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX employee_emergency_contacts_employee_idx ON employee_emergency_contacts(employee_id,sort_order,id);

CREATE TABLE employee_educations (
  id bigserial PRIMARY KEY,
  employee_id text NOT NULL REFERENCES employee_directory(id) ON DELETE CASCADE,
  education_type text NOT NULL CHECK(education_type IN ('formal','informal')),
  institution_name text NOT NULL DEFAULT '',
  degree text NOT NULL DEFAULT '',
  field_of_study text NOT NULL DEFAULT '',
  period text NOT NULL DEFAULT '',
  grade text NOT NULL DEFAULT '',
  training_name text NOT NULL DEFAULT '',
  organizer text NOT NULL DEFAULT '',
  education_date date,
  certificate_reference text NOT NULL DEFAULT '',
  sort_order integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX employee_educations_employee_idx ON employee_educations(employee_id,education_type,sort_order,id);

CREATE TABLE employee_work_experiences (
  id bigserial PRIMARY KEY,
  employee_id text NOT NULL REFERENCES employee_directory(id) ON DELETE CASCADE,
  company text NOT NULL,
  job_position text NOT NULL DEFAULT '',
  start_date date,
  end_date date,
  description text NOT NULL DEFAULT '',
  sort_order integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX employee_work_experiences_employee_idx ON employee_work_experiences(employee_id,sort_order,id);

CREATE TABLE employee_additional_info (
  id bigserial PRIMARY KEY,
  employee_id text NOT NULL REFERENCES employee_directory(id) ON DELETE CASCADE,
  information_name text NOT NULL,
  information_value text NOT NULL,
  sort_order integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX employee_additional_info_employee_idx ON employee_additional_info(employee_id,sort_order,id);

CREATE FUNCTION employee_directory_try_date(input_value text) RETURNS date
LANGUAGE plpgsql IMMUTABLE AS $$
BEGIN
  IF input_value IS NULL OR input_value = '' THEN RETURN NULL; END IF;
  RETURN input_value::date;
EXCEPTION WHEN others THEN
  RETURN NULL;
END;
$$;

INSERT INTO employee_emergency_contacts(employee_id,contact_name,relationship,phone_number,alternative_phone_number,sort_order)
SELECT d.id,COALESCE(r->>'name',''),COALESCE(r->>'relationship',''),COALESCE(r->>'phone',''),COALESCE(r->>'alternate',''),(item.ordinality-1)::integer
FROM employee_directory d
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(d.personal->'profileExtra'->'emergency')='array' THEN d.personal->'profileExtra'->'emergency' ELSE '[]'::jsonb END) WITH ORDINALITY AS item(r,ordinality);

INSERT INTO employee_educations(employee_id,education_type,institution_name,degree,field_of_study,period,grade,training_name,organizer,education_date,certificate_reference,sort_order)
SELECT d.id,'formal',COALESCE(r->>'institution',''),COALESCE(r->>'degree',''),COALESCE(r->>'study',''),COALESCE(r->>'period',''),COALESCE(r->>'grade',''),'','',NULL,'',(item.ordinality-1)::integer
FROM employee_directory d
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(d.personal->'profileExtra'->'formal')='array' THEN d.personal->'profileExtra'->'formal' ELSE '[]'::jsonb END) WITH ORDINALITY AS item(r,ordinality);
INSERT INTO employee_educations(employee_id,education_type,training_name,organizer,education_date,certificate_reference,sort_order)
SELECT d.id,'informal',COALESCE(r->>'name',''),COALESCE(r->>'organizer',''),employee_directory_try_date(r->>'date'),COALESCE(r->>'certificate',''),(item.ordinality-1)::integer
FROM employee_directory d
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(d.personal->'profileExtra'->'informal')='array' THEN d.personal->'profileExtra'->'informal' ELSE '[]'::jsonb END) WITH ORDINALITY AS item(r,ordinality);

INSERT INTO employee_work_experiences(employee_id,company,job_position,start_date,end_date,description,sort_order)
SELECT d.id,COALESCE(r->>'company',''),COALESCE(r->>'position',''),employee_directory_try_date(r->>'start'),employee_directory_try_date(r->>'end'),COALESCE(r->>'description',''),(item.ordinality-1)::integer
FROM employee_directory d
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(d.personal->'profileExtra'->'experience')='array' THEN d.personal->'profileExtra'->'experience' ELSE '[]'::jsonb END) WITH ORDINALITY AS item(r,ordinality);

INSERT INTO employee_additional_info(employee_id,information_name,information_value,sort_order)
SELECT d.id,COALESCE(r->>'label',''),COALESCE(r->>'value',''),(item.ordinality-1)::integer
FROM employee_directory d
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(d.personal->'profileExtra'->'additional')='array' THEN d.personal->'profileExtra'->'additional' ELSE '[]'::jsonb END) WITH ORDINALITY AS item(r,ordinality);

UPDATE employee_directory
SET personal = jsonb_set(personal,'{profileExtra}',COALESCE(personal->'profileExtra','{}'::jsonb) - ARRAY['emergency','formal','informal','experience','additional'],true)
WHERE jsonb_typeof(personal->'profileExtra')='object';

DROP FUNCTION employee_directory_try_date(text);
