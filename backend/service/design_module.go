package service

import (
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/model"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
)

type fieldDisplay struct {
	Name          string `json:"name"`
	Sequence      uint8  `json:"sequence"`
	InheritDetail bool   `json:"inherit_detail"`
}

type designMenu struct {
	Name     string         `json:"name"`
	Title    string         `json:"title"`
	Sequence uint8          `json:"sequence"`
	Icon     *string        `json:"icon"`
	Buttons  []designButton `json:"buttons"`
}

type designButton struct {
	Code     string                        `json:"code"`
	Action   string                        `json:"action"`
	Name     string                        `json:"name"`
	Sequence uint8                         `json:"sequence"`
	Icon     string                        `json:"icon"`
	Color    string                        `json:"color"`
	Mode     enum.SysMenuButtonDisplayMode `json:"display_mode"`
}

// Only standalone low-code pages and their UI buttons participate. API-only
// permissions, hooks, paths, roles and parent directories are never copied.
func (d *designContext) loadMenus(tx *gorm.DB, lock func(*gorm.DB) *gorm.DB) error {
	err := tx.Where("page_type = ? AND table_code = ?", enum.MenuPageTypeLowCode, d.master.Code).
		Preload("MenuButtons", func(q *gorm.DB) *gorm.DB {
			return lock(q).Where("is_button = ?", true).Order("id")
		}).Order("id").Find(&d.menus).Error
	if err != nil {
		return err
	}
	slices.SortFunc(d.menus, func(a, b model.SysMenu) int { return strings.Compare(a.Name, b.Name) })
	for i, menu := range d.menus {
		if menu.Name == "" || (i > 0 && menu.Name == d.menus[i-1].Name) {
			return myerrors.NewValidationError("低代码菜单路由名为空或重复：" + menu.Name)
		}
		entry := designMenu{Name: menu.Name, Title: menu.Title, Icon: menu.Icon, Sequence: menu.Sequence, Buttons: []designButton{}}
		slices.SortFunc(menu.MenuButtons, func(a, b model.SysMenuButton) int { return strings.Compare(a.Code, b.Code) })
		for j, b := range menu.MenuButtons {
			if b.Code == "" || (j > 0 && b.Code == menu.MenuButtons[j-1].Code) {
				return myerrors.NewValidationError("页面按钮编码为空或重复：" + b.Code)
			}
			entry.Buttons = append(entry.Buttons, designButton{Code: b.Code, Action: b.EventAction, Name: b.Name, Icon: b.Icon, Color: b.Color, Mode: b.DisplayMode, Sequence: b.Sequence})
		}
		d.packageData.Menus = append(d.packageData.Menus, entry)
	}
	return nil
}

type moduleUpdate struct {
	model  any
	id     int
	values map[string]any
}

type modulePlan struct {
	seen    map[int]designField
	areas   []string
	updates []moduleUpdate
	refresh map[int]bool
}

func (plan *modulePlan) add(area string, record any, id int, values map[string]any) {
	if !slices.Contains(plan.areas, area) {
		plan.areas = append(plan.areas, area)
	}
	plan.updates = append(plan.updates, moduleUpdate{record, id, values})
}

func (plan *modulePlan) apply(tx *gorm.DB) error {
	for _, op := range plan.updates {
		result := tx.Model(op.model).Where("id = ?", op.id).Updates(op.values)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return myerrors.NewValidationError("目标配置已变化，请重新预检")
		}
	}
	return nil
}

func validLabel(value string, max int) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= max && !strings.ContainsAny(value, "\x00\r\n")
}

// Only modify in-memory field definitions here. Re-projecting the table lets
// the existing manifest, layout and rule validators see the proposed scenes.
func (d *designContext) prepareFields(plan *modulePlan, tableID int, before, after []designField) error {
	table := d.tables[tableID]
	if len(before) != len(after) {
		return myerrors.NewValidationError("字段数量不一致：" + table.TableCode)
	}
	raw := make(map[string]*model.SysTableField, len(table.TableFields))
	for i := range table.TableFields {
		field := &table.TableFields[i]
		raw[field.FieldCode] = field
	}
	for i, old := range before {
		next := after[i]
		name := table.TableCode + "." + old.Code
		if next.Code != old.Code {
			return myerrors.NewValidationError("字段编码或顺序不一致：" + name)
		}
		if old.Display == nil {
			continue
		}
		field := raw[old.Code]
		if other, ok := plan.seen[field.Id]; ok {
			if !reflect.DeepEqual(other, next) {
				return myerrors.NewValidationError("同一字段配置冲突：" + name)
			}
			continue
		}
		plan.seen[field.Id] = next
		if reflect.DeepEqual(old, next) {
			continue
		}
		// A backup must be a valid import in the opposite direction too.
		if next.Display == nil || !validLabel(next.Display.Name, 128) || !validLabel(old.Display.Name, 128) {
			return myerrors.NewValidationError("字段显示名称无效：" + name)
		}
		original := *field
		if err := validateMetadataFieldDefinition(&original, int(original.Sequence)); err != nil {
			return myerrors.NewValidationError("目标字段无法还原，请先检查字段配置：" + name)
		}
		field.FieldName, field.Sequence = next.Display.Name, next.Display.Sequence
		field.IsListShow = next.List
		field.IsInsertShow, field.IsInsertReadonly = next.Insert != "hidden", next.Insert == "readonly"
		field.IsUpdateShow, field.IsUpdateReadonly = next.Update != "hidden", next.Update == "readonly"
		field.DetailVisible = &next.Detail
		if next.Display.InheritDetail {
			field.DetailVisible = nil
		}
		candidate := *field
		if err := validateMetadataFieldDefinition(&candidate, int(field.Sequence)); err != nil {
			return err
		}
		plan.refresh[tableID] = true
		plan.add("fields", &model.SysTableField{}, field.Id, map[string]any{
			"field_name": field.FieldName, "sequence": field.Sequence, "is_list_show": field.IsListShow,
			"is_insert_show": field.IsInsertShow, "is_insert_readonly": field.IsInsertReadonly,
			"is_update_show": field.IsUpdateShow, "is_update_readonly": field.IsUpdateReadonly,
			"detail_visible": field.DetailVisible,
		})
	}
	return nil
}

