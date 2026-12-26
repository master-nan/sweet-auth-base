/**
 * @Author: Nan
 * @Date: 2024/6/13 下午11:30
 */

package controller

import (
	"backend/dto/request"
	"backend/dto/response"
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/utils"
	"backend/model"
	"backend/service"
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	ut "github.com/go-playground/universal-translator"
)

type GeneralizationController struct {
	generalizationService *service.GeneralizationService
	sysMenuService        *service.SysMenuService
	translators           map[string]ut.Translator
}

func NewGeneralizationController(generalizationService *service.GeneralizationService, sysMenuService *service.SysMenuService, translators map[string]ut.Translator) *GeneralizationController {
	return &GeneralizationController{
		generalizationService: generalizationService,
		sysMenuService:        sysMenuService,
		translators:           translators,
	}
}

func (gc *GeneralizationController) checkMenuPermission(ctx *gin.Context, menuId int, tableCode string) error {
	if menuId <= 0 {
		return nil
	}
	user := ctx.MustGet("user").(model.SysUser)
	hasPermission, err := gc.sysMenuService.HasUserMenuPermission(user.Id, menuId)
	if err != nil {
		return err
	}
	if !hasPermission {
		return myerrors.ErrPermissionDenied
	}
	menu, err := gc.sysMenuService.GetMenuById(menuId)
	if err != nil {
		return err
	}
	if menu.Id == 0 {
		return myerrors.ErrPermissionDenied
	}
	if menu.IsHidden || !menu.State {
		return myerrors.ErrPermissionDenied
	}
	if !utils.MenuAllowsTableCode(menu, tableCode) {
		return myerrors.ErrPermissionDenied
	}
	return nil
}

func (gc *GeneralizationController) resolveQueryMenuId(ctx *gin.Context, requestedMenuId int, tableCode string) (int, error) {
	return gc.resolveLowCodeMenuId(ctx, requestedMenuId, tableCode, enum.ButtonActionQuery)
}

func (gc *GeneralizationController) checkButtonActionPermission(ctx *gin.Context, menuId int, tableCode, action string) error {
	if menuId <= 0 {
		return myerrors.ErrPermissionDenied
	}
	if err := gc.checkMenuPermission(ctx, menuId, tableCode); err != nil {
		return err
	}
	user := ctx.MustGet("user").(model.SysUser)
	hasPermission, err := gc.sysMenuService.HasUserMenuButtonAction(user.Id, menuId, action)
	if err != nil {
		return err
	}
	if !hasPermission {
		return myerrors.ErrPermissionDenied
	}
	return nil
}

func (gc *GeneralizationController) resolveLowCodeMenuId(ctx *gin.Context, requestedMenuId int, tableCode string, action enum.SysMenuButtonEventAction) (int, error) {
	if requestedMenuId > 0 {
		if err := gc.checkButtonActionPermission(ctx, requestedMenuId, tableCode, string(action)); err != nil {
			return 0, err
		}
		return requestedMenuId, nil
	}
	user := ctx.MustGet("user").(model.SysUser)
	menuId, hasPublishedMenu, err := gc.sysMenuService.ResolvePublishedTableMenuId(user.Id, tableCode, action)
	if err != nil {
		return 0, err
	}
	if hasPublishedMenu {
		return menuId, nil
	}
	return 0, myerrors.ErrPermissionDenied
}

func (gc *GeneralizationController) resolveLowCodeMenuIdByActions(ctx *gin.Context, tableCode string, actions ...enum.SysMenuButtonEventAction) (int, error) {
	for _, action := range actions {
		menuId, err := gc.resolveLowCodeMenuId(ctx, 0, tableCode, action)
		if err == nil {
			return menuId, nil
		}
		if err != myerrors.ErrPermissionDenied {
			return 0, err
		}
	}
	return 0, myerrors.ErrPermissionDenied
}

