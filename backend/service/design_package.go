package service

import (
	"backend/dto/request"
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/model"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const designFormat = "sweet.design/1"
const moduleFormat = "sweet.design/2"
const designSizeLimit = 2 << 20

// IDs in Layout are one-based positions in the sorted field/relation manifests,
// never primary keys from the exporting database. Zero means no rule target.
type DesignPackage struct {
	Format    string                 `json:"format"`
	Table     string                 `json:"table_code"`
	Fields    []designField          `json:"fields"`
	Relations []designRelation       `json:"relations"`
	Widths    map[string]designWidth `json:"widths"`
	Layout    *model.FormLayout      `json:"layout"`
	Menus     []designMenu           `json:"menus,omitempty"`
}

type designField struct {
	Code       string                            `json:"code"`
	Type       enum.SysTableFieldType            `json:"type"`
	Input      enum.SysTableFieldInputType       `json:"input"`
	List       bool                              `json:"list"`
	Insert     string                            `json:"insert"`
	Update     string                            `json:"update"`
	Detail     bool                              `json:"detail"`
	Dictionary string                            `json:"dictionary,omitempty"`
	Lookup     *metadata.RelationDisplayMetadata `json:"lookup,omitempty"`
	Display    *fieldDisplay                     `json:"display,omitempty"`
}

type designRelation struct {
	Table     string        `json:"table_code"`
	Reference string        `json:"reference_key"`
	Foreign   string        `json:"foreign_key"`
	Tab       string        `json:"document_tab"`
	Quantity  string        `json:"quantity_field"`
	Price     string        `json:"price_field"`
	Amount    string        `json:"amount_field"`
	Fields    []designField `json:"fields"`
}

type designWidth struct {
	Form   uint8 `json:"form_span"`
	Detail uint8 `json:"detail_span"`
}

type DesignReview struct {
	Labels   map[string]string `json:"labels"`
	Backup   DesignPackage     `json:"backup"`
	Revision string            `json:"revision"`
	Changes  []string          `json:"changes"`
	Applied  bool              `json:"applied"`
}

type designContext struct {
	master      metadata.TableMetadata
	children    map[int]metadata.TableMetadata
	packageData DesignPackage
	fieldIDs    []int
	relationIDs []int
	childIDs    [][]int
	tables      map[int]model.SysTable
	menus       []model.SysMenu
}

func designScene(visible, readonly bool) string {
	if !visible {
		return "hidden"
	}
	if readonly {
		return "readonly"
	}
	return "edit"
}

func (d *designContext) designFields(table metadata.TableMetadata, foreign string) ([]designField, []int, error) {
	var fields []designField
	ids := map[string]int{}
	module := d.packageData.Format == moduleFormat
	var raw map[string]model.SysTableField
	if module {
		raw = tableFieldByCode(d.tables[table.ID].TableFields)
	}
	for _, f := range table.Fields {
		if f.TableID != table.ID || (!module && !f.ListVisible && !f.InsertVisible && !f.UpdateVisible && !f.DetailVisible) {
			continue
		}
		if foreign != "" && (f.SystemManaged || f.PrimaryKey || f.Code == foreign || (!module && !f.InsertVisible && !f.UpdateVisible && !f.DetailVisible)) {
			continue
		}
		if ids[f.Code] != 0 {
			return nil, nil, myerrors.NewValidationError("字段编码不唯一：" + table.Code + "." + f.Code)
		}
		ids[f.Code] = f.ID
		field := designField{Code: f.Code, Type: f.StorageType, Input: f.UIComponent, List: foreign == "" && f.ListVisible, Insert: designScene(f.InsertVisible, f.InsertReadonly), Update: designScene(f.UpdateVisible, f.UpdateReadonly), Detail: f.DetailVisible, Lookup: f.Relation}
		if f.DictionaryCode != nil {
			field.Dictionary = *f.DictionaryCode
		}
		if module && !f.SystemManaged && !f.PrimaryKey && (f.Category == "" || f.Category == enum.NormalField) {
			field.List = f.ListVisible
			field.Display = &fieldDisplay{Name: f.DisplayName, Sequence: raw[f.Code].Sequence, InheritDetail: raw[f.Code].DetailVisible == nil}
		}
		fields = append(fields, field)
	}
	slices.SortFunc(fields, func(a, b designField) int { return strings.Compare(a.Code, b.Code) })
	order := make([]int, len(fields))
	for i, f := range fields {
		order[i] = ids[f.Code]
	}
	return fields, order, nil
}

// Read only the master and its configured one-to-many tabs. An uploaded file
// cannot select additional tables, arbitrary column values or SQL.
func readDesign(tx *gorm.DB, id int, lock bool, scope string) (*designContext, error) {
	if scope != "" && scope != "module" {
		return nil, myerrors.ErrParamInvalid
	}
	locked := func(db *gorm.DB) *gorm.DB {
		if lock {
			return db.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		return db
	}
	var master model.SysTable
	query := locked(tx).Preload("TableFields", locked).Preload("TableRelations", locked)
	if scope == "module" {
		query = query.Preload("TableIndexes.IndexFields", locked).Preload("TableIndexes", locked)
	}
	if err := query.First(&master, id).Error; err != nil {
		return nil, err
	}
	if !master.State {
		return nil, myerrors.NewValidationError("业务表未启用")
	}
	d := &designContext{master: metadata.ProjectTable(master), children: map[int]metadata.TableMetadata{}}
	pkg := &d.packageData
	pkg.Format = designFormat
	pkg.Table = d.master.Code
	if scope == "module" {
		pkg.Format = moduleFormat
		d.tables = map[int]model.SysTable{id: master}
		if err := d.loadMenus(locked(tx), locked); err != nil {
			return nil, err
		}
	}
	pkg.Widths = map[string]designWidth{}
	for _, f := range d.master.Fields {
		if f.TableID == id && !f.SystemManaged && (scope == "module" || f.InsertVisible || f.UpdateVisible || f.DetailVisible) {
			pkg.Widths[f.Code] = designWidth{f.FormSpan, f.DetailSpan}
		}
	}
	var err error
	pkg.Fields, d.fieldIDs, err = d.designFields(d.master, "")
	if err != nil {
		return nil, err
	}
	var links []metadata.RelationMetadata
	var childTables []int
	for _, rel := range d.master.Relations {
		if rel.TableID != id || rel.RelationType != enum.OneToMany || strings.TrimSpace(rel.DocumentTab) == "" {
			continue
		}
		links = append(links, rel)
		childTables = append(childTables, rel.RelatedTableID)
	}
	if len(links) > 0 {
		var children []model.SysTable
		if err := locked(tx).Preload("TableFields", locked).Where("state = ?", true).Order("id").Find(&children, childTables).Error; err != nil {
			return nil, err
		}
		for _, child := range children {
			d.children[child.Id] = metadata.ProjectTable(child)
			if d.tables != nil {
				d.tables[child.Id] = child
			}
		}
	}
	key := func(rel metadata.RelationMetadata) string {
		return strings.Join([]string{d.children[rel.RelatedTableID].Code, rel.ReferenceKey, rel.ForeignKey}, "\x00")
	}
	slices.SortFunc(links, func(a, b metadata.RelationMetadata) int { return strings.Compare(key(a), key(b)) })
	for i, link := range links {
		child, ok := d.children[link.RelatedTableID]
		if !ok || link.ReferenceKey == "" || link.ForeignKey == "" {
			return nil, myerrors.NewValidationError("明细关联无效：" + link.DocumentTab)
		}
		if i > 0 && key(link) == key(links[i-1]) {
			return nil, myerrors.NewValidationError("明细关联键重复：" + link.DocumentTab)
		}
		fields, ids, err := d.designFields(child, link.ForeignKey)
		if err != nil {
			return nil, err
		}
		pkg.Relations = append(pkg.Relations, designRelation{Table: child.Code, Reference: link.ReferenceKey, Foreign: link.ForeignKey, Tab: link.DocumentTab, Quantity: link.QuantityField, Price: link.PriceField, Amount: link.AmountField, Fields: fields})
		d.relationIDs = append(d.relationIDs, link.ID)
		d.childIDs = append(d.childIDs, ids)
	}
	if err := d.validate(master.FormLayout); err != nil {
		return nil, err
	}
	pkg.Layout, err = d.translate(master.FormLayout, true)
	return d, err
}

func (d *designContext) validate(layout *model.FormLayout) error {
	if layout == nil {
		return nil
	}
	return validateFormLayout(&request.FormLayoutEdit{Layout: *layout}, d.master, func(id int) (metadata.TableMetadata, error) {
		child, ok := d.children[id]
		if !ok {
			return child, myerrors.NewValidationError("关联子表不可用")
		}
		return child, nil
	})
}

func (d *designContext) translate(source *model.FormLayout, export bool) (*model.FormLayout, error) {
	if source == nil {
		return nil, nil
	}
	// Clone the complete layout before remapping any nested references.
	data, err := json.Marshal(source)
	if err != nil {
		return nil, err
	}
	var layout model.FormLayout
	if err = json.Unmarshal(data, &layout); err != nil {
		return nil, err
	}
	var invalid bool
	convert := func(ref *int, ids []int) int {
		index := *ref - 1
		if export {
			index = slices.Index(ids, *ref)
		}
		if index < 0 || index >= len(ids) {
			invalid = true
			return -1
		}
		if export {
			*ref = index + 1
		} else {
			*ref = ids[index]
		}
		return index
	}
	child := func(rel *int) []int {
		i := convert(rel, d.relationIDs)
		if i < 0 {
			return nil
		}
		return d.childIDs[i]
	}
	for _, section := range layout.Sections {
		for i := range section.FieldIDs {
			convert(&section.FieldIDs[i], d.fieldIDs)
		}
	}
	for i := range layout.Tabs {
		tab := &layout.Tabs[i]
		ids := child(&tab.RelationID)
		for j := range tab.FieldIDs {
			convert(&tab.FieldIDs[j], ids)
		}
	}
	if n := layout.Numbering; n != nil && n.FieldID != 0 {
		convert(&n.FieldID, d.fieldIDs)
	}
	if flow := layout.Flow; flow != nil {
		if flow.FieldID != 0 {
			convert(&flow.FieldID, d.fieldIDs)
		}
		for i := range flow.Actions {
			if r := flow.Actions[i].Reminder; r != nil && r.FieldID != 0 {
				convert(&r.FieldID, d.fieldIDs)
			}
			if flow.Actions[i].RequireID != 0 {
				convert(&flow.Actions[i].RequireID, d.relationIDs)
			}
		}
	}
	for i := range layout.Rules {
		r := &layout.Rules[i]
		if r.SourceID != 0 {
			convert(&r.SourceID, d.fieldIDs)
		}
		if r.RelationID != 0 || r.FieldID != 0 {
			ids := child(&r.RelationID)
			if r.FieldID != 0 {
				convert(&r.FieldID, ids)
			}
		}
		if r.LeftID != 0 {
			convert(&r.LeftID, d.relationIDs)
		}
		if r.RightID != 0 {
			convert(&r.RightID, d.relationIDs)
		}
	}
	if invalid {
		return nil, myerrors.NewValidationError("设计中存在失效的字段或明细引用，请检查后重新保存设计")
	}
	return &layout, nil
}

func (s *SysTableService) ExportDesign(ctx context.Context, id int, scope string) (DesignPackage, error) {
	d, err := readDesign(s.sysTableRepo.DBWithContext(ctx), id, false, scope)
	if err != nil {
		return DesignPackage{}, err
	}
	return d.packageData, nil
}

func parseDesign(raw json.RawMessage) (DesignPackage, error) {
	var pkg DesignPackage
	if err := decodeDesignPackage(raw, &pkg); err != nil {
		return pkg, err
	}
	if (pkg.Format != designFormat && pkg.Format != moduleFormat) || pkg.Table == "" {
		return pkg, myerrors.NewValidationError("配置包格式不正确、版本不支持或内容不完整")
	}
	return pkg, nil
}

func decodeDesignPackage(raw json.RawMessage, pkg any) error {
	invalid := myerrors.NewValidationError("配置包格式不正确、版本不支持或内容不完整")
	if len(raw) > designSizeLimit {
		return myerrors.NewValidationError("配置包不能超过 2 MiB")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(pkg) != nil {
		return invalid
	}
	// A missing layout or a missing boolean must not silently become a reset.
	normalized, err := json.Marshal(pkg)
	var before, after any
	if err != nil || json.Unmarshal(raw, &before) != nil || json.Unmarshal(normalized, &after) != nil || !reflect.DeepEqual(before, after) {
		return invalid
	}
	return nil
}

func compareFields(table string, current, incoming []designField) error {
	byCode := map[string]designField{}
	for _, f := range current {
		byCode[f.Code] = f
	}
	for _, f := range incoming {
		name := table + "." + f.Code
		other, ok := byCode[f.Code]
		if !ok {
			return myerrors.NewValidationError("目标字段不存在、不可见或编码重复：" + name)
		}
		if !reflect.DeepEqual(f, other) {
			return myerrors.NewValidationError("字段类型、显示场景、字典或关联不一致：" + name)
		}
		delete(byCode, f.Code)
	}
	for _, f := range current {
		if _, ok := byCode[f.Code]; ok {
			return myerrors.NewValidationError("配置包缺少目标字段：" + table + "." + f.Code)
		}
	}
	if !reflect.DeepEqual(current, incoming) {
		return myerrors.NewValidationError("配置包字段清单顺序无效：" + table)
	}
	return nil
}

func (d *designContext) check(pkg DesignPackage) error {
	local := d.packageData
	if local.Table != pkg.Table {
		return myerrors.NewValidationError("配置包与目标表编码不一致：" + pkg.Table + " / " + local.Table)
	}
	if local.Format != pkg.Format || (pkg.Format == designFormat && len(pkg.Menus) != 0) {
		return myerrors.NewValidationError("配置包版本与迁移范围不符")
	}
	if err := compareFields(local.Table, local.Fields, pkg.Fields); err != nil {
		return err
	}
	if len(local.Relations) != len(pkg.Relations) {
		return myerrors.NewValidationError("明细关联数量不匹配，请先配置目标表的单据页签")
	}
	for i, rel := range pkg.Relations {
		target := local.Relations[i]
		if err := compareFields(rel.Table, target.Fields, rel.Fields); err != nil {
			return err
		}
		target.Fields, rel.Fields = nil, nil
		if !reflect.DeepEqual(rel, target) {
			return myerrors.NewValidationError("子表、关联键、页签名或合计字段不一致：" + rel.Table)
		}
	}
	if len(pkg.Widths) != len(local.Widths) {
		return myerrors.NewValidationError("主表字段占宽配置不完整")
	}
	for code, w := range pkg.Widths {
		if _, ok := local.Widths[code]; !ok || w.Form > 2 || w.Detail > 4 || w.Detail == 3 {
			return myerrors.NewValidationError("主表字段占宽无效：" + code)
		}
	}
	return nil
}

func designChanges(a, b DesignPackage) []string {
	changes := []string{}
	add := func(key string, old, next any) {
		if !reflect.DeepEqual(old, next) {
			changes = append(changes, key)
		}
	}
	add("widths", a.Widths, b.Widths)
	var x, y model.FormLayout
	if a.Layout != nil {
		x = *a.Layout
	}
	if b.Layout != nil {
		y = *b.Layout
	}
	add("list", x.ListView, y.ListView)
	add("form", []any{x.Columns, x.Sections}, []any{y.Columns, y.Sections})
	add("tabs", x.Tabs, y.Tabs)
	add("rules", x.Rules, y.Rules)
	add("flow", x.Flow, y.Flow)
	add("numbering", x.Numbering, y.Numbering)
	return changes
}

func (s *SysTableService) ImportDesign(ctx context.Context, id int, transfer request.DesignTransfer) (DesignReview, error) {
	var review DesignReview
	if transfer.Mode != "check" && transfer.Mode != "apply" {
		return review, myerrors.ErrParamInvalid
	}
	pkg, err := parseDesign(transfer.Package)
	if err != nil {
		return review, err
	}
	var plan modulePlan
	err = RunInTransaction(ctx, s.sysTableRepo.DBWithContext(ctx), func(tx *gorm.DB) error {
		d, err := readDesign(tx, id, transfer.Mode == "apply", transfer.Scope)
		if err != nil {
			return err
		}
		review.Backup = d.packageData
		backup, err := json.Marshal(review.Backup)
		if err != nil {
			return err
		}
		if len(backup) > designSizeLimit {
			return myerrors.NewValidationError("目标备份超过 2 MiB，无法安全恢复")
		}
		if transfer.Scope == "module" {
			if err = d.prepareModule(pkg, &plan); err != nil {
				return err
			}
		}
		if err = d.check(pkg); err != nil {
			return err
		}
		layout, err := d.translate(pkg.Layout, false)
		if err != nil {
			return err
		}
		if err = d.validate(layout); err != nil {
			return err
		}
		if err = validateHandlerReferences(tx, layout); err != nil {
			return err
		}
		review.Changes = append(plan.areas, designChanges(review.Backup, pkg)...)
		review.Labels = map[string]string{}
		addLabels := func(table metadata.TableMetadata, fields []designField) {
			names := make(map[string]string, len(table.Fields))
			for _, field := range table.Fields {
				names[field.Code] = field.DisplayName
			}
			for _, field := range fields {
				review.Labels[table.Code+"."+field.Code] = names[field.Code]
			}
		}
		addLabels(d.master, pkg.Fields)
		for _, table := range d.children {
			for _, rel := range pkg.Relations {
				if rel.Table == table.Code {
					addLabels(table, rel.Fields)
				}
			}
		}
		incoming, err := json.Marshal(pkg)
		if err != nil {
			return err
		}
		review.Revision = fmt.Sprintf("%x", sha256.Sum256(append(backup, incoming...)))
		if transfer.Mode == "check" {
			return nil
		}
		if transfer.Revision != review.Revision {
			return myerrors.NewValidationError("目标配置或配置包已发生变化，请重新预检")
		}
		if len(review.Changes) == 0 {
			return nil
		}
		ids := []int{id}
		for child := range plan.refresh {
			if child != id {
				ids = append(ids, child)
			}
		}
		return s.trackDesign(tx, ids, "import", 0, func() error {
			var value any
			if layout != nil {
				encoded, err := json.Marshal(layout)
				if err != nil {
					return err
				}
				value = string(encoded)
			}
			if err = s.sysTableRepo.Update(tx, map[string]any{"form_layout": value}, id); err != nil {
				return err
			}
			for i, f := range pkg.Fields {
				w, ok := pkg.Widths[f.Code]
				if !ok || w == review.Backup.Widths[f.Code] {
					continue
				}
				if err = s.sysTableFieldRepo.Update(tx, map[string]any{"form_span": w.Form, "detail_span": w.Detail}, d.fieldIDs[i]); err != nil {
					return err
				}
			}
			if err := plan.apply(tx); err != nil {
				return err
			}
			review.Applied = true
			return nil
		})
	})
	if err != nil {
		return DesignReview{}, err
	}
	if review.Applied {
		s.RefreshCache(id)
		for childID := range plan.refresh {
			if childID != id {
				s.RefreshCache(childID)
			}
		}
	}
	return review, nil
}
