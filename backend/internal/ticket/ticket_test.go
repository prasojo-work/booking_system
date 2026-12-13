package ticket

import "testing"

func TestMaskIDNumber(t *testing.T) {
	cases := map[string]string{
		"":                 "",
		"123":              "•••",
		"3171019876543210": "3171••••3210",
		"12345678":         "12••••78",
	}
	for input, want := range cases {
		if got := maskIDNumber(input); got != want {
			t.Errorf("maskIDNumber(%q) = %q, want %q", input, got, want)
		}
	}
}
