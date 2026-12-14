-- Fill incomplete Employee Directory rows with clearly synthetic demo values.
-- Run only against a disposable development/test database:
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f seeds/employee_directory_demo.sql
-- The script refuses databases without a _dev or _test suffix and is repeatable.
BEGIN;

DO $$
BEGIN
  IF current_database() !~* '(_dev|_test)$' THEN
    RAISE EXCEPTION 'Refusing to seed non-development database: %', current_database();
  END IF;
  IF NOT EXISTS (SELECT 1 FROM divisions WHERE status='Active') THEN
    RAISE EXCEPTION 'No active divisions found';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM branches WHERE status='Active') THEN
    RAISE EXCEPTION 'No active branches found';
  END IF;
END $$;

CREATE TEMP TABLE employee_demo_seed ON COMMIT DROP AS
WITH active_branches AS (
  SELECT id, code, row_number() OVER (ORDER BY name, id) AS branch_rank,
         count(*) OVER () AS branch_count
  FROM branches WHERE status='Active'
), base AS (
  SELECT d.id, d.full_name, d.email, d.department, d.position,
         d.branch_id, d.employment_status, d.employment_type, d.join_date,
         d.contract_end, d.manager_id, d.personal, d.identity, d.payroll,
         row_number() OVER (ORDER BY d.id) AS seed_no,
         ab.id AS active_branch_id, ab.code AS branch_code,
         ab.branch_rank, ab.branch_count,
         b.status AS current_branch_status
  FROM employee_directory d
  LEFT JOIN branches b ON b.id=d.branch_id
  JOIN active_branches ab ON true
  WHERE d.deleted_at IS NULL
), branch_assigned AS (
  SELECT DISTINCT ON (id) base.*,
         COALESCE(CASE WHEN current_branch_status='Active' THEN branch_id END,
                  (SELECT id FROM active_branches x
                   WHERE x.branch_rank=((seed_no-1) % branch_count)+1)) AS next_branch_id,
         COALESCE(CASE WHEN current_branch_status='Active' THEN
                    (SELECT code FROM branches WHERE branches.id=base.branch_id) END,
                  (SELECT code FROM active_branches x
                   WHERE x.branch_rank=((seed_no-1) % branch_count)+1)) AS next_branch_code
  FROM base ORDER BY id, branch_rank
), division_assigned AS (
  SELECT b.*,
    CASE
      WHEN EXISTS (SELECT 1 FROM divisions d WHERE d.status='Active' AND d.name=b.department)
        THEN b.department
      WHEN lower(concat_ws(' ',b.department,b.position)) ~ '(finance|tax|account|data|payroll)' THEN 'Finance & Data'
      WHEN lower(concat_ws(' ',b.department,b.position)) ~ '(hr|human resource|ga|general affair|legal|people)' THEN 'HRGA & Legal'
      WHEN lower(concat_ws(' ',b.department,b.position)) ~ '(operation|branch|clinic|service)' THEN 'Operations'
      WHEN lower(concat_ws(' ',b.department,b.position)) ~ '(brand|marketing|content|social|communication|creative)' THEN 'Brand Communication'
      WHEN lower(concat_ws(' ',b.department,b.position)) ~ '(business development|partnership|sales|growth)' THEN 'Business Development'
      WHEN lower(concat_ws(' ',b.department,b.position)) ~ '(physio|therap|clinical)' THEN 'Physiotherapist'
      ELSE (SELECT name FROM divisions d WHERE d.status='Active'
            ORDER BY d.name OFFSET ((b.seed_no-1) % (SELECT count(*) FROM divisions WHERE status='Active')) LIMIT 1)
    END AS next_department
  FROM branch_assigned b
), ranked AS (
  SELECT d.*,
    row_number() OVER (PARTITION BY next_department
      ORDER BY CASE WHEN employment_status='Active' THEN 0 ELSE 1 END,
               CASE WHEN lower(position) ~ '(lead|head|manager|supervisor|director)' THEN 0 ELSE 1 END,
               full_name, id) AS division_rank
  FROM division_assigned d
), positioned AS (
  SELECT r.*,
    CASE next_department
      WHEN 'Finance & Data' THEN CASE division_rank WHEN 1 THEN 'Finance Lead' WHEN 2 THEN 'Tax Staff' WHEN 3 THEN 'Finance Staff' WHEN 4 THEN 'Data Analyst' ELSE 'Finance & Data Staff' END
      WHEN 'HRGA & Legal' THEN CASE division_rank WHEN 1 THEN 'HRGA & Legal Lead' WHEN 2 THEN 'HR Staff' WHEN 3 THEN 'GA Staff' WHEN 4 THEN 'Legal Staff' ELSE 'HRGA & Legal Staff' END
      WHEN 'Operations' THEN CASE division_rank WHEN 1 THEN 'Operations Lead' WHEN 2 THEN 'Branch Manager' WHEN 3 THEN 'Operations Supervisor' ELSE 'Operations Staff' END
      WHEN 'Brand Communication' THEN CASE division_rank WHEN 1 THEN 'Brand Communication Lead' WHEN 2 THEN 'Content Specialist' WHEN 3 THEN 'Social Media Specialist' ELSE 'Brand Communication Staff' END
      WHEN 'Business Development' THEN CASE division_rank WHEN 1 THEN 'Business Development Lead' WHEN 2 THEN 'Partnership Specialist' ELSE 'Business Development Staff' END
      WHEN 'Physiotherapist' THEN CASE division_rank WHEN 1 THEN 'Physiotherapist Lead' WHEN 2 THEN 'Senior Physiotherapist' ELSE 'Physiotherapist' END
      ELSE CASE division_rank WHEN 1 THEN 'General Affairs Lead' ELSE 'General Staff' END
    END AS next_position,
    first_value(id) OVER (PARTITION BY next_department ORDER BY division_rank) AS division_lead_id,
    row_number() OVER (PARTITION BY next_branch_id ORDER BY id) AS code_seq
  FROM ranked r
)
SELECT * FROM positioned;

