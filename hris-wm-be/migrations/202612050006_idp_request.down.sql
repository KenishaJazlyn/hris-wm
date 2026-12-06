DROP TABLE IF EXISTS idp_events;
DROP TABLE IF EXISTS idp_requests;
DELETE FROM permissions WHERE permission_key IN ('idp.create','idp.read_own','idp.read_queue','idp.review');
