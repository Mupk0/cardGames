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
		"includes nothing":     `{"server": [{"name": "a", "includes": "B"}]}`,
		"includes a message":   `{"server": [{"name": "a"}, {"name": "b", "includes": "a"}]}`,
		"client includes":      `{"types": [{"name": "B"}], "client": [{"name": "a", "includes": "B"}]}`,
		"part includes":        `{"types": [{"name": "B"}, {"name": "C", "includes": "B"}]}`,
		"includes and same_as": `{"types": [{"name": "B"}], "server": [{"name": "a"}, {"name": "b", "same_as": "a", "includes": "B"}]}`,
		"included field twice": `{"types": [{"name": "B", "fields": [{"name": "x", "type": "int"}]}], "server": [{"name": "a", "includes": "B", "fields": [{"name": "x", "type": "int"}]}]}`,
		"game of the server":   `{"server": [{"name": "a", "game": "chess"}]}`,
		"list from a client":   `{"client": [{"name": "a", "fields": [{"name": "b", "type": "card[]"}]}]}`,
		"name of the commands": `{"client": [{"name": "a", "game": "chess"}, {"name": "chess_command"}]}`,
	} {
		if _, err := parse([]byte(raw)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestIncludedFields(t *testing.T) {
	s, err := parse([]byte(`{
		"types": [{"name": "Common", "fields": [{"name": "x", "type": "int"}]}],
		"server": [
			{"name": "one_state", "includes": "Common", "fields": [{"name": "y", "type": "int"}]},
			{"name": "one_watch", "same_as": "one_state"},
			{"name": "other_state", "includes": "Common"}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	for code, wants := range map[string][]string{
		string(s.goCode()): {"TypeOneState or TypeOneWatch\nCommon\nY int", "TypeOtherState\nCommon\n}"},
		string(s.tsCode()): {"interface OneStateMessage extends Common {\n  type: \"one_state\";\n  y: number;\n}", "interface OtherStateMessage extends Common {"},
	} {
		for _, want := range wants {
			if !strings.Contains(code, want) {
				t.Errorf("no %q in\n%s", want, code)
			}
		}
	}
}

func TestCommands(t *testing.T) {
	s, err := parse([]byte(`{"client": [
		{"name": "chess_move", "game": "chess", "fields": [{"name": "to", "type": "string"}, {"name": "at", "type": "int", "optional": true}]},
		{"name": "chess_draw", "game": "chess"},
		{"name": "go_move", "game": "go"},
		{"name": "ready", "fields": [{"name": "on", "type": "flag"}]}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	goCode, tsCode := string(s.goCode()), string(s.tsCode())
	for code, wants := range map[string][]string{
		goCode: {
			"To string `json:\"to\"`\nAt int `json:\"at,omitempty\"`", `return ChessMove{To: m.String("to"), At: m.Int("at")}`,
			`func (ChessDraw) Game() string { return "chess" }`, "On bool", `return Ready{On: m.Bool("on")}`,
		},
		tsCode: {"type ChessCommand =\n  | ChessMoveMessage\n  | ChessDrawMessage;", "type GoCommand =\n  | GoMoveMessage;"},
	} {
		for _, want := range wants {
			if !strings.Contains(code, want) {
				t.Errorf("no %q in\n%s", want, code)
			}
		}
	}
	if strings.Contains(goCode, "func (Ready) Game()") {
		t.Error("a command outside the games has a game")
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