-- Move through temporary unique values first so old/new employee-code overlaps cannot collide.
UPDATE employee_directory d
SET employee_code='DEMO-TMP-'||md5(d.id)
FROM employee_demo_seed s WHERE d.id=s.id;

UPDATE employee_directory d SET
  employee_code = s.next_branch_code || '-' ||
    (SELECT string_agg(left(word,1),'') FROM unnest(regexp_split_to_array(s.next_position,'\s+')) WITH ORDINALITY AS words(word,n) WHERE n<=4) || '-' || lpad(s.code_seq::text,4,'0'),
  department = s.next_department,
  position = s.next_position,
  branch_id = s.next_branch_id,
  manager_id = CASE WHEN s.id=s.division_lead_id THEN NULL ELSE s.division_lead_id END,
  email = COALESCE(NULLIF(btrim(s.email),''), 'employee.'||regexp_replace(lower(s.id),'[^a-z0-9]+','-','g')||'@example.test'),
  join_date = COALESCE(s.join_date, DATE '2020-01-01' + (((s.seed_no*29) % 1800)::integer)),
  contract_end = CASE WHEN s.employment_type IN ('Contract','Intern') THEN COALESCE(s.contract_end,COALESCE(s.join_date,DATE '2020-01-01' + (((s.seed_no*29) % 1800)::integer)) + INTERVAL '1 year')::date ELSE s.contract_end END,
  personal = s.personal || jsonb_build_object(
    'firstName',COALESCE(NULLIF(s.personal->>'firstName',''),split_part(s.full_name,' ',1)),
    'lastName',COALESCE(NULLIF(s.personal->>'lastName',''),NULLIF(regexp_replace(s.full_name,'^\S+\s*',''),''),'Employee'),
    'phone',COALESCE(NULLIF(s.personal->>'phone',''),'0812'||lpad(s.seed_no::text,8,'0')),
    'personalEmail',COALESCE(NULLIF(s.personal->>'personalEmail',''),'demo.employee.'||s.seed_no||'@example.test'),
    'birthPlace',COALESCE(NULLIF(s.personal->>'birthPlace',''),'Jakarta (data demo)'),
    'birthday',COALESCE(NULLIF(s.personal->>'birthday',''),to_char(DATE '1980-01-01' + (((s.seed_no*37) % 8000)::integer),'YYYY-MM-DD')),
    'gender',COALESCE(NULLIF(s.personal->>'gender',''),CASE WHEN s.seed_no%2=0 THEN 'Perempuan' ELSE 'Laki-laki' END),
    'level',COALESCE(NULLIF(s.personal->>'level',''),'Staff')),
  identity = s.identity || jsonb_build_object(
    'nik',COALESCE(NULLIF(s.identity->>'nik',''),'99999999'||lpad((50000000+s.seed_no)::text,8,'0')),
    'domicileSame',COALESCE((s.identity->>'domicileSame')::boolean,true),
    'ktpProvince',COALESCE(NULLIF(s.identity->>'ktpProvince',''),'DKI Jakarta (data demo)'),
    'ktpRegency',COALESCE(NULLIF(s.identity->>'ktpRegency',''),'Kota Jakarta Selatan (data demo)'),
    'ktpDistrict',COALESCE(NULLIF(s.identity->>'ktpDistrict',''),'Kebayoran Baru (data demo)'),
    'ktpVillage',COALESCE(NULLIF(s.identity->>'ktpVillage',''),'Senayan (data demo)'),
    'ktpStreet',COALESCE(NULLIF(s.identity->>'ktpStreet',''),'DATA DEMO - JANGAN DIGUNAKAN'),
    'ktpPostal',COALESCE(NULLIF(s.identity->>'ktpPostal',''),'00000'),
    'domicileProvince',CASE WHEN COALESCE((s.identity->>'domicileSame')::boolean,true) THEN s.identity->>'domicileProvince' ELSE COALESCE(NULLIF(s.identity->>'domicileProvince',''),COALESCE(NULLIF(s.identity->>'ktpProvince',''),'DKI Jakarta (data demo)')) END,
    'domicileRegency',CASE WHEN COALESCE((s.identity->>'domicileSame')::boolean,true) THEN s.identity->>'domicileRegency' ELSE COALESCE(NULLIF(s.identity->>'domicileRegency',''),COALESCE(NULLIF(s.identity->>'ktpRegency',''),'Kota Jakarta Selatan (data demo)')) END,
    'domicileDistrict',CASE WHEN COALESCE((s.identity->>'domicileSame')::boolean,true) THEN s.identity->>'domicileDistrict' ELSE COALESCE(NULLIF(s.identity->>'domicileDistrict',''),COALESCE(NULLIF(s.identity->>'ktpDistrict',''),'Kebayoran Baru (data demo)')) END,
    'domicileVillage',CASE WHEN COALESCE((s.identity->>'domicileSame')::boolean,true) THEN s.identity->>'domicileVillage' ELSE COALESCE(NULLIF(s.identity->>'domicileVillage',''),COALESCE(NULLIF(s.identity->>'ktpVillage',''),'Senayan (data demo)')) END,
    'domicileStreet',CASE WHEN COALESCE((s.identity->>'domicileSame')::boolean,true) THEN s.identity->>'domicileStreet' ELSE COALESCE(NULLIF(s.identity->>'domicileStreet',''),COALESCE(NULLIF(s.identity->>'ktpStreet',''),'DATA DEMO - JANGAN DIGUNAKAN')) END,
    'domicilePostal',CASE WHEN COALESCE((s.identity->>'domicileSame')::boolean,true) THEN s.identity->>'domicilePostal' ELSE COALESCE(NULLIF(s.identity->>'domicilePostal',''),COALESCE(NULLIF(s.identity->>'ktpPostal',''),'00000')) END),
  payroll = s.payroll || jsonb_build_object(
    'bank',COALESCE(NULLIF(s.payroll->>'bank',''),'DEMO - bukan bank aktual'),
    'bankAccount',COALESCE(NULLIF(s.payroll->>'bankAccount',''),'DEMO-'||s.seed_no),
    'npwp',COALESCE(NULLIF(s.payroll->>'npwp',''),COALESCE(NULLIF(s.identity->>'nik',''),'99999999'||lpad((50000000+s.seed_no)::text,8,'0'))),
    'payrollStatus',COALESCE(NULLIF(s.payroll->>'payrollStatus',''),'Demo'),
    'bpjsTk',COALESCE(NULLIF(s.payroll->>'bpjsTk',''),'DEMO-'||s.seed_no),
    'bpjsHealth',COALESCE(NULLIF(s.payroll->>'bpjsHealth',''),'DEMO-'||s.seed_no)),
  version=d.version+1,
  updated_at=now()
FROM employee_demo_seed s WHERE d.id=s.id;

UPDATE users u SET department=d.department, branch_id=d.branch_id, updated_at=now()
FROM employee_directory d WHERE d.linked_user_id=u.id AND d.deleted_at IS NULL;

INSERT INTO employee_code_sequences(sequence_key,next_value)
SELECT next_branch_code || '-' || initials,
       max(code_seq)
FROM employee_demo_seed,
LATERAL (SELECT string_agg(left(word,1),'') AS initials FROM unnest(regexp_split_to_array(next_position,'\s+')) WITH ORDINALITY AS words(word,n) WHERE n<=4) letters
GROUP BY next_branch_code,initials
ON CONFLICT(sequence_key) DO UPDATE SET next_value=GREATEST(employee_code_sequences.next_value,EXCLUDED.next_value);

COMMIT;

