package wines

import (
	"context"
	"fmt"
	"slices"
)

// lookupTables are the tables LookupNames may read.
var lookupTables = []string{"grape", "attribute", "food_pairing", "source", "vineyard", "region", "appellation"}

// LookupNames returns every name in a lookup table (grape, attribute,
// food_pairing, source, vineyard, region or appellation), ordered
// case-insensitively. It feeds the form's select options.
func (s *Service) LookupNames(ctx context.Context, table string) ([]string, error) {
	if !slices.Contains(lookupTables, table) {
		return nil, fmt.Errorf("unknown lookup table %q", table)
	}
	rows, err := s.DB.QueryContext(ctx, "SELECT name FROM "+table+" ORDER BY name COLLATE NOCASE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// SizeLiters returns the known bottle sizes in litres, smallest first.
func (s *Service) SizeLiters(ctx context.Context) ([]float64, error) {
	rows, err := s.Q.ListSizes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]float64, len(rows))
	for i, r := range rows {
		out[i] = r.Liters
	}
	return out, nil
}
