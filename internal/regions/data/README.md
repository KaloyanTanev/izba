# EU PDO wine regions

`eu_pdo_regions.json` holds the EU wine PDO areas used for region lookup.

- Source: Candiago et al. 2022, "Geographical indications of EU wines", doi:10.1038/s41597-022-01513-0 (figshare collection doi:10.6084/m9.figshare.c.5877659). Licence: CC0.
- Files used: `EU_PDO.gpkg` (https://ndownloader.figshare.com/files/35955185) and `PDO_EU_id.csv` (https://ndownloader.figshare.com/files/35191360).
- Geometry is reprojected from EPSG:3035 to WGS84, simplified (topology preserving) with a tolerance of 0.00675 degrees, and rounded to 5 decimals. The file is about 2.4 MB with 1,170 regions.
- Bulgarian names are transliterated with the Streamlined System and Greek/Cypriot names with ELOT 743 (as `internal/translit` does). `native_name` keeps the original spelling.

