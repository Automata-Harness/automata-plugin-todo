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
	Scope         []string               `json:"scope"`
	Deliverable   string                 `json:"deliverable"`
	ADRRefs       []string               `json:"adr_refs"`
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

type planEvidence struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Statement  string  `json:"statement"`
	Command    string  `json:"command"`
	ExpectExit int     `json:"expect_exit"`
	TimeoutS   float64 `json:"timeout_s"`
}

type planEvidenceRecord struct {
	CheckID  string `json:"check_id"`
	Status   string `json:"status"`
	ExitCode *int   `json:"exit_code"`
	Output   string `json:"output"`
	Attempt  int    `json:"attempt"`
}

type planItem struct {
	Title           string               `json:"title"`
	Kind            string               `json:"kind"`
	Description     string               `json:"description"`
	Scope           []string             `json:"scope"`
	Deliverable     string               `json:"deliverable"`
	DependsOn       []string             `json:"depends_on"`
	Status          string               `json:"status"`
	ADRRefs         []string             `json:"adr_refs"`
	Evidence        []planEvidence       `json:"evidence"`
	EvidenceRecords []planEvidenceRecord `json:"evidence_records"`
	BlockedReason   *string              `json:"blocked_reason"`
}

type planMeta struct {
	Goal            string   `json:"goal"`
	SuccessCriteria []string `json:"success_criteria"`
}

type planDoc struct {
	Version int                 `json:"version"`
	Kind    string              `json:"kind"`
	Plan    string              `json:"plan"`
	Status  string              `json:"status"`
	Meta    planMeta            `json:"meta"`
	Items   map[string]planItem `json:"items"`
}

