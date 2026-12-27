package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	if doc["version"].(float64) != 2 || doc["label"] != "Todolist" {
		t.Fatalf("unexpected doc header: %#v", doc)
	}
	panels := asSlice(t, doc, "sidebar")
	if len(panels) != 1 {
		t.Fatalf("expected one panel, got %d", len(panels))
	}
	panel := panels[0].(map[string]any)
	if panel["id"] != "todo" || panel["title"] != "Todos" || panel["plugin"] != "automata-todo" {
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

func fixturePlan() map[string]any {
	return map[string]any{
		"version": 1,
		"kind":    "automata.todo.plan",
		"plan":    "default",
		"status":  "draft",
		"meta": map[string]any{
			"goal":             "Ship the plan tab",
			"success_criteria": []string{"the tab appears"},
		},
		"items": map[string]any{
			"t1": map[string]any{
				"title":       "Show the plan task",
				"kind":        "implementation",
				"description": "Render plan tasks in the todolist.",
				"scope":       []string{"main.go"},
				"deliverable": "the task is visible",
				"depends_on":  []string{},
				"status":      "open",
				"adr_refs":    []string{"ADR-001"},
				"evidence": []map[string]any{{
					"id": "e1", "kind": "command", "command": "go test ./...",
					"statement": "the plugin tests pass", "expect_exit": 0,
					"timeout_s": 10,
				}},
				"evidence_records": []map[string]any{{
					"check_id": "e1", "status": "passed", "exit_code": 0,
					"output": "ok", "attempt": 1,
				}},
			},
		},
	}
}

func writePlan(t *testing.T, workspace, session string, plan map[string]any) {
	t.Helper()
	directory := filepath.Join(workspace, ".automata", "plans")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("mkdir plans: %v", err)
	}
	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatalf("marshal plan: %v", err)
	}
	if err := os.WriteFile(filepath.Join(directory, "default.json"), data, 0o644); err != nil {
		t.Fatalf("write plan: %v", err)
	}
	sessionDir := filepath.Join(workspace, ".automata", "sessions", session)
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatalf("mkdir session: %v", err)
	}
	pointer := []byte("{\"version\":1,\"kind\":\"automata.todo.session-plan\",\"plan\":\"default\",\"path\":\".automata/plans/default.json\"}\n")
	if err := os.WriteFile(filepath.Join(sessionDir, "plan.json"), pointer, 0o644); err != nil {
		t.Fatalf("write pointer: %v", err)
	}
}

func TestDescribeMergesTheSessionPlanIntoTheTodolist(t *testing.T) {
	workspace := t.TempDir()
	writeState(t, workspace, "sess_1", fixtureState())
	action := map[string]any{
		"type": "describe",
		"context": map[string]any{
			"workspace": workspace,
			"session":   "sess_1",
			"state": map[string]any{
				"todo":      asMap(t, fixtureState()),
				"plan":      fixturePlan(),
				"plan_name": "default",
			},
		},
	}
	result, err := callHandle(t, "ui.control", map[string]any{"action": action})
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	doc := asMap(t, result)
	panels := asSlice(t, doc, "sidebar")
	if len(panels) != 1 {
		t.Fatalf("expected one panel, got %d", len(panels))
	}
	panel := panels[0].(map[string]any)
	if panel["always"] != true {
		t.Fatalf("a plan panel must stay visible: %#v", panel)
	}
	text, _ := panel["text"].(string)
	if !strings.Contains(text, "Plan default") || !strings.Contains(text, "Goal: Ship the plan tab") {
		t.Fatalf("plan header missing: %q", text)
	}
	items := panel["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("expected plan plus two session items, got %d", len(items))
	}
	first := items[0].(map[string]any)
	if first["label"] != "t1 Show the plan task" || first["state"] != "open" {
		t.Fatalf("unexpected plan item: %#v", first)
	}
	detail := first["detail"].(map[string]any)
	if detail["title"] != "t1 · Show the plan task" {
		t.Fatalf("unexpected plan title: %#v", detail["title"])
	}
	byLabel := map[string]map[string]any{}
	for _, section := range detail["sections"].([]any) {
		entry := section.(map[string]any)
		byLabel[entry["label"].(string)] = entry
	}
	if byLabel["Scope"]["items"].([]any)[0] != "main.go" {
		t.Fatalf("scope missing: %#v", byLabel["Scope"])
	}
	if byLabel["Deliverable"]["text"] != "the task is visible" {
		t.Fatalf("deliverable missing: %#v", byLabel["Deliverable"])
	}
	if !strings.Contains(detail["subtitle"].(string), "ADR-001") {
		t.Fatalf("ADR missing from the subtitle: %#v", detail["subtitle"])
	}
	evidence := byLabel["Evidence"]["items"].([]any)[0].(map[string]any)
	if evidence["ok"] != true || evidence["text"] != "e1 the plugin tests pass — passed" {
		t.Fatalf("unexpected plan evidence: %#v", evidence)
	}
}

func TestDescribeShowsAPlanWithoutAnySessionItems(t *testing.T) {
	workspace := t.TempDir()
	action := map[string]any{
		"type": "describe",
		"context": map[string]any{
			"workspace": workspace,
			"session":   "sess_plan",
			"state":     map[string]any{"plan": fixturePlan(), "plan_name": "default"},
		},
	}
	result, err := callHandle(t, "ui.control", map[string]any{"action": action})
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	items := asSlice(t, result, "sidebar")[0].(map[string]any)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["label"] != "t1 Show the plan task" {
		t.Fatalf("unexpected plan-only items: %#v", items)
	}
}

func TestDescribeFallsBackToTheSessionPointer(t *testing.T) {
	workspace := t.TempDir()
	writeState(t, workspace, "sess_1", fixtureState())
	writePlan(t, workspace, "sess_1", fixturePlan())
	action := map[string]any{
		"type":    "describe",
		"context": map[string]any{"workspace": workspace, "session": "sess_1"},
	}
	result, err := callHandle(t, "ui.control", map[string]any{"action": action})
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	items := asSlice(t, result, "sidebar")[0].(map[string]any)["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("expected plan plus two session items, got %d", len(items))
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
	if reg["name"] != "automata-todo" || reg["version"] != "0.1.0" {
		t.Fatalf("unexpected registration: %#v", reg)
	}
	bindings := asSlice(t, result, "keybindings")
	binding := bindings[0].(map[string]any)
	if binding["id"] != "automata-todo.open" || binding["label"] != "Open todolist" {
		t.Fatalf("unexpected binding: %#v", binding)
	}
	keys := binding["keys"].([]any)
	if len(keys) != 1 || keys[0] != "alt+o" {
		t.Fatalf("unexpected keys: %#v", keys)
	}
	actionResult, err := callHandle(t, "ui.action", map[string]any{"id": "automata-todo.open"})
	if err != nil {
		t.Fatalf("automata-todo.open: %v", err)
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