func (d *designContext) prepareModule(pkg DesignPackage, plan *modulePlan) error {
	local := &d.packageData
	if pkg.Format != moduleFormat || pkg.Table != local.Table {
		return myerrors.NewValidationError("业务模块包版本或目标表编码不匹配")
	}
	if len(pkg.Relations) != len(local.Relations) {
		return myerrors.NewValidationError("请先在目标表配置对应的一对多单据页签")
	}
	plan.refresh = map[int]bool{}
	plan.seen = map[int]designField{}
	if err := d.prepareFields(plan, d.master.ID, local.Fields, pkg.Fields); err != nil {
		return err
	}
	d.master = metadata.ProjectTable(d.tables[d.master.ID])
	var err error
	local.Fields, _, err = d.designFields(d.master, "")
	if err != nil {
		return err
	}
	links := make(map[int]*metadata.RelationMetadata, len(d.master.Relations))
	for j := range d.master.Relations {
		link := &d.master.Relations[j]
		links[link.ID] = link
	}
	// Detach the manifest from the backup before updating the proposed values.
	local.Relations = slices.Clone(local.Relations)
	for i, next := range pkg.Relations {
		old := &local.Relations[i]
		if old.Table != next.Table || old.Foreign != next.Foreign || old.Reference != next.Reference {
			return myerrors.NewValidationError("明细关系或关联键不一致：" + old.Table)
		}
		link := links[d.relationIDs[i]]
		childID := link.RelatedTableID
		if err := d.prepareFields(plan, childID, old.Fields, next.Fields); err != nil {
			return err
		}
		d.children[childID] = metadata.ProjectTable(d.tables[childID])
		old.Fields, _, err = d.designFields(d.children[childID], old.Foreign)
		if err != nil {
			return err
		}
		if old.Tab == next.Tab && old.Quantity == next.Quantity && old.Price == next.Price && old.Amount == next.Amount {
			continue
		}
		for _, rel := range []designRelation{*old, next} {
			if !validLabel(rel.Tab, 128) {
				return myerrors.NewValidationError("明细页签名称无效：" + rel.Table)
			}
			if err := validateRelationFields(d.tables[d.master.ID], d.tables[childID], link.ReferenceKey, link.ForeignKey, link.RelationType, rel.Tab, rel.Quantity, rel.Price, rel.Amount); err != nil {
				return err
			}
		}
		link.DocumentTab, link.QuantityField, link.PriceField, link.AmountField = next.Tab, next.Quantity, next.Price, next.Amount
		old.Tab, old.Quantity, old.Price, old.Amount = next.Tab, next.Quantity, next.Price, next.Amount
		plan.add("relations", &model.SysTableRelation{}, link.ID, map[string]any{
			"document_tab": next.Tab, "quantity_field": next.Quantity, "price_field": next.Price, "amount_field": next.Amount,
		})
	}
	return d.prepareMenus(pkg.Menus, plan)
}

// Only local icon and palette names are portable, never URLs or inline SVG.
var moduleVisualToken = regexp.MustCompile("^[a-zA-Z0-9_ -]{0,32}$")

func (m designMenu) validDisplay() bool {
	return validLabel(m.Title, 64) && (m.Icon == nil || moduleVisualToken.MatchString(*m.Icon))
}

func (b designButton) validDisplay() bool {
	mode, ok := enum.NormalizeSysMenuButtonDisplayMode(string(b.Mode))
	return ok && mode == b.Mode && validLabel(b.Name, 128) && moduleVisualToken.MatchString(b.Icon) && moduleVisualToken.MatchString(b.Color)
}

func (d *designContext) prepareMenus(menus []designMenu, plan *modulePlan) error {
	if len(d.menus) != len(menus) {
		return myerrors.NewValidationError("低代码菜单数量不一致，请检查目标表的发布菜单")
	}
	for i, page := range menus {
		current := d.menus[i]
		if current.Name != page.Name || len(current.MenuButtons) != len(page.Buttons) {
			return myerrors.NewValidationError("目标菜单或页面按钮不匹配：" + current.Name)
		}
		if page.Title != current.Title || page.Sequence != current.Sequence || !reflect.DeepEqual(page.Icon, current.Icon) {
			if !page.validDisplay() || !d.packageData.Menus[i].validDisplay() {
				return myerrors.NewValidationError("菜单标题或图标无效：" + page.Name)
			}
			plan.add("menus", &model.SysMenu{}, current.Id, map[string]any{"title": page.Title, "sequence": page.Sequence, "icon": page.Icon})
		}
		for j, b := range page.Buttons {
			old := current.MenuButtons[j]
			if b.Code != old.Code || b.Action != old.EventAction {
				return myerrors.NewValidationError("按钮编码或动作不一致：" + old.Code)
			}
			if b == d.packageData.Menus[i].Buttons[j] {
				continue
			}
			if !b.validDisplay() || !d.packageData.Menus[i].Buttons[j].validDisplay() {
				return myerrors.NewValidationError("按钮名称、图标、颜色或展示方式无效：" + b.Code)
			}
			plan.add("buttons", &model.SysMenuButton{}, old.Id, map[string]any{"name": b.Name, "sequence": b.Sequence, "icon": b.Icon, "color": b.Color, "display_mode": b.Mode})
		}
	}
	return nil
}