func register() map[string]any {
	return map[string]any{
		"name":    "automata-todo",
		"version": "0.1.0",
		"panes": []map[string]any{
			{"id": "todo", "title": "Todolist"},
		},
		"controls": []map[string]any{
			{"id": "todo", "label": "Session todolist"},
		},
		"keybindings": []map[string]any{
			{
				"id": "automata-todo.open", "label": "Open todolist",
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
	if len(item.ADRRefs) > 0 {
		subtitle += " · " + strings.Join(item.ADRRefs, ", ")
	}
	sections := []map[string]any{}
	if description := strings.TrimSpace(item.Description); description != "" {
		sections = append(sections, map[string]any{
			"label": "Description", "text": description,
		})
	}
	if deliverable := strings.TrimSpace(item.Deliverable); deliverable != "" {
		sections = append(sections, map[string]any{
			"label": "Deliverable", "text": deliverable,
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
	if len(item.Scope) > 0 {
		sections = append(sections, map[string]any{
			"label": "Scope", "items": item.Scope,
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

func planState(plan planDoc) stateDoc {
	items := make(map[string]todoItem, len(plan.Items))
	for id, item := range plan.Items {
		commands := make(map[string]string, len(item.Evidence))
		checks := make([]checkDef, 0, len(item.Evidence))
		for _, evidence := range item.Evidence {
			commands[evidence.ID] = evidence.Command
			checks = append(checks, checkDef{
				ID:          evidence.ID,
				Kind:        evidence.Kind,
				Description: evidence.Statement,
				Command:     evidence.Command,
				ExpectExit:  evidence.ExpectExit,
				TimeoutS:    evidence.TimeoutS,
			})
		}
		results := make(map[string]checkResult, len(item.EvidenceRecords))
		for _, record := range item.EvidenceRecords {
			results[record.CheckID] = checkResult{
				Passed:   record.Status == "passed",
				ExitCode: record.ExitCode,
				Output:   record.Output,
				Command:  commands[record.CheckID],
				Revision: record.Attempt,
			}
		}
		items[id] = todoItem{
			ID:            id,
			Title:         item.Title,
			Kind:          item.Kind,
			Description:   item.Description,
			Scope:         item.Scope,
			Deliverable:   item.Deliverable,
			ADRRefs:       item.ADRRefs,
			DependsOn:     item.DependsOn,
			Status:        item.Status,
			Checks:        checks,
			Results:       results,
			BlockedReason: item.BlockedReason,
		}
	}
	return stateDoc{Version: 1, Items: items}
}

func sidebarPanels(state stateDoc, present bool, plan *planDoc) []map[string]any {
	entries := []map[string]any{}
	text := ""
	if plan != nil && plan.Kind == "automata.todo.plan" {
		planned := planState(*plan)
		for _, id := range sortedIDs(planned.Items) {
			item := planned.Items[id]
			entries = append(entries, map[string]any{
				"id":     fmt.Sprintf("plan:%s:%s", plan.Plan, id),
				"label":  fmt.Sprintf("%s %s", id, item.Title),
				"state":  item.Status,
				"detail": buildDetail(planned, id, item),
			})
		}
		if plan.Meta.Goal != "" || plan.Status != "" {
			text = fmt.Sprintf("Plan %s", plan.Plan)
			if plan.Status != "" {
				text += " · " + plan.Status
			}
			if goal := strings.TrimSpace(plan.Meta.Goal); goal != "" {
				text += "\nGoal: " + goal
			}
		}
	}
	if present {
		for _, id := range sortedIDs(state.Items) {
			item := state.Items[id]
			entries = append(entries, map[string]any{
				"id":     id,
				"label":  fmt.Sprintf("%s %s", id, item.Title),
				"state":  item.Status,
				"detail": buildDetail(state, id, item),
			})
		}
	}
	if len(entries) == 0 && text == "" {
		return []map[string]any{}
	}
	panel := map[string]any{
		"id": "todo", "title": "Todos", "plugin": "automata-todo", "items": entries,
	}
	if text != "" {
		panel["text"] = text
	}
	if plan != nil && plan.Kind == "automata.todo.plan" {
		panel["always"] = true
	}
	return []map[string]any{panel}
}

func unreadablePanel(message string) []map[string]any {
	return []map[string]any{{
		"id": "todo", "title": "Todos", "plugin": "automata-todo",
		"items": []map[string]any{{
			"id": "error", "label": "todo state unreadable", "state": "blocked",
			"detail": map[string]any{
				"title": "Todos unavailable", "subtitle": "todo.json could not be read",
				"sections": []map[string]any{{"label": "Error", "text": message}},
			},
		}},
	}}
}

func stateFromValue(value any) (stateDoc, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return stateDoc{}, err
	}
	var state stateDoc
	if err := json.Unmarshal(raw, &state); err != nil {
		return stateDoc{}, err
	}
	if state.Version != 1 {
		return stateDoc{}, fmt.Errorf("unsupported todo state version %d", state.Version)
	}
	if state.Items == nil {
		state.Items = map[string]todoItem{}
	}
	return state, nil
}

func planFromValue(value any) *planDoc {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var plan planDoc
	if err := json.Unmarshal(raw, &plan); err != nil {
		return nil
	}
	if plan.Kind != "automata.todo.plan" {
		return nil
	}
	if plan.Items == nil {
		plan.Items = map[string]planItem{}
	}
	return &plan
}

func validPlanName(name string) bool {
	if name == "" {
		return false
	}
	for index, character := range name {
		if index == 0 {
			if character < 'a' || character > 'z' {
				return false
			}
			continue
		}
		if (character < 'a' || character > 'z') &&
			(character < '0' || character > '9') && character != '-' {
			return false
		}
	}
	return true
}

func loadSessionPlan(workspace, session string) *planDoc {
	pointerPath := filepath.Join(workspace, ".automata", "sessions", session, "plan.json")
	data, err := os.ReadFile(pointerPath)
	if err != nil {
		return nil
	}
	var pointer struct {
		Plan string `json:"plan"`
	}
	if json.Unmarshal(data, &pointer) != nil {
		return nil
	}
	name := strings.TrimSpace(pointer.Plan)
	if !validPlanName(name) {
		return nil
	}
	data, err = os.ReadFile(filepath.Join(workspace, ".automata", "plans", name+".json"))
	if err != nil {
		return nil
	}
	var plan planDoc
	if json.Unmarshal(data, &plan) != nil || plan.Kind != "automata.todo.plan" {
		return nil
	}
	if plan.Items == nil {
		plan.Items = map[string]planItem{}
	}
	return &plan
}

func describe(action map[string]any) map[string]any {
	doc := map[string]any{"version": 2, "label": "Todolist"}
	context, _ := action["context"].(map[string]any)
	workspace, _ := context["workspace"].(string)
	session, _ := context["session"].(string)
	if strings.TrimSpace(workspace) == "" || strings.TrimSpace(session) == "" {
		doc["sidebar"] = []map[string]any{}
		return doc
	}
	var state stateDoc
	present := false
	var plan *planDoc
	if provided, ok := context["state"].(map[string]any); ok {
		if rawTodo, ok := provided["todo"]; ok && rawTodo != nil {
			decoded, err := stateFromValue(rawTodo)
			if err != nil {
				doc["sidebar"] = unreadablePanel(err.Error())
				return doc
			}
			state = decoded
			present = true
		}
		if rawPlan, ok := provided["plan"]; ok && rawPlan != nil {
			plan = planFromValue(rawPlan)
		}
	} else {
		loaded, exists, err := loadState(workspace, session)
		if err != nil {
			doc["sidebar"] = unreadablePanel(err.Error())
			return doc
		}
		state, present = loaded, exists
		plan = loadSessionPlan(workspace, session)
	}
	doc["sidebar"] = sidebarPanels(state, present, plan)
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
				"id": "todo-pane", "role": "region", "name": "Todolist",
				"text":    "Open the todolist with Alt-O to inspect session and plan items.",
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
		if params.ID == "automata-todo.open" || params.ID == "todo.open" {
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
