package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"backend/dto/response"
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/sheetio"
	"backend/middleware"
	"backend/model"
	"backend/service"
	"github.com/gin-gonic/gin"
)

func (gc *GeneralizationController) excelTargets(ctx *gin.Context, table model.SysTable, menuID int, export bool) ([]service.ExcelTarget, error) {
	action := enum.ButtonActionCreate
	if export {
		action = enum.ButtonActionExport
	}
	user := ctx.MustGet("user").(model.SysUser)
	authorize := func(t model.SysTable, menu, owner int) error {
		id, err := gc.resolveLowCodeMenuId(ctx, menu, t.TableCode, action)
		if err != nil {
			return err
		}
		allowed, err := gc.sysMenuService.CanTransferExcel(user.Id, id, action)
		if err != nil {
			return err
		}
		if !allowed {
			return myerrors.ErrPermissionDenied
		}
		if !export {
			return gc.generalizationService.CheckDocumentOwner(ctx.Request.Context(), t.Id, owner)
		}
		return nil
	}
	auditAction := "lowcode_excel_export"
	if !export {
		auditAction = "lowcode_excel_" + ctx.Query("mode")
	}
	middleware.SetAuditContext(ctx, middleware.AuditContext{Action: auditAction, MenuID: menuID, ResourceType: "lowcode_table", ResourceCode: table.TableCode})
	if err := authorize(table, menuID, 0); err != nil {
		return nil, err
	}
	return gc.generalizationService.ExcelTargets(ctx.Request.Context(), table, export, func(child model.SysTable) error {
		return authorize(child, 0, table.Id)
	})
}

func sendExcel(ctx *gin.Context, filename string, content []byte, err error) {
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	ctx.Header("Content-Disposition", "attachment; filename=\""+filename+".xlsx\"")
	ctx.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", content)
}

func (gc *GeneralizationController) ImportExcel(ctx *gin.Context) {
	mode := ctx.Query("mode")
	menuID, err := strconv.Atoi(ctx.Query("menu_id"))
	code := strings.TrimSpace(ctx.Query("table_code"))
	if err != nil || menuID <= 0 || code == "" || (mode != "template" && mode != "inspect" && mode != "check" && mode != "commit") {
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
	targets, err := gc.excelTargets(ctx, table, menuID, false)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if mode == "template" {
		data, err := sheetio.Write(service.ExcelTemplate(targets))
		sendExcel(ctx, code+"_template", data, err)
		return
	}
	resp := response.NewResponse()
	ctx.Set("response", resp)
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, sheetio.MaxFile+(256<<10))
	file, header, err := ctx.Request.FormFile("file")
	if err != nil {
		_ = ctx.Error(myerrors.NewValidationError("请选择不超过 8 MB 的 .xlsx 文件"))
		return
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".xlsx") {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	data, err := io.ReadAll(file)
	if err != nil {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	sheets, err := sheetio.Read(data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if mode == "inspect" {
		resp.SetData(gin.H{"sources": sheets, "targets": targets})
		return
	}
	var mapping service.ExcelMapping
	raw := ctx.PostForm("mapping")
	if len(raw) > 256<<10 || json.Unmarshal([]byte(raw), &mapping) != nil {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	result, err := gc.generalizationService.ImportExcel(ctx.Request.Context(), targets, sheets, mapping, mode == "commit")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(result)
}
