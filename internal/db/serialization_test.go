package db

import (
	"encoding/json"
	"testing"
)

func TestMarshalSliceToStrings_empty(t *testing.T) {
	b, err := marshalSliceToStrings(nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "[]" {
		t.Fatalf("%s", b)
	}
}

func TestMarshalSliceToStrings_cards(t *testing.T) {
	b, err := marshalSliceToStrings([]string{"AS", "10H"})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0] != "AS" || out[1] != "10H" {
		t.Fatalf("%#v", out)
	}
}

func TestMarshalGameArrays(t *testing.T) {
	d, p, disc, err := marshalGameArrays([]string{"AS"}, []string{"KD"}, []string{})
	if err != nil {
		t.Fatal(err)
	}
	if string(d) != `["AS"]` || string(p) != `["KD"]` || string(disc) != `[]` {
		t.Fatalf("d=%s p=%s disc=%s", d, p, disc)
	}
}

func TestMarshalTableCards_empty(t *testing.T) {
	b, err := marshalTableCards(nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "{}" {
		t.Fatalf("%s", b)
	}
}

func TestMarshalTableCards_pairs(t *testing.T) {
	b, err := marshalTableCards(map[string]string{"AS": ""})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["AS"] != "" {
		t.Fatalf("%#v", m)
	}
}
