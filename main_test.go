package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Automata-Harness/automata-plugin-sdk"
)

func callHandle(t *testing.T, method string, params any) (any, error) {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	return handle(method, raw)
}

func asMap(t *testing.T, value any) map[string]any {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	return out
}

func asSlice(t *testing.T, value any, key string) []any {
	t.Helper()
	object := asMap(t, value)
	items, ok := object[key].([]any)
	if !ok {
		t.Fatalf("%s is not an array: %#v", key, object[key])
	}
	return items
}

func writeState(t *testing.T, workspace, session string, state stateDoc) {
	t.Helper()
	path := filepath.Join(workspace, ".automata", "sessions", session, "todo.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write state: %v", err)
	}
}

func fixtureState() stateDoc {
	active := "t1"
	validated := "checks"
	exit := 0
	return stateDoc{
		Version: 1,
		Active:  &active,
		Items: map[string]todoItem{
			"t1": {
				ID: "t1", Title: "Write the store", Kind: "implement",
				Description: "Persist the session todolist as versioned JSON.",
				Skills:      []string{"rust-strict", "development-contracts"},
				Status:      "active", Revision: 2, Frozen: true,
				Checks: []checkDef{{
					ID: "c1", Kind: "test", Description: "the store compiles",
					Command: "cargo test -p automata-tui", ExpectExit: 0, TimeoutS: 10,
				}},
				Results: map[string]checkResult{
					"c1": {Passed: true, ExitCode: &exit, Command: "cargo test", Revision: 2},
				},
				ValidatedBy: &validated,
			},
			"t2": {
				ID: "t2", Title: "Panel", Kind: "implement",
				Description: "Render the sidebar panel.",
				DependsOn:   []string{"t1"}, Status: "open", Revision: 1,
				Checks: []checkDef{{
					ID: "c1", Kind: "command", Description: "failing repro",
					Command: "false", ExpectExit: 0, TimeoutS: 5,
				}},
			},
		},
	}
}

func TestDescribeBuildsStructuredSidebarAndDetail(t *testing.T) {
	workspace := t.TempDir()
	writeState(t, workspace, "sess_1", fixtureState())
	action := map[string]any{
		"type":    "describe",
		"context": map[string]any{"workspace": workspace, "session": "sess_1"},
	}
	result, err := callHandle(t, "ui.control", map[string]any{"action": action})
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	doc := asMap(t, result)
	if doc["version"].(float64) != 2 || doc["label"] != "Session todolist" {
		t.Fatalf("unexpected doc header: %#v", doc)
	}
	panels := asSlice(t, doc, "sidebar")
	if len(panels) != 1 {
		t.Fatalf("expected one panel, got %d", len(panels))
	}
	panel := panels[0].(map[string]any)
	if panel["id"] != "todo" || panel["title"] != "Todos" || panel["plugin"] != "todo" {
		t.Fatalf("unexpected panel: %#v", panel)
	}
	items := panel["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected two items, got %d", len(items))
	}
	first := items[0].(map[string]any)
	if first["id"] != "t1" || first["state"] != "active" || first["label"] != "t1 Write the store" {
		t.Fatalf("unexpected first item: %#v", first)
	}
	detail := first["detail"].(map[string]any)
	if detail["title"] != "t1 · Write the store" {
		t.Fatalf("unexpected title: %#v", detail["title"])
	}
	subtitle, _ := detail["subtitle"].(string)
	if subtitle != "implement · active · validated by checks" {
		t.Fatalf("unexpected subtitle %q", subtitle)
	}
	sections := detail["sections"].([]any)
	byLabel := map[string]map[string]any{}
	for _, section := range sections {
		entry := section.(map[string]any)
		byLabel[entry["label"].(string)] = entry
	}
	if byLabel["Description"]["text"] != "Persist the session todolist as versioned JSON." {
		t.Fatalf("description missing: %#v", byLabel["Description"])
	}
	skills := byLabel["Skills"]["items"].([]any)
	if len(skills) != 2 || skills[0] != "rust-strict" {
		t.Fatalf("skills missing: %#v", skills)
	}
	evidence := byLabel["Evidence"]["items"].([]any)
	if len(evidence) != 1 {
		t.Fatalf("evidence missing: %#v", evidence)
	}
	entry := evidence[0].(map[string]any)
	if entry["ok"] != true {
		t.Fatalf("expected passed evidence: %#v", entry)
	}
	text, _ := entry["text"].(string)
	if text != "c1 the store compiles — passed" {
		t.Fatalf("unexpected evidence text %q", text)
	}
	second := items[1].(map[string]any)
	secondSections := second["detail"].(map[string]any)["sections"].([]any)
	foundPending := false
	for _, section := range secondSections {
		entry := section.(map[string]any)
		if entry["label"] == "Evidence" {
			for _, raw := range entry["items"].([]any) {
				item := raw.(map[string]any)
				if item["ok"] == nil {
					foundPending = true
				}
			}
		}
		if entry["label"] == "Depends on" {
			deps := entry["items"].([]any)
			if len(deps) != 1 || deps[0] != "t1 (active)" {
				t.Fatalf("unexpected dependencies: %#v", deps)
			}
		}
	}
	if !foundPending {
		t.Fatal("pending check was not marked with ok: null")
	}
}

