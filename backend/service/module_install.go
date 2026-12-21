package service

import (
	"backend/dto/request"
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/model"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type InstallReview struct {
	Repair       bool     `json:"repair"`
	Table        string   `json:"table_code"`
	Tables       []string `json:"tables"`
	Fields       []string `json:"fields"`
	Relations    []string `json:"relations"`
	Menu         string   `json:"menu"`
	DetailMenus  []string `json:"detail_menus"`
	LookupMenus  []string `json:"lookup_menus"`
	DetailFolder string   `json:"detail_folder"`
	Buttons      int      `json:"buttons"`
	Design       bool     `json:"design"`
	Revision     string   `json:"revision"`
	Applied      bool     `json:"applied"`
}

type installPlan struct {
	previous  *model.FormLayout
	review    InstallReview
	tables    map[string]*model.SysTable
	newTables map[string]bool
	columns   map[string][]model.SysTableField
	relations []model.SysTableRelation
	folder    *model.SysMenu
	pages     []installPage
}

type installPage struct {
	Menu    model.SysMenu
	Buttons []model.SysMenuButton
	Detail  bool
}

func (s *SysTableService) installID() (int, error) {
	id, err := s.sf.GenerateUniqueID()
	return int(id), err
}

// Validate the dependency closure before querying any target identifiers.
func (m ModuleManifest) validate() error {
	if m.Format != installFormat || m.Design.Format != moduleFormat || len(m.Tables) == 0 || len(m.Tables) > 32 || len(m.Design.Menus) > 1 {
		return myerrors.NewValidationError("请选择有效的单菜单初始化包（最多 32 张表）")
	}
	specs := map[string]installTable{}
	for _, t := range m.Tables {
		_, mode := enum.NormalizeSysMasterDetailMode(string(t.Mode))
		_, form := enum.NormalizeSysFormOpenMode(string(t.Form))
		_, detail := enum.NormalizeSysDetailOpenMode(string(t.Detail))
		if !installableCode(t.Code) || specs[t.Code].Code != "" || !validLabel(t.Name, 128) || !mode || !form || !detail || len(t.Fields) > 255 {
			return myerrors.NewValidationError("表编码重复、受保护或配置无效：" + t.Code)
		}
		specs[t.Code] = t
	}
	queue := []string{m.Design.Table}
	for _, r := range m.Design.Relations {
		if r.Table == m.Design.Table || !validLabel(r.Tab, 128) || r.Reference != "id" {
			return myerrors.NewValidationError("初始化仅支持以 id 关联的明细页签")
		}
		queue = append(queue, r.Table)
	}
	seen := map[string]bool{}
	for len(queue) > 0 {
		code := queue[0]
		queue = queue[1:]
		if seen[code] {
			continue
		}
		spec, ok := specs[code]
		if !ok {
			return myerrors.NewValidationError("初始化包缺少依赖表：" + code)
		}
		seen[code] = true
		for _, f := range spec.Fields {
			if f.Link != nil && f.Link.Enabled {
				queue = append(queue, f.Link.TableCode)
			}
		}
	}
	if len(seen) != len(specs) {
		return myerrors.NewValidationError("初始化包包含无关表")
	}
	return nil
}

