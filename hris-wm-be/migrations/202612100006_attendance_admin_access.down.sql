DELETE FROM role_permissions rp USING roles r, permissions p
WHERE rp.role_id=r.id AND rp.permission_id=p.id
  AND r.role_key IN ('admin','superadmin')
  AND p.permission_key IN ('attendance.review','attendance.manage');