func TestDescribeMissingAndMalformedState(t *testing.T) {
	workspace := t.TempDir()
	action := map[string]any{
		"type":    "describe",
		"context": map[string]any{"workspace": workspace, "session": "sess_missing"},
	}
	result, err := callHandle(t, "ui.control", map[string]any{"action": action})
	if err != nil {
		t.Fatalf("describe missing: %v", err)
	}
	if sidebar := asSlice(t, result, "sidebar"); len(sidebar) != 0 {
		t.Fatalf("expected empty sidebar, got %#v", sidebar)
	}
	noContext, err := callHandle(t, "ui.control", map[string]any{"action": map[string]any{"type": "describe"}})
	if err != nil {
		t.Fatalf("describe no context: %v", err)
	}
	if sidebar := asSlice(t, noContext, "sidebar"); len(sidebar) != 0 {
		t.Fatalf("expected empty sidebar without context, got %#v", sidebar)
	}
	path := filepath.Join(workspace, ".automata", "sessions", "sess_bad", "todo.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	badAction := map[string]any{
		"type":    "describe",
		"context": map[string]any{"workspace": workspace, "session": "sess_bad"},
	}
	badResult, err := callHandle(t, "ui.control", map[string]any{"action": badAction})
	if err != nil {
		t.Fatalf("describe malformed: %v", err)
	}
	panels := asSlice(t, badResult, "sidebar")
	if len(panels) != 1 {
		t.Fatalf("expected degraded panel, got %#v", panels)
	}
	item := panels[0].(map[string]any)["items"].([]any)[0].(map[string]any)
	if item["label"] != "todo state unreadable" {
		t.Fatalf("unexpected degraded item: %#v", item)
	}
}

func TestRegistrationKeybindingAndPane(t *testing.T) {
	result, err := callHandle(t, "plugin.register", map[string]any{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	reg := asMap(t, result)
	if reg["name"] != "todo" || reg["version"] != "0.1.0" {
		t.Fatalf("unexpected registration: %#v", reg)
	}
	bindings := asSlice(t, result, "keybindings")
	binding := bindings[0].(map[string]any)
	if binding["id"] != "todo.open" || binding["label"] != "Open todolist" {
		t.Fatalf("unexpected binding: %#v", binding)
	}
	keys := binding["keys"].([]any)
	if len(keys) != 1 || keys[0] != "alt+o" {
		t.Fatalf("unexpected keys: %#v", keys)
	}
	actionResult, err := callHandle(t, "ui.action", map[string]any{"id": "todo.open"})
	if err != nil {
		t.Fatalf("todo.open: %v", err)
	}
	effects := asSlice(t, actionResult, "effects")
	effect := effects[0].(map[string]any)
	if effect["type"] != "open_pane" || effect["pane"] != "todo" {
		t.Fatalf("unexpected effect: %#v", effect)
	}
	if _, err := callHandle(t, "ui.action", map[string]any{"id": "todo.missing"}); err == nil {
		t.Fatal("unknown action accepted")
	}
	pane, err := callHandle(t, "ui.pane", map[string]any{"pane": "todo"})
	if err != nil {
		t.Fatalf("ui.pane: %v", err)
	}
	if pane == nil {
		t.Fatal("empty pane scene")
	}
	if _, err := callHandle(t, "ui.pane", map[string]any{"pane": "other"}); err == nil {
		t.Fatal("unknown pane accepted")
	}
	if _, err := callHandle(t, "ui.control", map[string]any{"action": map[string]any{"type": "apply"}}); err == nil {
		t.Fatal("unknown control action accepted")
	}
	if _, err := callHandle(t, "missing.method", map[string]any{}); !errors.Is(err, sdk.ErrUnknownMethod) {
		t.Fatalf("expected ErrUnknownMethod, got %v", err)
	}
}
