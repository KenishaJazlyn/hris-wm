UPDATE employee_directory d
SET personal=jsonb_set(
  d.personal,
  '{profileExtra}',
  COALESCE(d.personal->'profileExtra','{}'::jsonb) || jsonb_build_object(
    'emergency',COALESCE((SELECT jsonb_agg(jsonb_build_object('name',contact_name,'relationship',relationship,'phone',phone_number,'alternate',alternative_phone_number) ORDER BY sort_order,id) FROM employee_emergency_contacts r WHERE r.employee_id=d.id),'[]'::jsonb),
    'formal',COALESCE((SELECT jsonb_agg(jsonb_build_object('institution',institution_name,'degree',degree,'study',field_of_study,'period',period,'grade',grade) ORDER BY sort_order,id) FROM employee_educations r WHERE r.employee_id=d.id AND r.education_type='formal'),'[]'::jsonb),
    'informal',COALESCE((SELECT jsonb_agg(jsonb_build_object('name',training_name,'organizer',organizer,'date',COALESCE(to_char(education_date,'YYYY-MM-DD'),''),'certificate',certificate_reference) ORDER BY sort_order,id) FROM employee_educations r WHERE r.employee_id=d.id AND r.education_type='informal'),'[]'::jsonb),
    'experience',COALESCE((SELECT jsonb_agg(jsonb_build_object('company',company,'position',job_position,'start',COALESCE(to_char(start_date,'YYYY-MM-DD'),''),'end',COALESCE(to_char(end_date,'YYYY-MM-DD'),''),'description',description) ORDER BY sort_order,id) FROM employee_work_experiences r WHERE r.employee_id=d.id),'[]'::jsonb),
    'additional',COALESCE((SELECT jsonb_agg(jsonb_build_object('label',information_name,'value',information_value) ORDER BY sort_order,id) FROM employee_additional_info r WHERE r.employee_id=d.id),'[]'::jsonb)
  ),
  true
)
WHERE EXISTS(SELECT 1 FROM employee_emergency_contacts r WHERE r.employee_id=d.id)
   OR EXISTS(SELECT 1 FROM employee_educations r WHERE r.employee_id=d.id)
   OR EXISTS(SELECT 1 FROM employee_work_experiences r WHERE r.employee_id=d.id)
   OR EXISTS(SELECT 1 FROM employee_additional_info r WHERE r.employee_id=d.id);

DROP TABLE employee_additional_info;
DROP TABLE employee_work_experiences;
DROP TABLE employee_educations;
DROP TABLE employee_emergency_contacts;
