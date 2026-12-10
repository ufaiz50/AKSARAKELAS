ALTER TABLE schools
  ADD COLUMN IF NOT EXISTS nsm varchar(255),
  ADD COLUMN IF NOT EXISTS unit_type varchar(255),
  ADD COLUMN IF NOT EXISTS phone varchar(255),
  ADD COLUMN IF NOT EXISTS province varchar(255),
  ADD COLUMN IF NOT EXISTS postal_code varchar(255),
  ADD COLUMN IF NOT EXISTS foundation varchar(255),
  ADD COLUMN IF NOT EXISTS report_place varchar(255),
  ADD COLUMN IF NOT EXISTS report_date varchar(255);
