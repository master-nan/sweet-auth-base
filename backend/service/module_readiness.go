package service

import (
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/model"
	"context"
	"errors"
	"slices"
	"strings"

	"gorm.io/gorm"
)

// One row per entry point: never combine grants on different menus into a
// fictitious permission to save a document through a single menu.
type ModuleAccess struct {
	Table   string            `json:"table_code"`
	Name    string            `json:"table_name"`
	Kind    string            `json:"kind"`
	Menu    string            `json:"menu"`
	Status  string            `json:"status"`
	Actions map[string]string `json:"actions"`
}

type moduleGrants struct {
	menus   map[int]bool
	buttons map[[2]int]bool
}

func (s *SysMenuService) moduleGrants(userID int) (moduleGrants, error) {
	g := moduleGrants{menus: map[int]bool{}, buttons: map[[2]int]bool{}}
	ids, err := s.getUserRoleIds(userID)
	if err != nil || len(ids) == 0 {
		return g, err
	}
	menus, err := s.sysRoleMenuRepo.GetRoleMenusByRoleIds(ids)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return g, err
	}
	for _, m := range menus {
		g.menus[m.MenuId] = true
	}
	buttons, err := s.sysRoleMenuButtonRepo.FindListByFieldIn("role_id", ids)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return g, err
	}
	for _, b := range buttons {
		g.buttons[[2]int{b.MenuId, b.ButtonId}] = true
	}
	return g, nil
}

func (g moduleGrants) action(menu model.SysMenu, action string) string {
	status := "unconfigured"
	for _, b := range menu.MenuButtons {
		// Attachment APIs reuse CRUD event names. Match the actual page API.
		if strings.TrimSpace(b.EventAction) != action || validateLowCodeMenuButtonConfig(&b, menu) != nil || (action != "query" && !b.IsButton) {
			continue
		}
		if !menuButtonAllowsAction(b, menu.Id, enum.SysMenuButtonEventAction(action)) || (b.IsButton && b.IsHidden) {
			if status == "unconfigured" {
				status = "disabled"
			}
			continue
		}
		if g.buttons[[2]int{menu.Id, b.Id}] {
			return "ok"
		}
		status = "denied"
	}
	return status
}

func (g moduleGrants) check(row ModuleAccess, menu model.SysMenu, query bool) ModuleAccess {
	row.Menu = menu.Title
	switch {
	case row.Status == "unavailable":
		return row
	case menu.Id == 0:
		row.Status = "missing"
	case !menu.State || menu.IsHidden:
		row.Status = "disabled"
	case !g.menus[menu.Id]:
		row.Status = "denied"
	default:
		row.Status = "ok"
		row.Actions = map[string]string{}
		if query {
			row.Actions["query"] = g.action(menu, "query")
		}
		if row.Kind != "lookup" {
			for _, op := range []string{"detail", "create", "update", "delete"} {
				row.Actions[op] = g.action(menu, op)
			}
			if row.Kind == "detail" && row.Actions["detail"] != "ok" && row.Actions["update"] == "ok" {
				row.Actions["detail"] = "viaUpdate"
			}
		}
	}
	return row
}

// Reuse the validated document projection, not the installation export:
// custom indexes and unpublished pages must still be diagnosable.
func (s *SysTableService) ModuleReadiness(ctx context.Context, menus *SysMenuService, id, userID int) ([]ModuleAccess, error) {
	if id <= 0 || userID <= 0 {
		return nil, myerrors.ErrParamInvalid
	}
	db := s.sysTableRepo.DBWithContext(ctx)
	d, err := readDesign(db, id, false, "")
	if err != nil {
		return nil, err
	}
	g, err := menus.moduleGrants(userID)
	if err != nil {
		return nil, err
	}
	return d.checkModuleAccess(db, g)
}

func (d *designContext) checkModuleAccess(db *gorm.DB, g moduleGrants) ([]ModuleAccess, error) {
	root := d.master.Code
	tables := map[string]ModuleAccess{root: {Table: root, Name: d.master.Name, Kind: "master"}}
	query := map[string]bool{root: true}
	links := func(table metadata.TableMetadata) {
		for _, field := range table.Fields {
			if field.Relation != nil && field.Relation.TargetTableCode != "" {
				query[field.Relation.TargetTableCode] = true
			}
		}
	}
	links(d.master)
	for _, child := range d.children {
		if child.Code != root {
			tables[child.Code] = ModuleAccess{Table: child.Code, Name: child.Name, Kind: "detail"}
			links(child)
		}
	}
	// Resolve one dependency layer per batch. Cyclic lookups terminate on
	// previously visited table codes, including self-references.
	for {
		var batch []string
		for code := range query {
			if _, ok := tables[code]; !ok {
				batch = append(batch, code)
			}
		}
		if len(tables)+len(batch) > 32 {
			return nil, myerrors.NewValidationError("上线检查最多支持 32 张依赖表")
		}
		if len(batch) == 0 {
			break
		}
		var deps []model.SysTable
		if err := db.Preload("TableFields").Where("table_code IN ? AND state = ?", batch, true).Find(&deps).Error; err != nil {
			return nil, err
		}
		for _, code := range batch {
			tables[code] = ModuleAccess{Table: code, Kind: "lookup", Status: "unavailable"}
		}
		for _, dep := range deps {
			tables[dep.TableCode] = ModuleAccess{Table: dep.TableCode, Name: dep.TableName, Kind: "lookup"}
			links(metadata.ProjectTable(dep))
		}
	}
	codes := make([]string, 0, len(tables))
	for code := range tables {
		codes = append(codes, code)
	}
	slices.SortFunc(codes, func(a, b string) int {
		if a == b {
			return 0
		}
		if a == root {
			return -1
		}
		if b == root {
			return 1
		}
		if tables[a].Kind != tables[b].Kind {
			return strings.Compare(tables[a].Kind, tables[b].Kind)
		}
		return strings.Compare(a, b)
	})
	var published []model.SysMenu
	if err := db.Preload("MenuButtons").Where("page_type = ? AND table_code IN ?", enum.MenuPageTypeLowCode, codes).Order("id").Find(&published).Error; err != nil {
		return nil, err
	}
	byCode := map[string][]model.SysMenu{}
	for _, m := range published {
		byCode[m.TableCode] = append(byCode[m.TableCode], m)
	}
	var rows []ModuleAccess
	for _, code := range codes {
		pages := byCode[code]
		if len(pages) == 0 {
			pages = []model.SysMenu{{}}
		}
		for _, page := range pages {
			rows = append(rows, g.check(tables[code], page, query[code]))
		}
	}
	return rows, nil
}
