package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const root = "../.."

func TestGeneratedFilesAreUpToDate(t *testing.T) {
	files, err := generate(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		// Git may change the ends of the lines on Windows
		if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
			t.Errorf("%s does not follow from %s: run 'make messages' and commit the result", name, schemaFile)
		}
	}
}

func TestMessagesAreDocumented(t *testing.T) {
	s, err := load(filepath.Join(root, schemaFile))
	if err != nil {
		t.Fatal(err)
	}
	const name = "docs/websocket_messages.md"
	doc, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range slices.Concat(s.Types, s.Client, s.Server) {
		if !slices.ContainsFunc(s.Types, func(part object) bool { return part.Name == o.Name }) && !bytes.Contains(doc, []byte("`"+o.Name+"`")) {
			t.Errorf("%s does not mention the message %s", name, o.Name)
		}
		for _, f := range o.Fields {
			// active_game is described as `data.game_id`
			if !bytes.Contains(doc, []byte("`"+f.Name+"`")) && !bytes.Contains(doc, []byte("`"+f.Name+".")) {
				t.Errorf("%s does not mention the field %s of %s", name, f.Name, o.Name)
			}
		}
	}
}

func TestParseRejectsMistakes(t *testing.T) {
	for name, raw := range map[string]string{
		"unknown key":          `{"server": [{"name": "a", "feilds": []}]}`,
		"unknown type":         `{"server": [{"name": "a", "fields": [{"name": "b", "type": "strnig"}]}]}`,
		"unknown list":         `{"server": [{"name": "a", "fields": [{"name": "b", "type": "Card[]"}]}]}`,
		"flag from the server": `{"server": [{"name": "a", "fields": [{"name": "b", "type": "flag"}]}]}`,
		"same message twice":   `{"client": [{"name": "a"}], "server": [{"name": "a"}]}`,
		"same field twice":     `{"server": [{"name": "a", "fields": [{"name": "b", "type": "int"}, {"name": "b", "type": "int"}]}]}`,
		"reserved field":       `{"client": [{"name": "a", "fields": [{"name": "type", "type": "string"}]}]}`,
		"same as nothing":      `{"server": [{"name": "a", "same_as": "b"}]}`,
	} {
		if _, err := parse([]byte(raw)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestOptionalFields(t *testing.T) {
	s, err := parse([]byte(`{
		"enums": [{"name": "Colour", "values": [{"value": "red"}]}],
		"types": [{"name": "Point", "fields": [{"name": "x", "type": "int"}]}],
		"server": [{"name": "a", "fields": [
			{"name": "point", "type": "Point", "optional": true},
			{"name": "points", "type": "Point[]", "optional": true},
			{"name": "colour", "type": "Colour", "optional": true},
			{"name": "by_id", "type": "map<Point>"}
		]}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	for code, wants := range map[string][]string{
		string(s.goCode()): {"Point *Point `json:\"point,omitempty\"`", "Points []Point", "Colour string", "ByID map[string]Point"},
		string(s.tsCode()): {"point?: Point;", "points?: Point[];", "colour?: Colour;", "by_id: Record<string, Point>;"},
	} {
		for _, want := range wants {
			if !strings.Contains(code, want) {
				t.Errorf("no %q in\n%s", want, code)
			}
		}
	}
}
