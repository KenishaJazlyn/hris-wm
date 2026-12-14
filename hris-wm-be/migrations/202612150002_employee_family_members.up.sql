CREATE TABLE employee_family_members (
  id bigserial PRIMARY KEY,
  employee_id text NOT NULL REFERENCES employee_directory(id) ON DELETE CASCADE,
  full_name text NOT NULL,
  relationship text NOT NULL DEFAULT '',
  birthdate date,
  gender text NOT NULL DEFAULT '',
  occupation text NOT NULL DEFAULT '',
  phone_number text NOT NULL DEFAULT '',
  sort_order integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX employee_family_members_employee_idx ON employee_family_members(employee_id,sort_order,id);

CREATE FUNCTION employee_family_try_date(input_value text) RETURNS date
LANGUAGE plpgsql IMMUTABLE AS $$
BEGIN
  IF input_value IS NULL OR input_value = '' THEN RETURN NULL; END IF;
  RETURN input_value::date;
EXCEPTION WHEN others THEN
  RETURN NULL;
END;
$$;

INSERT INTO employee_family_members(employee_id,full_name,relationship,birthdate,gender,occupation,phone_number,sort_order)
SELECT d.id,COALESCE(r->>'name',''),COALESCE(r->>'relationship',''),employee_family_try_date(r->>'birth'),COALESCE(r->>'gender',''),COALESCE(r->>'occupation',''),COALESCE(r->>'phone',''),(item.ordinality-1)::integer
FROM employee_directory d
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(d.personal->'profileExtra'->'family')='array' THEN d.personal->'profileExtra'->'family' ELSE '[]'::jsonb END) WITH ORDINALITY AS item(r,ordinality);

UPDATE employee_directory
SET personal=jsonb_set(personal,'{profileExtra}',COALESCE(personal->'profileExtra','{}'::jsonb)-'family',true)
WHERE jsonb_typeof(personal->'profileExtra')='object';

DROP FUNCTION employee_family_try_date(text);
