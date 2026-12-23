package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Automata-Harness/automata-plugin-sdk"
)

type checkDef struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	Description string  `json:"description"`
	Command     string  `json:"command"`
	ExpectExit  int     `json:"expect_exit"`
	TimeoutS    float64 `json:"timeout_s"`
}

type checkResult struct {
	Passed   bool   `json:"passed"`
	ExitCode *int   `json:"exit_code"`
	TimedOut bool   `json:"timed_out"`
	Output   string `json:"output"`
	Command  string `json:"command"`
	Revision int    `json:"revision"`
}

type judgement struct {
	Rationale string `json:"rationale"`
	Revision  int    `json:"revision"`
}

type todoItem struct {
	ID            string                 `json:"id"`
	Title         string                 `json:"title"`
	Kind          string                 `json:"kind"`
	Description   string                 `json:"description"`
	Skills        []string               `json:"skills"`
	DependsOn     []string               `json:"depends_on"`
	Status        string                 `json:"status"`
	Revision      int                    `json:"revision"`
	Frozen        bool                   `json:"frozen"`
	Checks        []checkDef             `json:"checks"`
	Results       map[string]checkResult `json:"results"`
	Judgement     *judgement             `json:"judgement"`
	ValidatedBy   *string                `json:"validated_by"`
	BlockedReason *string                `json:"blocked_reason"`
}

type stateDoc struct {
	Version int                 `json:"version"`
	Active  *string             `json:"active"`
	Items   map[string]todoItem `json:"items"`
}

func register() map[string]any {
	return map[string]any{
		"name":    "todo",
		"version": "0.1.0",
		"panes": []map[string]any{
			{"id": "todo", "title": "Todolist"},
		},
		"controls": []map[string]any{
			{"id": "todo", "label": "Session todolist"},
		},
		"keybindings": []map[string]any{
			{
				"id": "todo.open", "label": "Open todolist",
				"keys": []string{"alt+o"}, "context": "global",
			},
		},
	}
}

func safeSession(session string) error {
	if session == "" {
		return errors.New("context.session is required")
	}
	if session == "." || session == ".." || strings.ContainsAny(session, "/\\") || strings.Contains(session, "..") {
		return fmt.Errorf("invalid session id %q", session)
	}
	return nil
}

func statePath(workspace, session string) (string, error) {
	if strings.TrimSpace(workspace) == "" {
		return "", errors.New("context.workspace is required")
	}
	if err := safeSession(session); err != nil {
		return "", err
	}
	return filepath.Join(workspace, ".automata", "sessions", session, "todo.json"), nil
}

func loadState(workspace, session string) (stateDoc, bool, error) {
	path, err := statePath(workspace, session)
	if err != nil {
		return stateDoc{}, false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return stateDoc{}, false, nil
	}
	if err != nil {
		return stateDoc{}, false, err
	}
	var state stateDoc
	if err := json.Unmarshal(data, &state); err != nil {
		return stateDoc{}, false, fmt.Errorf("%s: %w", path, err)
	}
	if state.Version != 1 {
		return stateDoc{}, false, fmt.Errorf("%s: unsupported todo state version %d", path, state.Version)
	}
	if state.Items == nil {
		state.Items = map[string]todoItem{}
	}
	return state, true, nil
}

func idNumber(id string) int {
	if number, err := strconv.Atoi(strings.TrimPrefix(id, "t")); err == nil {
		return number
	}
	return 0
}

func sortedIDs(items map[string]todoItem) []string {
	ids := make([]string, 0, len(items))
	for id := range items {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		ni, nj := idNumber(ids[i]), idNumber(ids[j])
		if ni != nj {
			return ni < nj
		}
		return ids[i] < ids[j]
	})
	return ids
}

func trimCommand(command string) string {
	command = strings.TrimSpace(command)
	if len(command) > 56 {
		return command[:53] + "..."
	}
	return command
}

func evidenceLine(check checkDef, result *checkResult) (string, any) {
	label := check.ID
	if label == "" {
		label = "check"
	}
	what := check.Description
	if what == "" {
		what = trimCommand(check.Command)
	}
	line := fmt.Sprintf("%s %s", label, what)
	if result == nil {
		return line + " — pending", nil
	}
	if result.TimedOut {
		return line + " — timed out", false
	}
	if result.Passed {
		return line + " — passed", true
	}
	if result.ExitCode != nil {
		return fmt.Sprintf("%s — failed (exit %d)", line, *result.ExitCode), false
	}
	return line + " — failed", false
}

