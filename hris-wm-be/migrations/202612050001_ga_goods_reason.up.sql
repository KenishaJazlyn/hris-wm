-- The GA goods form captures its required long-form explanation in request_reason.
UPDATE ga_requests
SET request_reason = description
WHERE request_type = 'Goods'
  AND request_reason = ''
  AND description <> '';
