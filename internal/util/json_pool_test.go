package util

import (
	"encoding/json"
	"testing"
)

func TestMarshalJSON(t *testing.T) {
	b, err := MarshalJSON(map[string]int{"a": 1})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]int
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["a"] != 1 {
		t.Fatalf("got %#v", m)
	}
}
