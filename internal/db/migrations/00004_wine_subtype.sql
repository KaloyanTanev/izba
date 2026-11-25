-- A wine's subtype is a style within its type (pét-nat for sparkling, clairet
-- for rosé, ...); see vocab.TypeSubtypes. Empty is none or unknown.
ALTER TABLE wine ADD COLUMN subtype TEXT NOT NULL DEFAULT '' CHECK (subtype IN ('','petnat','traditional','tank','frizzante','vin_gris','clairet','blush','late_harvest','noble_rot','ice_wine','dried_grape','port','sherry','madeira','marsala','vdn'));