func buildDetail(state stateDoc, id string, item todoItem) map[string]any {
	subtitle := item.Kind
	if item.Status != "" {
		if subtitle != "" {
			subtitle += " · "
		}
		subtitle += item.Status
	}
	if item.ValidatedBy != nil && *item.ValidatedBy != "" {
		subtitle += " · validated by " + *item.ValidatedBy
	}
	if item.BlockedReason != nil && *item.BlockedReason != "" {
		subtitle += " · " + *item.BlockedReason
	}
	sections := []map[string]any{}
	if description := strings.TrimSpace(item.Description); description != "" {
		sections = append(sections, map[string]any{
			"label": "Description", "text": description,
		})
	}
	if len(item.DependsOn) > 0 {
		lines := make([]string, 0, len(item.DependsOn))
		for _, dependency := range item.DependsOn {
			status := "missing"
			if other, ok := state.Items[dependency]; ok {
				status = other.Status
			}
			lines = append(lines, fmt.Sprintf("%s (%s)", dependency, status))
		}
		sections = append(sections, map[string]any{
			"label": "Depends on", "items": lines,
		})
	}
	if len(item.Skills) > 0 {
		sections = append(sections, map[string]any{
			"label": "Skills", "items": item.Skills,
		})
	}
	if len(item.Checks) > 0 {
		entries := make([]map[string]any, 0, len(item.Checks))
		for _, check := range item.Checks {
			var result *checkResult
			if item.Results != nil {
				if value, ok := item.Results[check.ID]; ok {
					copied := value
					result = &copied
				}
			}
			text, ok := evidenceLine(check, result)
			entries = append(entries, map[string]any{"text": text, "ok": ok})
		}
		sections = append(sections, map[string]any{
			"label": "Evidence", "items": entries,
		})
	} else {
		sections = append(sections, map[string]any{
			"label": "Evidence",
			"text":  "No checks; completion requires a judgement rationale.",
		})
	}
	if item.Judgement != nil && strings.TrimSpace(item.Judgement.Rationale) != "" {
		sections = append(sections, map[string]any{
			"label": "Judgement", "text": item.Judgement.Rationale,
		})
	}
	return map[string]any{
		"title":    fmt.Sprintf("%s · %s", id, item.Title),
		"subtitle": subtitle,
		"sections": sections,
	}
}

func sidebarPanels(state stateDoc, present bool) []map[string]any {
	if !present {
		return []map[string]any{}
	}
	ids := sortedIDs(state.Items)
	if len(ids) == 0 {
		return []map[string]any{}
	}
	entries := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		item := state.Items[id]
		entries = append(entries, map[string]any{
			"id":     id,
			"label":  fmt.Sprintf("%s %s", id, item.Title),
			"state":  item.Status,
			"detail": buildDetail(state, id, item),
		})
	}
	return []map[string]any{{
		"id": "todo", "title": "Todos", "plugin": "todo", "items": entries,
	}}
}

func describe(action map[string]any) map[string]any {
	doc := map[string]any{"version": 2, "label": "Session todolist"}
	context, _ := action["context"].(map[string]any)
	workspace, _ := context["workspace"].(string)
	session, _ := context["session"].(string)
	if strings.TrimSpace(workspace) == "" || strings.TrimSpace(session) == "" {
		doc["sidebar"] = []map[string]any{}
		return doc
	}
	state, present, err := loadState(workspace, session)
	if err != nil {
		doc["sidebar"] = []map[string]any{{
			"id": "todo", "title": "Todos", "plugin": "todo",
			"items": []map[string]any{{
				"id": "error", "label": "todo state unreadable", "state": "blocked",
				"detail": map[string]any{
					"title": "Todos unavailable", "subtitle": "todo.json could not be read",
					"sections": []map[string]any{{"label": "Error", "text": err.Error()}},
				},
			}},
		}}
		return doc
	}
	doc["sidebar"] = sidebarPanels(state, present)
	return doc
}

func paneScene(pane string) (map[string]any, error) {
	if pane != "todo" {
		return nil, fmt.Errorf("unknown plugin pane %q", pane)
	}
	return map[string]any{
		"scene": map[string]any{
			"title": "Todolist",
			"nodes": []map[string]any{{
				"id": "todo-pane", "role": "region", "name": "Session todolist",
				"text":    "Open the session todolist with Alt-O to inspect items and evidence.",
				"actions": []string{"click"}, "state": map[string]any{"visible": true},
			}},
		},
	}, nil
}

func handle(method string, raw json.RawMessage) (any, error) {
	switch method {
	case "plugin.register":
		return register(), nil
	case "ui.control":
		var params struct {
			Action map[string]any `json:"action"`
		}
		_ = json.Unmarshal(raw, &params)
		if params.Action == nil {
			return nil, errors.New("ui.control requires an action")
		}
		kind, _ := params.Action["type"].(string)
		if kind == "" || kind == "describe" {
			return describe(params.Action), nil
		}
		return nil, fmt.Errorf("unknown todo control action %q", kind)
	case "ui.pane":
		var params struct {
			Pane string `json:"pane"`
		}
		_ = json.Unmarshal(raw, &params)
		return paneScene(params.Pane)
	case "ui.action":
		var params struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(raw, &params)
		if params.ID == "todo.open" {
			return map[string]any{
				"ok": true,
				"effects": []map[string]any{
					{"type": "open_pane", "pane": "todo"},
				},
			}, nil
		}
		return nil, fmt.Errorf("unknown plugin action %q", params.ID)
	case "plugin.shutdown":
		return map[string]any{"bye": true}, nil
	default:
		return nil, sdk.ErrUnknownMethod
	}
}

func main() {
	if err := sdk.Serve(handle); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
