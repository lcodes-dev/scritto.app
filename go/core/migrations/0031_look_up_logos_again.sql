-- Domains without a BIMI logo are looked up again: a website's icon can now stand in.
DELETE FROM brand_logos WHERE logo_data_address IS NULL;
