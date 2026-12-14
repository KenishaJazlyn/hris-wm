UPDATE employee_directory d
SET personal=jsonb_set(
  d.personal,
  '{profileExtra}',
  COALESCE(d.personal->'profileExtra','{}'::jsonb) || jsonb_build_object(
    'family',COALESCE((SELECT jsonb_agg(jsonb_build_object('name',full_name,'relationship',relationship,'birth',COALESCE(to_char(birthdate,'YYYY-MM-DD'),''),'gender',gender,'occupation',occupation,'phone',phone_number) ORDER BY sort_order,id) FROM employee_family_members r WHERE r.employee_id=d.id),'[]'::jsonb)
  ),
  true
)
WHERE EXISTS(SELECT 1 FROM employee_family_members r WHERE r.employee_id=d.id);

DROP TABLE employee_family_members;
