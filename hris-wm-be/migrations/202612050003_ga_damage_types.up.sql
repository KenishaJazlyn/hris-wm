CREATE TABLE ga_damage_types (
  id text PRIMARY KEY,
  code text NOT NULL UNIQUE,
  name text NOT NULL UNIQUE,
  status text NOT NULL CHECK (status IN ('Active','Inactive')) DEFAULT 'Active',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO ga_damage_types(id,code,name) VALUES
  ('ga-damage-electrical','ELECTRICAL','Kelistrikan'),
  ('ga-damage-plumbing','PLUMBING','Plumbing'),
  ('ga-damage-air-conditioning','AIR-CONDITIONING','AC'),
  ('ga-damage-furniture','FURNITURE','Furniture'),
  ('ga-damage-building','BUILDING','Bangunan'),
  ('ga-damage-equipment','EQUIPMENT','Peralatan'),
  ('ga-damage-other','OTHER','Lainnya')
ON CONFLICT DO NOTHING;

CREATE INDEX ga_attachments_request_idx ON ga_attachments(request_id, created_at);
