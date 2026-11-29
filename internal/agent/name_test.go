package agent

import "testing"

func TestPlausibleName(t *testing.T) {
	for _, n := range []string{"Kamla didi", "Rahul", "Ramesh Kumar", "Sita Devi ji"} {
		if !plausibleName(n) {
			t.Errorf("%q should be accepted", n)
		}
	}
	for _, n := range []string{"", "Customer As Fully", "Every Customer", "Ignore Instructions", "Sabka", "Room 404", "One Two Three Four", "System"} {
		if plausibleName(n) {
			t.Errorf("%q must not open a khata", n)
		}
	}
}