// DocumentTasks only accepts display filters. Identity, menus and row scopes are server derived.
func (gc *GeneralizationController) DocumentTasks(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	var req service.TaskQuery
	if err := ctx.ShouldBindQuery(&req); err != nil {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	page, err := gc.generalizationService.DocumentTasks(ctx.Request.Context(), req, gc.taskGrant(ctx))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(page)
}

func (gc *GeneralizationController) FollowReminder(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	var req service.ReminderDecision
	if err := ctx.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	if err := gc.generalizationService.FollowReminder(ctx.Request.Context(), req, gc.taskGrant(ctx)); err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(true)
}

func (gc *GeneralizationController) taskGrant(ctx *gin.Context) service.TaskGrant {
	user := ctx.MustGet("user").(model.SysUser)
	menus := map[string]int{}
	return func(code, button, child string) (bool, error) {
		menu := menus[code]
		if menu == 0 {
			id, err := gc.resolveQueryMenuId(ctx, 0, code)
			if err == myerrors.ErrPermissionDenied {
				return false, nil
			}
			if err != nil {
				return false, err
			}
			menus[code], menu = id, id
		}
		if child != "" {
			_, err := gc.resolveLowCodeMenuIdByActions(ctx, child, enum.ButtonActionDetail, enum.ButtonActionUpdate)
			if err == myerrors.ErrPermissionDenied {
				return false, nil
			}
			if err != nil {
				return false, err
			}
		}
		if button == "" && child != "" {
			return true, nil
		}
		return gc.sysMenuService.CanTransitionDocument(user.Id, menu, button)
	}
}

func (gc *GeneralizationController) QueryByCode(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	code := strings.TrimSpace(ctx.Param("code"))
	if code == "" {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	var data request.Basic
	translator := gc.translators["zh"]
	if err := utils.ValidatorBody[request.Basic](ctx, &data, translator); err != nil {
		_ = ctx.Error(err)
		return
	}
	table, err := gc.generalizationService.ResolveRuntimeTable(ctx.Request.Context(), code)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if table.Id == 0 {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	data.TableCode = table.TableCode
	menuId, err := gc.resolveQueryMenuId(ctx, data.MenuId, table.TableCode)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	data.MenuId = menuId
	result, err := gc.generalizationService.QueryWithDataPermission(
		ctx.Request.Context(),
		&data,
		table,
		model.DataPermissionOperationQuery,
	)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(result.Data).SetTotal(result.Total)
}

// DetailByCode 读取低代码记录详情；详情查看要求 detail 权限，编辑取表单初值可使用 update 权限
func (gc *GeneralizationController) DetailByCode(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	code := strings.TrimSpace(ctx.Param("code"))
	if code == "" {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil || id <= 0 {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	table, err := gc.generalizationService.ResolveRuntimeTable(ctx.Request.Context(), code)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if table.Id == 0 {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	requestedMenuId := 0
	if rawMenuId := strings.TrimSpace(ctx.Query("menu_id")); rawMenuId != "" {
		requestedMenuId, err = strconv.Atoi(rawMenuId)
		if err != nil || requestedMenuId <= 0 {
			_ = ctx.Error(myerrors.ErrParamInvalid)
			return
		}
	}
	_, err = gc.resolveLowCodeMenuId(ctx, requestedMenuId, table.TableCode, enum.ButtonActionDetail)
	history := ctx.Query("view") == "history"
	if err != nil && !history {
		_, err = gc.resolveLowCodeMenuId(ctx, requestedMenuId, table.TableCode, enum.ButtonActionUpdate)
	}
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if history {
		before, parseErr := strconv.Atoi(ctx.DefaultQuery("before", "0"))
		if parseErr != nil || before < 0 {
			_ = ctx.Error(myerrors.ErrParamInvalid)
			return
		}
		filter := service.DocumentHistoryQuery{Before: before}
		relation, hasRelation := ctx.GetQuery("relation_id")
		row, hasRow := ctx.GetQuery("row_id")
		if hasRelation || hasRow {
			relationID, relationErr := strconv.Atoi(relation)
			rowID, rowErr := strconv.Atoi(row)
			if relationErr != nil || rowErr != nil || relationID <= 0 || rowID <= 0 {
				_ = ctx.Error(myerrors.ErrParamInvalid)
				return
			}
			filter.RelationID, filter.RowID = relationID, rowID
		}
		page, err := gc.generalizationService.DocumentHistory(ctx.Request.Context(), table, id, filter, func(childCode string) (bool, error) {
			_, err := gc.resolveLowCodeMenuIdByActions(ctx, childCode, enum.ButtonActionDetail, enum.ButtonActionUpdate)
			if err == myerrors.ErrPermissionDenied {
				return false, nil
			}
			return err == nil, err
		})
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		resp.SetData(page)
		return
	}
	data, err := gc.generalizationService.GetByIdWithDataPermission(
		ctx.Request.Context(),
		table,
		id,
		model.DataPermissionOperationDetail,
	)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if raw, exists := ctx.GetQuery("relation_id"); exists {
		relationID, parseErr := strconv.Atoi(raw)
		if parseErr != nil || relationID <= 0 {
			_ = ctx.Error(myerrors.ErrParamInvalid)
			return
		}
		section, err := gc.generalizationService.ResolveDocumentSection(ctx.Request.Context(), table, relationID)
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		scene := ctx.DefaultQuery("scene", "detail")
		if scene != "detail" && scene != "update" {
			_ = ctx.Error(myerrors.ErrParamInvalid)
			return
		}
		if scene == "update" {
			if _, err = gc.resolveLowCodeMenuId(ctx, requestedMenuId, table.TableCode, enum.ButtonActionUpdate); err == nil {
				_, err = gc.resolveLowCodeMenuIdByActions(ctx, section.Table.TableCode, enum.ButtonActionUpdate)
			}
		} else {
			_, err = gc.resolveLowCodeMenuIdByActions(ctx, section.Table.TableCode, enum.ButtonActionDetail, enum.ButtonActionUpdate)
		}
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		rawPage, paged := ctx.GetQuery("page")
		summary := ctx.Query("view") == "summary"
		if (summary || paged) && scene != "detail" || (summary && paged) {
			_ = ctx.Error(myerrors.ErrParamInvalid)
			return
		}
		if summary {
			totals, err := gc.generalizationService.ReadDocumentSummary(ctx.Request.Context(), section, data)
			if err != nil {
				_ = ctx.Error(err)
				return
			}
			resp.SetData(totals)
			return
		}
		var rows []map[string]any
		if paged {
			page, parseErr := strconv.Atoi(rawPage)
			if parseErr != nil {
				_ = ctx.Error(myerrors.ErrParamInvalid)
				return
			}
			rows, err = gc.generalizationService.ReadDocumentPage(ctx.Request.Context(), section, data, page)
		} else {
			rows, err = gc.generalizationService.ReadDocumentRows(ctx.Request.Context(), section, data, scene == "update")
		}
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		resp.SetData(rows)
		return
	}
	resp.Revision, err = gc.generalizationService.DocumentRevision(ctx.Request.Context(), table, data, false)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(data)
}

func (gc *GeneralizationController) saveDocument(ctx *gin.Context, resp *response.Response, master model.SysTable, id int, data map[string]interface{}, changes []request.DocumentChanges, confirmed bool, requestID, revision string) {
	var sections []service.DocumentSection
	if changes != nil {
		sections = make([]service.DocumentSection, 0, len(changes))
	}
	seen := map[int]bool{}
	for _, change := range changes {
		if seen[change.RelationID] || (id == 0 && len(change.Updated)+len(change.Deleted) > 0) {
			_ = ctx.Error(myerrors.ErrParamInvalid)
			return
		}
		seen[change.RelationID] = true
		section, err := gc.generalizationService.ResolveDocumentSection(ctx.Request.Context(), master, change.RelationID)
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		var menuID int
		for _, op := range []struct {
			action enum.SysMenuButtonEventAction
			count  int
		}{
			{enum.ButtonActionCreate, len(change.Added)}, {enum.ButtonActionUpdate, len(change.Updated)}, {enum.ButtonActionDelete, len(change.Deleted)},
		} {
			if op.count == 0 {
				continue
			}
			menuID, err = gc.resolveLowCodeMenuId(ctx, menuID, section.Table.TableCode, op.action)
			if err != nil {
				_ = ctx.Error(err)
				return
			}
		}
		section.Changes = change
		if err := gc.generalizationService.CheckDocumentOwner(ctx.Request.Context(), section.Table.Id, master.Id); err != nil {
			_ = ctx.Error(err)
			return
		}
		sections = append(sections, section)
	}
	c := ctx.Request.Context()
	document := changes != nil || master.FormLayout != nil && len(master.FormLayout.Rules) > 0
	result, err := gc.generalizationService.WriteOnce(c, master, id, requestID, revision, []any{data, changes, confirmed}, func(s *service.GeneralizationService) (int, error) {
		if !document && !utils.HasTableField(master, "id") {
			if id != 0 {
				return 0, myerrors.ErrParamInvalid
			}
			return 0, s.Create(c, master, data)
		}
		return s.SaveDocumentConfirmed(c, master, id, data, sections, confirmed)
	})
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if document {
		resp.SetData(result)
	}
}

// Create 通用新增
func (gc *GeneralizationController) Create(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	var data request.GeneralizationCreateReq
	translator := gc.translators["zh"]
	if err := utils.ValidatorBody[request.GeneralizationCreateReq](ctx, &data, translator); err != nil {
		_ = ctx.Error(err)
		return
	}
	table, err := gc.generalizationService.ResolveRuntimeTable(ctx.Request.Context(), data.TableCode)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if table.Id == 0 {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	menuId, err := gc.resolveLowCodeMenuId(ctx, data.MenuId, table.TableCode, enum.ButtonActionCreate)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	data.MenuId = menuId
	if err := gc.generalizationService.CheckDocumentOwner(ctx.Request.Context(), table.Id, 0); err != nil {
		_ = ctx.Error(err)
		return
	}
	gc.saveDocument(ctx, resp, table, 0, data.Data, data.Details, data.ConfirmWarnings, data.RequestID, "")
}

// Update 通用更新
func (gc *GeneralizationController) Update(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	var data request.GeneralizationUpdateReq
	translator := gc.translators["zh"]
	if err := utils.ValidatorBody[request.GeneralizationUpdateReq](ctx, &data, translator); err != nil {
		_ = ctx.Error(err)
		return
	}
	table, err := gc.generalizationService.ResolveRuntimeTable(ctx.Request.Context(), data.TableCode)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if table.Id == 0 {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	menuId, err := gc.resolveLowCodeMenuId(ctx, data.MenuId, table.TableCode, enum.ButtonActionUpdate)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	data.MenuId = menuId
	if err := gc.generalizationService.CheckDocumentOwner(ctx.Request.Context(), table.Id, 0); err != nil {
		_ = ctx.Error(err)
		return
	}
	if data.Id <= 0 {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	if data.Transition != nil {
		if len(data.Data) > 0 || data.Details != nil {
			_ = ctx.Error(myerrors.ErrParamInvalid)
			return
		}
		user := ctx.MustGet("user").(model.SysUser)
		_, err = gc.generalizationService.WriteOnce(ctx.Request.Context(), table, data.Id, data.RequestID, data.Revision, data, func(s *service.GeneralizationService) (int, error) {
			return data.Id, s.TransitionDocument(ctx.Request.Context(), table, data.Id, *data.Transition, data.ConfirmWarnings, func(code, child string) error {
				ok, err := gc.sysMenuService.CanTransitionDocument(user.Id, menuId, code)
				if err != nil {
					return err
				}
				if !ok {
					return myerrors.ErrPermissionDenied
				}
				if child != "" {
					_, err = gc.resolveLowCodeMenuIdByActions(ctx, child, enum.ButtonActionDetail, enum.ButtonActionUpdate)
				}
				return err
			})
		})
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		resp.SetData(true)
		return
	}
	gc.saveDocument(ctx, resp, table, data.Id, data.Data, data.Details, data.ConfirmWarnings, data.RequestID, data.Revision)
}

// Delete 通用删除
func (gc *GeneralizationController) Delete(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	var data request.GeneralizationDeleteReq
	translator := gc.translators["zh"]
	if err := utils.ValidatorBody[request.GeneralizationDeleteReq](ctx, &data, translator); err != nil {
		_ = ctx.Error(err)
		return
	}
	table, err := gc.generalizationService.ResolveRuntimeTable(ctx.Request.Context(), data.TableCode)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if table.Id == 0 {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	menuId, err := gc.resolveLowCodeMenuId(ctx, data.MenuId, table.TableCode, enum.ButtonActionDelete)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	data.MenuId = menuId
	if err := gc.generalizationService.CheckDocumentOwner(ctx.Request.Context(), table.Id, 0); err != nil {
		_ = ctx.Error(err)
		return
	}
	if err := gc.generalizationService.DeleteWithDataPermission(
		ctx.Request.Context(),
		table,
		data.Id,
	); err != nil {
		_ = ctx.Error(err)
		return
	}
}

func (gc *GeneralizationController) BatchDelete(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	var data request.GeneralizationBatchDeleteReq
	translator := gc.translators["zh"]
	if err := utils.ValidatorBody[request.GeneralizationBatchDeleteReq](ctx, &data, translator); err != nil {
		_ = ctx.Error(err)
		return
	}
	table, err := gc.generalizationService.ResolveRuntimeTable(ctx.Request.Context(), data.TableCode)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if table.Id == 0 {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	_, err = gc.resolveLowCodeMenuId(ctx, data.MenuId, table.TableCode, enum.ButtonActionBatchDelete)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if err := gc.generalizationService.CheckDocumentOwner(ctx.Request.Context(), table.Id, 0); err != nil {
		_ = ctx.Error(err)
		return
	}
	if err := gc.generalizationService.BatchDeleteWithDataPermission(
		ctx.Request.Context(),
		table,
		data.Ids,
	); err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(true)
}

func (gc *GeneralizationController) Export(ctx *gin.Context) {
	var data request.Basic
	translator := gc.translators["zh"]
	if err := utils.ValidatorBody[request.Basic](ctx, &data, translator); err != nil {
		_ = ctx.Error(err)
		return
	}
	tableCode := strings.TrimSpace(data.TableCode)
	if tableCode == "" {
		tableCode = strings.TrimSpace(ctx.Query("table_code"))
	}
	if tableCode == "" {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	table, err := gc.generalizationService.ResolveRuntimeTable(ctx.Request.Context(), tableCode)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if table.Id == 0 {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	menuId, err := gc.resolveLowCodeMenuId(ctx, data.MenuId, table.TableCode, enum.ButtonActionExport)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	data.TableCode = table.TableCode
	data.MenuId = menuId
	if data.Page <= 0 {
		data.Page = 1
	}
	if data.Num <= 0 || data.Num > 10000 {
		data.Num = 10000
	}
	xlsx := ctx.Query("format") == "xlsx"
	if xlsx {
		data.Page = 1
		data.Num = service.ExcelMasterLimit
	}
	result, err := gc.generalizationService.QueryWithDataPermission(
		ctx.Request.Context(),
		&data,
		table,
		model.DataPermissionOperationExport,
	)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if xlsx {
		if result.Total > len(result.Data) {
			_ = ctx.Error(myerrors.NewValidationError("Excel 最多导出 500 张主单，请缩小查询范围"))
			return
		}
		targets, err := gc.excelTargets(ctx, table, menuId, true)
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		content, err := gc.generalizationService.ExportExcel(ctx.Request.Context(), targets, result.Data)
		sendExcel(ctx, table.TableCode, content, err)
		return
	}
	content, err := buildGeneralizationCSV(table, result.Data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	ctx.Header("Content-Type", "text/csv; charset=utf-8")
	ctx.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.csv"`, table.TableCode))
	ctx.Data(200, "text/csv; charset=utf-8", content)
}

func buildGeneralizationCSV(table model.SysTable, rows []map[string]interface{}) ([]byte, error) {
	fields := make([]model.SysTableField, 0, len(table.TableFields))
	for _, field := range table.TableFields {
		if field.IsListShow {
			fields = append(fields, field)
		}
	}
	if len(fields) == 0 {
		fields = table.TableFields
	}
	header := make([]string, 0, len(fields))
	for _, field := range fields {
		if strings.TrimSpace(field.FieldName) != "" {
			header = append(header, field.FieldName)
			continue
		}
		header = append(header, field.FieldCode)
	}
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	writer := csv.NewWriter(&buf)
	if err := writer.Write(header); err != nil {
		return nil, err
	}
	for _, row := range rows {
		record := make([]string, 0, len(fields))
		for _, field := range fields {
			record = append(record, safeCSVCell(row[field.FieldCode]))
		}
		if err := writer.Write(record); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func safeCSVCell(value interface{}) string {
	text := fmt.Sprint(value)
	if text == "<nil>" {
		return ""
	}
	if text != "" && strings.ContainsAny(text[:1], "=+-@") {
		return "'" + text
	}
	return text
}
