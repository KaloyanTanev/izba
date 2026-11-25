package scan

import (
	"strings"

	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/vocab"
)

const toolName = "record_wine"

// systemPrompt pins the answer shape now that tool use cannot be forced.
const systemPrompt = "Always answer by calling the record_wine tool exactly once. Do not reply with plain text."

// wire names the model picks from: the lowercase ASCII labels of the
// vocabulary, mapped back to stored codes by matchLabel.
func wire(l vocab.List) []string {
	out := make([]string, len(l))
	for i, e := range l {
		out[i] = vocab.Wire(e.Label)
	}
	return out
}

// subtypeWire lists the wire names of a wine type's subtypes, for the schema.
func subtypeWire(wineType string) string {
	return strings.Join(wire(vocab.SubtypesOf(wineType)), ", ")
}

// prompt is the user text sent after the images. The field shapes live in the
// tool schema; this carries the extraction guidance.
const prompt = "These are one or two photos of a wine bottle's labels, front and/or back. Read them " +
	"carefully, including the small print on the back label, and record everything you can find by " +
	"calling the record_wine tool. Leave out any field you cannot determine from the labels, unless " +
	"that field's description tells you to infer or guess."

func str(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func enumStr(desc string, values []string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

func strList(desc string) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": map[string]any{"type": "string"}}
}

// schema is the JSON schema of the record_wine tool input. Barcode and
// location are deliberately absent.
func schema() map[string]any {
	agingNote := " For both ageing stages: use the months printed on the label (source \"label\"); " +
		"otherwise the legal minimum for the wine's designation, e.g. Rioja Reserva or Barolo " +
		"(source \"designation\"); otherwise 0 with source \"assumed\"."
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name":    str("wine name"),
			"country": enumStr("ISO2 country code of the wine's origin", geo.CountryCodes()),
			"type":    enumStr("type of wine", wire(vocab.WineTypes)),
			"size": map[string]any{
				"type":        "number",
				"description": "bottle size in litres, e.g. 0.75; if the label does not state it, give your best guess",
			},
			"grapes": strList("the grape varieties. If the label names none, infer them only when the wine's type, region " +
				"or appellation clearly implies them (Chianti is Sangiovese, Chablis is Chardonnay, red " +
				"Rioja is mostly Tempranillo); leave empty if nothing can reasonably be inferred"),
			"vintage": integer("four-digit harvest year, e.g. 2019. It is not always next to the name: it may be printed " +
				"elsewhere, for instance as large numerals on the back label, so check both photos; leave " +
				"out only if there is no year anywhere"),
			"abs":       map[string]any{"type": "number", "description": "alcohol by volume, in percent"},
			"sweetness": enumStr("sweetness category", wire(vocab.Categories)),
			"subtype": enumStr("how the wine was made; always give one for these types, judging from the "+
				"label, designation and region (Champagne, Cava and Crémant are traditional method, Prosecco "+
				"is tank method; noble-rot wines are late harvest; a clairet is a dark rosé): for sparkling "+
				subtypeWire("SP")+"; for rosé "+subtypeWire("RO")+"; for dessert "+subtypeWire("DE")+
				". Omit for other types.",
				wire(vocab.Subtypes)),
			"vineyard":    strList("list of vineyard names"),
			"region":      str("region"),
			"appellation": str("appellation"),
			"producer": str("the producer's name exactly as printed in Latin script; if the label prints it in " +
				"both Cyrillic/Greek and Latin script, use the Latin one; omit legal-form words only if they are " +
				"not printed"),
			"producer_address": str("the town (and street, if printed) from the producer/bottler line, e.g. " +
				"\"Selanovtsi, Bulgaria\", in Latin script if printed so"),
			"pdo": str("the protected designation of origin the label claims (PDO/DOP/AOP/AOC/DOC/ЗНП), name " +
				"only; omit if the label says it has none or names only a PGI/IGP/ЗГУ"),
			"colour": enumStr("the colour of the wine itself", vocab.Colours.Codes()),
			"pairings": map[string]any{
				"type": "array",
				"description": "Choose 3 to 6 food categories. Judge by this specific wine's style (grape, " +
					"region and producer style), not just by its colour. \"great\" is an excellent match, " +
					"\"good\" a fine one.",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"category": map[string]any{"type": "string", "enum": vocab.FoodCategories.Codes()},
						"strength": map[string]any{"type": "string", "enum": vocab.PairingStrengths.Codes()},
					},
					"required": []string{"category", "strength"},
				},
			},
			"body":    integer("1 (light) to 5 (full)"),
			"acidity": integer("1 (low) to 5 (high)"),
			"tannin":  integer("1 (none/soft) to 5 (very grippy); use 1 for white wines"),
			"barrel_months": integer("months of oak/barrel ageing before bottling." +
				agingNote),
			"barrel_source":    enumStr("where barrel_months comes from", vocab.AgingSources.Codes()),
			"bottle_months":    integer("months of bottle ageing before release." + agingNote),
			"bottle_source":    enumStr("where bottle_months comes from", vocab.AgingSources.Codes()),
			"serving_temp_min": integer("lowest recommended serving temperature in Celsius"),
			"serving_temp_max": integer("highest recommended serving temperature in Celsius"),
			"decant_minutes":   integer("recommended decanting time in minutes, 0 if none"),
			"drink_from":       integer("four-digit year the wine starts to drink well"),
			"drink_until":      integer("four-digit year the wine is past its best"),
			"tasting_notes": str("one or two sentences describing the expected taste, no more than 1000 " +
				"characters"),
		},
	}
}
