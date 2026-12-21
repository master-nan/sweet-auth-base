package service

import (
	myerrors "backend/internal/errors"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type VersionChange struct {
	Area   string `json:"area"`
	Object string `json:"object"`
	Key    string `json:"key"`
	Before string `json:"before"`
	After  string `json:"after"`
}
type VersionComparison struct {
	Compatible bool            `json:"compatible"`
	Revision   string          `json:"revision"`
	Changes    []VersionChange `json:"changes"`
}
type versionKey struct{ area, object, key string }

// Compare properties by stable table and field codes. Positional sections,
// tabs and rules include their position so moves are visible as well.
func (a designSnapshot) values() (map[versionKey]string, map[string]string) {
	items := map[versionKey]string{}
	put := func(area, object, key string, value any) {
		raw, _ := json.Marshal(value)
		str := string(raw)
		if len(raw) > 0 && raw[0] == '"' {
			_ = json.Unmarshal(raw, &str)
		}
		if string(raw) == "null" {
			str = ""
		}
		items[versionKey{area, object, key}] = str
	}
	put("form", a.Table, "form_open_mode", a.Form)
	put("form", a.Table, "detail_open_mode", a.Detail)
	put("relations", a.Table, "master_detail_mode", a.Mode)
	names := map[string]string{}
	for _, f := range a.Fields {
		names[fmt.Sprintf("#%d", f.Id)] = f.FieldName
		name := f.Table + "." + f.FieldCode
		put("fields", name, "field_type", f.FieldType)
		put("fields", name, "field_length", f.FieldLength)
		put("fields", name, "decimal_length", f.FieldDecimalLength)
		put("fields", name, "numeric_precision", f.NumericPrecision)
		put("fields", name, "numeric_scale", f.NumericScale)
		put("fields", name, "nullable", f.IsNull)
		for key, value := range f.settings() {
			put("fields", name, key, value)
		}
	}
	for _, r := range a.Relations {
		name := r.Table + "." + r.ForeignKey
		names[fmt.Sprintf("#%d", r.Id)] = r.DocumentTab + " (" + r.Table + ")"
		put("relations", name, "reference_key", r.ReferenceKey)
		for key, value := range r.settings() {
			put("relations", name, key, value)
		}
	}
	ref := func(id int) string {
		if id == 0 {
			return ""
		}
		return fmt.Sprintf("#%d", id)
	}
	fields := func(ids []int) string {
		parts := make([]string, len(ids))
		for i, id := range ids {
			parts[i] = ref(id)
		}
		return strings.Join(parts, ", ")
	}
	if a.Layout == nil {
		return items, names
	}
	put("form", a.Table, "columns", a.Layout.Columns)
	for i, s := range a.Layout.Sections {
		item := fmt.Sprintf("#%02d", i+1)
		put("form", item, "title", s.Title)
		put("form", item, "fields", fields(s.FieldIDs))
	}
	for i, tab := range a.Layout.Tabs {
		put("tabs", fmt.Sprintf("#%02d", i+1), "tab", ref(tab.RelationID))
		put("tabs", fmt.Sprintf("#%02d", i+1), "fields", fields(tab.FieldIDs))
	}
	if list := a.Layout.ListView; list != nil {
		put("list", a.Table, "dense", list.Dense)
		put("list", a.Table, "pin_first", list.PinFirst)
		for i, c := range list.Columns {
			put("list", c.Code, "sequence", i+1)
			put("list", c.Code, "hidden", c.Hidden)
			put("list", c.Code, "label", c.Label)
			put("list", c.Code, "align", c.Align)
			put("list", c.Code, "width", c.Width)
			put("list", c.Code, "bold", c.Bold)
			put("list", c.Code, "summary", c.Summary)
		}
	}
	if n := a.Layout.Numbering; n != nil {
		put("numbering", a.Table, "enabled", n.Enabled)
		put("numbering", a.Table, "field", ref(n.FieldID))
		put("numbering", a.Table, "prefix", n.Prefix)
		put("numbering", a.Table, "date_format", n.DateFormat)
		put("numbering", a.Table, "reset", n.Reset)
		put("numbering", a.Table, "digits", n.Digits)
		put("numbering", a.Table, "allow_manual", n.AllowManual)
	}
	if flow := a.Layout.Flow; flow != nil {
		put("flow", a.Table, "enabled", flow.Enabled)
		put("flow", a.Table, "field", ref(flow.FieldID))
		put("flow", a.Table, "initial", flow.Initial)
		for _, p := range flow.Protections {
			put("flow", p.State, "deny_edit", p.DenyEdit)
			put("flow", p.State, "deny_delete", p.DenyDelete)
		}
		for i, action := range flow.Actions {
			key := fmt.Sprintf("#%02d · %s", i+1, action.Name)
			put("flow", key, "from", action.From)
			put("flow", key, "to", action.To)
			put("flow", key, "tab", ref(action.RequireID))
			if r := action.Reminder; r != nil {
				put("flow", key, "deadline", r.Deadline)
				if r.Deadline {
					base := ref(r.FieldID)
					if r.FieldID == 0 {
						base = "gmt_create"
					}
					put("flow", key, "base_date", base)
					put("flow", key, "days", r.Days)
					put("flow", key, "advance", r.Advance)
				}
				put("flow", key, "missing", r.Missing)
			}
			put("flow", key, "button_code", action.ButtonCode)
			if len(action.Handlers) > 0 {
				var handlers []string
				for _, h := range action.Handlers {
					handlers = append(handlers, fmt.Sprintf("%s · %s (#%d)", h.Kind, h.Label, h.ID))
				}
				put("flow", key, "handlers", strings.Join(handlers, ", "))
			}
		}
	}
	for i, r := range a.Layout.Rules {
		key := fmt.Sprintf("#%02d · %s", i+1, r.Name)
		for prop, value := range map[string]any{"kind": r.Kind, "enabled": r.Enabled, "source": ref(r.SourceID), "tab": ref(r.RelationID), "field": ref(r.FieldID), "match": r.Match, "left": ref(r.LeftID), "right": ref(r.RightID), "metric": r.Metric, "operation": r.Operation, "precision": r.Precision, "position": r.Position, "scenes": strings.Join(r.Scenes, ", "), "message": r.Message} {
			put("rules", key, prop, value)
		}
	}
	return items, names
}

func displayVersionValue(key, value string, names map[string]string) string {
	switch key {
	case "fields", "source", "field", "tab", "left", "right":
		refs := strings.Split(value, ", ")
		for i, id := range refs {
			if label := names[id]; label != "" {
				refs[i] = label
			}
		}
		return strings.Join(refs, ", ")
	}
	return value
}

func compareVersions(a, b *versionState) VersionComparison {
	result := VersionComparison{Compatible: a.compatible(b.designSnapshot), Revision: versionDigest(a.digest + b.digest), Changes: []VersionChange{}}
	left, before := a.values()
	right, after := b.values()
	keys := make([]versionKey, 0)
	for k, v := range left {
		if v != right[k] {
			keys = append(keys, k)
		}
	}
	for k, v := range right {
		if _, seen := left[k]; !seen && v != "" {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(x, y versionKey) int {
		if x.area != y.area {
			return strings.Compare(x.area, y.area)
		}
		if x.object != y.object {
			return strings.Compare(x.object, y.object)
		}
		return strings.Compare(x.key, y.key)
	})
	for _, k := range keys {
		result.Changes = append(result.Changes, VersionChange{k.area, k.object, k.key, displayVersionValue(k.key, left[k], before), displayVersionValue(k.key, right[k], after)})
	}
	return result
}

func (s *SysTableService) CompareDesignVersions(ctx context.Context, id, from, to int) (VersionComparison, error) {
	if id <= 0 || from < 0 || to <= 0 {
		return VersionComparison{}, myerrors.ErrParamInvalid
	}
	db := s.sysTableRepo.DBWithContext(ctx)
	var a *versionState
	var err error
	if from == 0 {
		a, err = currentDesign(db, id, false)
	} else {
		a, err = storedDesign(db, id, from)
	}
	if err != nil {
		return VersionComparison{}, err
	}
	b, err := storedDesign(db, id, to)
	if err != nil {
		return VersionComparison{}, err
	}
	return compareVersions(a, b), nil
}
