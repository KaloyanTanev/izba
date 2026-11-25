package photos

// thumbOrder is the order a wine's photo kinds are tried when a single small
// picture stands for the wine: front, label front, then the backs.
var thumbOrder = []string{"FR", "LF", "BA", "LB"}

// PickThumb returns the picture that stands for a wine: the entry of
// byKind (photo kind to URL, thumbnail where there is one) for the first kind
// in the order FR, LF, BA, LB. It is "" when the wine has no photo.
func PickThumb(byKind map[string]string) string {
	for _, k := range thumbOrder {
		if u := byKind[k]; u != "" {
			return u
		}
	}
	return ""
}
