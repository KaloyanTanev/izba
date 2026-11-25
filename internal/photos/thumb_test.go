package photos

import "testing"

func TestPickThumb(t *testing.T) {
	cases := []struct {
		in   map[string]string
		want string
	}{
		{nil, ""},
		{map[string]string{"BA": "/ba", "LB": "/lb"}, "/ba"},
		{map[string]string{"LB": "/lb", "LF": "/lf"}, "/lf"},
		{map[string]string{"FR": "/fr", "LF": "/lf", "BA": "/ba"}, "/fr"},
		{map[string]string{"FR": "", "LF": "/lf"}, "/lf"},
	}
	for _, c := range cases {
		if got := PickThumb(c.in); got != c.want {
			t.Errorf("PickThumb(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}