func installLock(tx *gorm.DB, apply bool) *gorm.DB {
	if apply {
		return tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return tx
}

func (s *SysTableService) planTable(tx *gorm.DB, plan *installPlan, spec installTable, apply bool) error {
	code := spec.Code
	table := &model.SysTable{}
	lock := func(db *gorm.DB) *gorm.DB { return installLock(db, apply) }
	err := lock(tx).Preload("TableFields", lock).Preload("TableRelations", lock).Where("table_code = ?", code).First(table).Error
	fresh := errors.Is(err, gorm.ErrRecordNotFound)
	if err != nil && !fresh {
		return err
	}
	physical := s.sysTableRepo.HasPhysicalTable(tx, code)
	if (fresh && physical) || (!fresh && (!physical || !table.State || table.TableType != enum.System || table.SQL != "")) {
		return myerrors.NewValidationError("目标表登记与物理结构不一致，或不是启用的业务表：" + code)
	}
	base := newBaseTableFields(table.Id)
	existing := map[string]gorm.ColumnType{}
	if fresh {
		id, e := s.installID()
		if e != nil {
			return e
		}
		*table = model.SysTable{Basic: model.Basic{Id: id, State: true}, TableName: spec.Name, TableCode: code, TableType: enum.System, MasterDetailMode: spec.Mode, FormOpenMode: spec.Form, DetailOpenMode: spec.Detail}
		for i := range base {
			base[i].Id, err = s.installID()
			if err != nil {
				return err
			}
			base[i].TableId = id
			base[i].State = true
		}
		table.TableFields = base
		plan.review.Tables = append(plan.review.Tables, code)
		plan.newTables[code] = true
	} else {
		columns, e := tx.Migrator().ColumnTypes(tx.NamingStrategy.TableName(code))
		if e != nil {
			return e
		}
		for _, col := range columns {
			existing[col.Name()] = col
		}
		fields := tableFieldByCode(table.TableFields)
		for _, b := range base {
			if existing[b.FieldCode] == nil || !fields[b.FieldCode].State || b.IsPrimaryKey != fields[b.FieldCode].IsPrimaryKey {
				return myerrors.NewValidationError("请先修复目标表基础列：" + code + "." + b.FieldCode)
			}
		}
	}
	known := tableFieldByCode(table.TableFields)
	seen := map[string]bool{}
	for _, item := range spec.Fields {
		name := code + "." + item.Code
		if seen[item.Code] {
			return myerrors.NewValidationError("字段重复：" + name)
		}
		seen[item.Code] = true
		f, e := item.definition()
		if e != nil {
			return e
		}
		if item.Code == "state" && fresh {
			for j, b := range table.TableFields {
				if b.FieldCode == "state" {
					f.Basic, f.TableId = b.Basic, b.TableId
					table.TableFields[j] = f
				}
			}
			continue
		}
		if old, ok := known[item.Code]; ok {
			col := existing[item.Code]
			if col == nil || !old.State || old.FieldType != f.FieldType || old.InputType != f.InputType || old.IsNull != f.IsNull ||
				old.IsPrimaryKey || !reflect.DeepEqual(old.DictCode, f.DictCode) || !compatibleColumn(tx, col, f) {
				return myerrors.NewValidationError("目标字段结构或控件冲突：" + name)
			}
			continue
		}
		if existing[item.Code] != nil {
			return myerrors.NewValidationError("物理列尚未登记，请先同步字段：" + name)
		}
		if !fresh && !f.IsNull && (f.DefaultValue == nil || strings.TrimSpace(*f.DefaultValue) == "") {
			var count int64
			if err := tx.Table(tx.NamingStrategy.TableName(code)).Limit(1).Select("1").Scan(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return myerrors.NewValidationError("已有数据，不能直接新增无默认值的必填列：" + name)
			}
		}
		f.Id, err = s.installID()
		if err != nil {
			return err
		}
		f.TableId = table.Id
		table.TableFields = append(table.TableFields, f)
		plan.columns[code] = append(plan.columns[code], f)
		plan.review.Fields = append(plan.review.Fields, name)
	}
	if !seen["state"] {
		return myerrors.NewValidationError("初始化包缺少基础状态字段：" + code)
	}
	plan.tables[code] = table
	return nil
}

func compatibleColumn(tx *gorm.DB, col gorm.ColumnType, f model.SysTableField) bool {
	if tx.Dialector.Name() != "postgres" {
		return true
	}
	storage, _ := metadata.DescribeStorage(f.FieldType)
	typ := strings.ToLower(col.DatabaseTypeName())
	if alias := map[string]string{"int8": "bigint", "int4": "integer", "int2": "smallint", "bool": "boolean", "character varying": "varchar", "timestamp with time zone": "timestamptz"}[typ]; alias != "" {
		typ = alias
	}
	if typ != storage.SQLType {
		return false
	}
	if nullable, ok := col.Nullable(); ok && nullable != f.IsNull {
		return false
	}
	if f.FieldType == enum.VarcharFieldType {
		if n, ok := col.Length(); ok && int(n) != f.FieldLength {
			return false
		}
	}
	if f.FieldType == enum.DecimalFieldType {
		if p, s, ok := col.DecimalSize(); ok && (int(p) != f.NumericPrecision || int(s) != f.NumericScale) {
			return false
		}
	}
	return true
}

func (p *installPlan) validateDependencies(tx *gorm.DB) error {
	dicts := map[string]bool{}
	for code, columns := range p.columns {
		for _, f := range columns {
			if f.DictCode != nil && *f.DictCode != "" && !dicts[*f.DictCode] {
				var n int64
				if err := tx.Model(&model.SysDict{}).Where("dict_code = ? AND state = ?", *f.DictCode, true).Count(&n).Error; err != nil {
					return err
				}
				if n != 1 {
					return myerrors.NewValidationError("请先在目标环境配置字典：" + *f.DictCode)
				}
				dicts[*f.DictCode] = true
			}
			if f.LinkageConfig == nil {
				continue
			}
			_, err := normalizeTableFieldLinkageConfig(*f.LinkageConfig, *p.tables[code], f.FieldCode, func(cfg tableFieldLinkageConfig) (model.SysTable, error) {
				t := p.tables[cfg.TableCode]
				if t == nil {
					return model.SysTable{}, myerrors.ErrTableNotFound
				}
				key := tableFieldByCode(t.TableFields)[cfg.ValueKey]
				if !metadata.StorageTypesCompatible(f.FieldType, key.FieldType) {
					return model.SysTable{}, myerrors.NewValidationError("联动字段类型不兼容：" + f.FieldCode)
				}
				return *t, nil
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *SysTableService) planDocument(plan *installPlan, pkg DesignPackage) error {
	root := plan.tables[pkg.Table]
	// Translate package ordinals only through the named fields in this module.
	fieldIDs := func(t *model.SysTable, manifest []designField, foreign string) ([]int, error) {
		fields := tableFieldByCode(t.TableFields)
		var ids []int
		seen := map[string]bool{}
		for _, f := range manifest {
			column := fields[f.Code]
			if seen[f.Code] || !column.State || column.FieldType != f.Type || column.InputType != f.Input || f.Code == foreign {
				return nil, myerrors.NewValidationError("字段清单不匹配：" + t.TableCode + "." + f.Code)
			}
			seen[f.Code] = true
			ids = append(ids, column.Id)
		}
		return ids, nil
	}
	d := designContext{children: map[int]metadata.TableMetadata{}}
	var err error
	d.fieldIDs, err = fieldIDs(root, pkg.Fields, "")
	if err != nil {
		return err
	}
	seen := map[int]bool{}
	for _, r := range pkg.Relations {
		child := plan.tables[r.Table]
		ids, e := fieldIDs(child, r.Fields, r.Foreign)
		if e != nil {
			return e
		}
		if e = validateRelationFields(*root, *child, r.Reference, r.Foreign, enum.OneToMany, r.Tab, r.Quantity, r.Price, r.Amount); e != nil {
			return e
		}
		var id int
		for _, old := range root.TableRelations {
			if old.RelatedTableId != child.Id || old.ForeignKey != r.Foreign {
				continue
			}
			if id != 0 || !old.State || old.RelationType != enum.OneToMany || old.ReferenceKey != r.Reference || old.DocumentTab == "" {
				return myerrors.NewValidationError("已有关系与单据页签冲突：" + r.Table)
			}
			id = old.Id
		}
		if id == 0 {
			id, err = s.installID()
			if err != nil {
				return err
			}
			link := model.SysTableRelation{Basic: model.Basic{Id: id, State: true}, TableId: root.Id, RelatedTableId: child.Id, ReferenceKey: r.Reference, ForeignKey: r.Foreign, RelationType: enum.OneToMany, DocumentTab: r.Tab, QuantityField: r.Quantity, PriceField: r.Price, AmountField: r.Amount}
			root.TableRelations = append(root.TableRelations, link)
			plan.relations = append(plan.relations, link)
			plan.review.Relations = append(plan.review.Relations, r.Tab+" · "+r.Table+"."+r.Foreign)
		}
		if seen[id] {
			return myerrors.NewValidationError("重复的单据页签：" + r.Table)
		}
		seen[id] = true
		d.children[child.Id] = metadata.ProjectTable(*child)
		d.relationIDs = append(d.relationIDs, id)
		d.childIDs = append(d.childIDs, ids)
	}
	d.master = metadata.ProjectTable(*root)
	plan.previous = root.FormLayout
	if !plan.newTables[pkg.Table] && d.validate(root.FormLayout) == nil {
		return nil
	}
	candidate, err := d.translate(pkg.Layout, false)
	if err != nil {
		return err
	}
	if err = d.validate(candidate); err != nil {
		return err
	}
	if plan.newTables[pkg.Table] {
		plan.review.Design = candidate != nil
	} else {
		if !plan.canRebind(root.FormLayout, candidate) {
			return myerrors.NewValidationError("现有设计含失效引用且与初始化包不同，请手动修复后重试")
		}
		plan.review.Repair = true
	}
	root.FormLayout = candidate
	return nil
}

func layoutRefs(layout *model.FormLayout) []*int {
	var refs []*int
	if flow := layout.Flow; flow != nil {
		refs = append(refs, &flow.FieldID)
		for i := range flow.Actions {
			a := &flow.Actions[i]
			refs = append(refs, &a.RequireID)
			if a.Reminder != nil {
				refs = append(refs, &a.Reminder.FieldID)
			}
		}
	}
	if n := layout.Numbering; n != nil && n.FieldID != 0 {
		refs = append(refs, &n.FieldID)
	}
	for _, s := range layout.Sections {
		for j := range s.FieldIDs {
			refs = append(refs, &s.FieldIDs[j])
		}
	}
	for i := range layout.Tabs {
		t := &layout.Tabs[i]
		refs = append(refs, &t.RelationID)
		for j := range t.FieldIDs {
			refs = append(refs, &t.FieldIDs[j])
		}
	}
	for i := range layout.Rules {
		r := &layout.Rules[i]
		refs = append(refs, &r.SourceID, &r.RelationID, &r.FieldID, &r.LeftID, &r.RightID)
	}
	return refs
}

// Never overwrite a customized design. Only a one-to-one replacement of
// dangling references by newly created IDs may differ from the saved layout.
func (p *installPlan) canRebind(old, next *model.FormLayout) bool {
	if old == nil || next == nil {
		return false
	}
	known, created := map[int]bool{}, map[int]bool{}
	for _, t := range p.tables {
		for _, f := range t.TableFields {
			known[f.Id] = true
		}
		for _, r := range t.TableRelations {
			known[r.Id] = true
		}
	}
	for _, cols := range p.columns {
		for _, f := range cols {
			created[f.Id] = true
		}
	}
	for _, r := range p.relations {
		created[r.Id] = true
	}
	data, err := json.Marshal(old)
	var patched model.FormLayout
	if err != nil || json.Unmarshal(data, &patched) != nil {
		return false
	}
	before, after := layoutRefs(&patched), layoutRefs(next)
	if len(before) != len(after) {
		return false
	}
	forward, reverse := map[int]int{}, map[int]int{}
	for i, ref := range before {
		a, b := *ref, *after[i]
		if a == b {
			continue
		}
		if a <= 0 || known[a] || !created[b] || (forward[a] != 0 && forward[a] != b) || (reverse[b] != 0 && reverse[b] != a) {
			return false
		}
		forward[a], reverse[b] = b, a
		*ref = b
	}
	return len(forward) > 0 && reflect.DeepEqual(&patched, next)
}

func (s *SysTableService) InstallModule(ctx context.Context, pub *LowCodePublicationService, req request.ModuleInstall) (InstallReview, error) {
	var pkg ModuleManifest
	if err := decodeDesignPackage(req.Package, &pkg); err != nil {
		return InstallReview{}, err
	}
	if err := pkg.validate(); err != nil {
		return InstallReview{}, err
	}
	apply := req.Mode == "apply"
	if !apply && req.Mode != "check" || req.ParentID < 0 {
		return InstallReview{}, myerrors.ErrParamInvalid
	}
	p := &installPlan{tables: map[string]*model.SysTable{}, newTables: map[string]bool{}, columns: map[string][]model.SysTableField{}}
	p.review.Table = pkg.Design.Table
	err := RunInTransaction(ctx, s.sysTableRepo.DBWithContext(ctx), func(tx *gorm.DB) error {
		slices.SortFunc(pkg.Tables, func(a, b installTable) int { return strings.Compare(a.Code, b.Code) })
		for _, spec := range pkg.Tables {
			if err := s.planTable(tx, p, spec, apply); err != nil {
				return err
			}
		}
		if err := p.validateDependencies(tx); err != nil {
			return err
		}
		if err := s.planDocument(p, pkg.Design); err != nil {
			return err
		}
		if req.Dependencies && len(pkg.Design.Menus) == 0 {
			return myerrors.NewValidationError("请先发布主菜单，再导出带菜单的初始化包")
		}
		if len(pkg.Design.Menus) > 0 {
			if err := pub.planInstallMenu(tx, p, p.review.Table, &pkg.Design.Menus[0], false, req.ParentID, apply); err != nil {
				return err
			}
		}
		if req.Dependencies {
			details := map[string]bool{}
			for _, rel := range pkg.Design.Relations {
				details[rel.Table] = true
			}
			for _, spec := range pkg.Tables {
				if spec.Code == p.review.Table {
					continue
				}
				if err := pub.planInstallMenu(tx, p, spec.Code, nil, details[spec.Code], req.ParentID, apply); err != nil {
					return err
				}
			}
		}
		// The revision covers the package, destination and additive plan;
		// freshly allocated IDs intentionally differ between check and apply.
		data, err := json.Marshal([]any{pkg, req.ParentID, req.Dependencies, p.review, p.folder, p.pages, p.previous})
		if err != nil {
			return err
		}
		p.review.Revision = fmt.Sprintf("%x", sha256.Sum256(data))
		if !apply {
			return nil
		}
		if req.Revision != p.review.Revision {
			return myerrors.NewValidationError("初始化范围发生变化，请重新预检")
		}
		if len(p.newTables)+len(p.columns)+len(p.relations)+len(p.pages) == 0 {
			return nil
		}
		ids := []int{p.tables[p.review.Table].Id}
		for code, t := range p.tables {
			if code != p.review.Table && len(p.columns[code]) > 0 {
				ids = append(ids, t.Id)
			}
		}
		if err := s.trackDesign(tx, ids, "install", 0, func() error { return s.applyInstallation(tx, p) }); err != nil {
			return err
		}
		if p.newTables[p.review.Table] {
			state, err := currentDesign(tx, ids[0], false)
			if err != nil {
				return err
			}
			if err = s.appendVersion(tx, ids[0], state, "install", "", 0); err != nil {
				return err
			}
		}
		p.review.Applied = true
		return nil
	})
	if err != nil {
		return InstallReview{}, err
	}
	if p.review.Applied {
		for _, t := range p.tables {
			s.RefreshCache(t.Id)
		}
	}
	return p.review, nil
}

// Never use a package as a source of API permissions, routes or hook code.
// A new page uses local templates, with only its visual settings overlaid.
func (pub *LowCodePublicationService) planInstallMenu(tx *gorm.DB, p *installPlan, code string, page *designMenu, detail bool, parentID int, apply bool) error {
	root := p.tables[code]
	if page != nil && (page.Name != lowCodeMenuName(code) || !page.validDisplay()) {
		return myerrors.NewValidationError("只支持平台标准低代码菜单：" + page.Name)
	}
	if err := pub.ensureTableCanPublishLowCode(tx, *root); err != nil {
		return err
	}
	menu := newLowCodePage(*root, parentID, 0)
	var bound []model.SysMenu
	if err := installLock(tx, apply).Where("name = ? OR path = ? OR (page_type = ? AND table_code = ?)", menu.Name, menu.Path, menu.PageType, root.TableCode).Find(&bound).Error; err != nil {
		return err
	}
	if len(bound) > 0 {
		current := bound[0]
		// Existing deployments may use a local URL. Never rewrite it on setup.
		if len(bound) != 1 || !current.State || current.IsHidden || (page != nil && current.Name != menu.Name) || current.PageType != menu.PageType || current.TableCode != code {
			return myerrors.NewValidationError("目标菜单路径或绑定冲突：" + menu.Name)
		}
		return nil
	}
	var parent model.SysMenu
	q := installLock(tx, apply)
	if parentID == 0 {
		q = q.Where("name = ?", "develop")
	} else {
		q = q.Where("id = ?", parentID)
	}
	if err := q.First(&parent).Error; err != nil || !isLowCodePublishParentMenu(parent) {
		return myerrors.NewValidationError("请选择有效的目标菜单目录")
	}
	templates, err := pub.sysMenuButtonTplRepo.FindEnabledBySceneWithDB(tx, lowCodeCrudButtonTemplateScene)
	if err != nil {
		return err
	}
	if len(templates) == 0 {
		return myerrors.NewValidationError("目标环境未初始化低代码按钮模板")
	}
	buttons := lowCodeDefaultMenuButtons(code, templates)
	menu.Pid = parent.Id
	if page != nil {
		if err := overlayInstallButtons(buttons, page.Buttons); err != nil {
			return err
		}
		menu.Title, menu.Icon, menu.Sequence = page.Title, page.Icon, page.Sequence
		p.review.Menu = parent.Title + " / " + menu.Title
		p.review.Buttons = len(page.Buttons)
	} else {
		if !validLabel(menu.Title, 64) {
			return myerrors.NewValidationError("依赖菜单标题无效：" + code)
		}
		menu.Sequence = uint8(30 + len(p.pages))
		label := menu.Title + " (" + code + ")"
		if detail {
			if err := p.planDetailFolder(tx, parent, apply); err != nil {
				return err
			}
			p.review.DetailMenus = append(p.review.DetailMenus, label)
		} else {
			p.review.LookupMenus = append(p.review.LookupMenus, parent.Title+" / "+label)
		}
	}
	p.pages = append(p.pages, installPage{Menu: menu, Buttons: buttons, Detail: detail})
	return nil
}

// Keep detail pages addressable for authorization while hiding their parent
// from navigation. Existing directories must match; never relocate a menu.
func (p *installPlan) planDetailFolder(tx *gorm.DB, parent model.SysMenu, apply bool) error {
	if p.folder != nil {
		return nil
	}
	hash := sha256.Sum256([]byte(p.review.Table))
	name := fmt.Sprintf("doc_lines_%x", hash[:8])
	var existing []model.SysMenu
	if err := installLock(tx, apply).Where("name = ? OR path = ?", name, name).Find(&existing).Error; err != nil {
		return err
	}
	if len(existing) > 0 {
		f := existing[0]
		if len(existing) != 1 || f.Name != name || f.Path != name || f.Pid != parent.Id || !f.IsHidden || !f.State || f.PageType != enum.MenuPageTypeDirectory || f.TableCode != "" {
			return myerrors.NewValidationError("明细权限目录冲突，请核对目标目录：" + name)
		}
		p.folder = &f
	} else {
		title := []rune(p.tables[p.review.Table].TableName)
		p.folder = &model.SysMenu{Basic: model.Basic{State: true}, Name: name, Path: name, Pid: parent.Id, Title: string(title[:min(56, len(title))]) + " · 明细权限", IsHidden: true, PageType: enum.MenuPageTypeDirectory, Component: "src/components/Layout/Layout.vue"}
	}
	p.review.DetailFolder = parent.Title + " / " + p.folder.Title
	return nil
}

func overlayInstallButtons(buttons []model.SysMenuButton, display []designButton) error {
	byCode := map[string]designButton{}
	for _, b := range display {
		if !b.validDisplay() || byCode[b.Code].Code != "" {
			return myerrors.NewValidationError("按钮展示配置无效：" + b.Code)
		}
		byCode[b.Code] = b
	}
	for i := range buttons {
		b := &buttons[i]
		if !b.IsButton {
			continue
		}
		visual, ok := byCode[b.Code]
		if !ok || b.EventAction != visual.Action {
			return myerrors.NewValidationError("目标按钮模板不匹配：" + b.Code)
		}
		b.Name, b.Icon, b.Color, b.DisplayMode, b.Sequence = visual.Name, visual.Icon, visual.Color, visual.Mode, visual.Sequence
		delete(byCode, b.Code)
	}
	if len(byCode) > 0 {
		return myerrors.NewValidationError("存在目标环境不支持的自定义按钮")
	}
	return nil
}

func (s *SysTableService) applyInstallation(tx *gorm.DB, p *installPlan) error {
	codes := make([]string, 0, len(p.tables))
	for code := range p.tables {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	for _, code := range codes {
		t := p.tables[code]
		fields := p.columns[code]
		if p.newTables[code] {
			record := *t
			record.TableFields, record.TableRelations = nil, nil
			if err := s.sysTableRepo.Create(tx, &record); err != nil {
				return err
			}
			if err := s.sysTableRepo.CreateTable(tx, code, s.sysTableRepo.Model(newBaseTableFields(t.Id))); err != nil {
				return err
			}
			fields = t.TableFields
		}
		for _, f := range p.columns[code] {
			if err := s.sysTableRepo.CreateTableColumn(tx, code, f.FieldCode, buildColumnSQLTypeFromField(f)); err != nil {
				return err
			}
		}
		if len(fields) == 0 {
			continue
		}
		if err := s.sysTableFieldRepo.Create(tx, &fields); err != nil {
			return err
		}
		if err := s.syncTableFieldComments(tx, code, fields); err != nil {
			return err
		}
	}
	if len(p.relations) > 0 {
		if err := s.sysTableRelationRepo.Create(tx, &p.relations); err != nil {
			return err
		}
	}
	if p.review.Repair {
		t := p.tables[p.review.Table]
		layout, err := json.Marshal(t.FormLayout)
		if err != nil {
			return err
		}
		if err = s.sysTableRepo.Update(tx, map[string]any{"form_layout": string(layout)}, t.Id); err != nil {
			return err
		}
	}
	if p.folder != nil && p.folder.Id == 0 {
		id, err := s.installID()
		if err != nil {
			return err
		}
		p.folder.Id = id
		if err := tx.Create(p.folder).Error; err != nil {
			return err
		}
	}
	for i := range p.pages {
		page := &p.pages[i]
		if page.Detail {
			page.Menu.Pid = p.folder.Id
		}
		if err := s.createInstallPage(tx, page); err != nil {
			return err
		}
	}
	return nil
}

func (s *SysTableService) createInstallPage(tx *gorm.DB, page *installPage) error {
	id, err := s.installID()
	if err != nil {
		return err
	}
	page.Menu.Id = id
	if err := tx.Create(&page.Menu).Error; err != nil {
		return err
	}
	for i := range page.Buttons {
		b := &page.Buttons[i]
		b.Id, err = s.installID()
		if err != nil {
			return err
		}
		b.MenuId = id
		apiOnly := !b.IsButton
		if err := tx.Create(b).Error; err != nil {
			return err
		}
		if apiOnly {
			if err := tx.Model(b).Update("is_button", false).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
