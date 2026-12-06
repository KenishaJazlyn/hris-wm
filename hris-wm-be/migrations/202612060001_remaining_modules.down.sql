DROP TABLE IF EXISTS referral_incentive_events;
DROP TABLE IF EXISTS referral_incentives;
DROP TABLE IF EXISTS people_case_files;
DROP TABLE IF EXISTS people_case_events;
DROP TABLE IF EXISTS people_cases;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE permission_key IN ('loan.create','loan.read_own','loan.read_queue','loan.review','legal.create','legal.read_own','legal.read_queue','legal.review','referral.create','referral.read_own','referral.read_queue','referral.review'));
DELETE FROM permissions WHERE permission_key IN ('loan.create','loan.read_own','loan.read_queue','loan.review','legal.create','legal.read_own','legal.read_queue','legal.review','referral.create','referral.read_own','referral.read_queue','referral.review');
