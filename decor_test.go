package main

import "testing"

func TestCheckDecor(t *testing.T) {
	ok := []Decoration{{ID: "xmas", On: true, From: "12-20", To: "12-26"}, {ID: "cny", On: true, From: "2027-02-05", To: "2027-02-08"}, {ID: "loykrathong"}, {ID: "nope", On: true}}
	got, err := checkDecor(ok)
	if err != nil || len(got) != 3 {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range [][]Decoration{
		{{ID: "xmas", On: true, From: "12-20"}},
		{{ID: "xmas", From: "13-01", To: "12-26"}},
		{{ID: "xmas", From: "2026-12-20", To: "12-26"}},
		{{ID: "xmas", From: "12-32", To: "12-26"}},
	} {
		if _, err := checkDecor(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}
