/**
 * @Author: Nan
 * @Date: 2024/5/17 上午11:12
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
	"io"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	ut "github.com/go-playground/universal-translator"
)

type TableController struct {
	sysTableService *service.SysTableService
	publication     *service.LowCodePublicationService
	metadataRuntime *service.MetadataRuntimeService
	sysMenuService  *service.SysMenuService
	translators     map[string]ut.Translator
}

func NewTableController(sysTableService *service.SysTableService, publication *service.LowCodePublicationService, metadataRuntime *service.MetadataRuntimeService, sysMenuService *service.SysMenuService, translators map[string]ut.Translator) *TableController {
	return &TableController{
		sysTableService,
		publication,
		metadataRuntime,
		sysMenuService,
		translators,
	}
}

// GetTableByID 根据ID获取表
// @Summary 根据ID获取表
// @Description 根据ID获取表
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表ID"
// @Success 200 {object} response.Response
// @Router /admin/table/{id} [get]
func (t *TableController) GetTableByID(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if ctx.Query("view") == "design-versions" {
		if !t.allowDesignTransfer(ctx, "versions", false) {
			return
		}
		before, e1 := strconv.Atoi(ctx.DefaultQuery("before", "0"))
		from, e2 := strconv.Atoi(ctx.DefaultQuery("from", "0"))
		to, e3 := strconv.Atoi(ctx.DefaultQuery("to", "0"))
		if e1 != nil || e2 != nil || e3 != nil || to < 0 || from < 0 || before < 0 || id <= 0 {
			_ = ctx.Error(myerrors.ErrParamInvalid)
			return
		}
		var result any
		if to > 0 {
			result, err = t.sysTableService.CompareDesignVersions(ctx.Request.Context(), id, from, to)
		} else {
			result, err = t.sysTableService.DesignVersions(ctx.Request.Context(), id, before)
		}
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		resp.SetData(result)
		return
	}
	if ctx.Query("view") == "module-readiness" {
		if !t.allowDesignTransfer(ctx, "module", false) {
			return
		}
		var options request.ModuleReadinessQuery
		if err := ctx.ShouldBindQuery(&options); err != nil {
			_ = ctx.Error(myerrors.ErrParamInvalid)
			return
		}
		rows, err := t.sysTableService.ModuleReadiness(ctx.Request.Context(), t.sysMenuService, id, ctx.MustGet("user").(model.SysUser).Id, options)
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		resp.SetData(rows)
		return
	}
	if ctx.Query("view") == "design-package" {
		scope := ctx.Query("scope")
		if !t.allowDesignTransfer(ctx, scope, false) {
			return
		}
		if scope == "install" {
			pkg, err := t.sysTableService.ExportInstallation(ctx.Request.Context(), id)
			if err != nil {
				_ = ctx.Error(err)
				return
			}
			resp.SetData(pkg)
			return
		}
		pkg, err := t.sysTableService.ExportDesign(ctx.Request.Context(), id, scope)
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		resp.SetData(pkg)
		return
	}
	data, err := t.sysTableService.GetTableByIdResponse(id)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(data)
}

// GetTableByCode 根据表编码获取表
// @Summary 根据表编码获取表
// @Description 根据表编码获取表
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param code path string true "表编码"
// @Success 200 {object} response.Response
// @Router /admin/table/code/{code} [get]
func (t *TableController) GetTableByCode(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	code := utils.SanitizeInput(ctx.Param("code"))
	data, err := t.metadataRuntime.GetTableResponse(ctx.Request.Context(), code)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(data)
}

// GetRuntimeTableByCode 独立于SysTable管理接口暴露安全Runtime Metadata。
func (t *TableController) GetRuntimeTableByCode(ctx *gin.Context) {
	t.GetTableByCode(ctx)
}

// QueryRuntimeRelationOptions 按源字段解析已配置Relation；
// 客户端不能任意指定目标表或展示列。
// @Summary 查询运行时关系字段选项
// @Description 按源字段元数据中受控的关系展示配置查询选项
// @Tags 运行时元数据
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param fieldId path int true "源字段ID"
// @Param data body request.RuntimeRelationOptionsReq true "查询参数"
// @Success 200 {object} response.Response
// @Router /admin/runtime/relation-fields/{fieldId}/options [post]
func (t *TableController) QueryRuntimeRelationOptions(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	fieldID, err := strconv.Atoi(ctx.Param("fieldId"))
	if err != nil || fieldID <= 0 {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	var data request.RuntimeRelationOptionsReq
	if err = utils.ValidatorBody[request.RuntimeRelationOptionsReq](ctx, &data, t.translators["zh"]); err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	hasMenu, err := t.sysMenuService.HasUserMenuPermission(user.Id, data.MenuId)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	hasQuery, err := t.sysMenuService.HasUserMenuButtonAction(user.Id, data.MenuId, string(enum.ButtonActionQuery))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !hasMenu || !hasQuery {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	menu, err := t.sysMenuService.GetMenuById(data.MenuId)
	if err != nil || !menu.State {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	field, err := t.metadataRuntime.GetField(ctx.Request.Context(), fieldID)
	if err != nil {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	sourceTable, err := t.metadataRuntime.GetTableByID(ctx.Request.Context(), field.TableID)
	if err != nil || !utils.MenuAllowsTableCode(menu, sourceTable.Code) {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	result, err := t.metadataRuntime.QueryRelationOptions(ctx.Request.Context(), fieldID, data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(result.Data).SetTotal(result.Total)
}

// QueryTable 查询表列表
// @Summary 查询表列表
// @Description 查询表列表
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param data body request.Basic  true "请求参数"
// @Success 200 {object} response.Response
// @Router /admin/table/query [post]
func (t *TableController) QueryTable(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	var data request.Basic
	translator := t.translators["zh"]
	err := utils.ValidatorBody[request.Basic](ctx, &data, translator)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	result, err := t.sysTableService.GetTableListResponse(ctx.Request.Context(), &data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(result.Data).SetTotal(result.Total)
}

// CreateTable 创建表
// @Summary 创建表
// @Description 创建表
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param data body request.TableCreateReq  true "请求参数"
// @Success 200 {object} response.Response
// @Router /admin/table [post]
func (t *TableController) CreateTable(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	if ctx.Query("view") == "module-install" {
		if !t.allowDesignTransfer(ctx, "install", true) {
			return
		}
		var req request.ModuleInstall
		if err := ctx.ShouldBindBodyWith(&req, binding.JSON); err != nil {
			_ = ctx.Error(myerrors.ErrParamInvalid)
			return
		}
		review, err := t.sysTableService.InstallModule(ctx.Request.Context(), t.publication, req)
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		resp.SetData(review)
		return
	}
	var data request.TableCreateReq
	translator := t.translators["zh"]
	err := utils.ValidatorBody[request.TableCreateReq](ctx, &data, translator)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "create")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.CreateTable(ctx.Request.Context(), data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// UpdateTable 更新表
// @Summary 更新表
// @Description 更新表
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表ID"
// @Param data body request.TableUpdateReq  true "请求参数"
// @Success 200 {object} response.Response
// @Router /admin/table/{id} [put]
func (t *TableController) UpdateTable(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	var data request.TableUpdateReq
	data.Id = id
	translator := t.translators["zh"]
	err = utils.ValidatorBody[request.TableUpdateReq](ctx, &data, translator)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "update")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	if data.Id != id {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	if data.LayoutEdit != nil && data.LayoutEdit.Version != nil {
		edit := *data.LayoutEdit.Version
		if data.LayoutEdit.Transfer != nil {
			_ = ctx.Error(myerrors.ErrParamInvalid)
			return
		}
		if !t.allowDesignTransfer(ctx, "versions", edit.Mode == "restore") {
			return
		}
		if err = t.sysTableService.SaveDesignVersion(ctx.Request.Context(), id, edit); err != nil {
			_ = ctx.Error(err)
			return
		}
		resp.SetData(true)
		return
	}
	if data.LayoutEdit != nil && data.LayoutEdit.Transfer != nil {
		if !t.allowDesignTransfer(ctx, data.LayoutEdit.Transfer.Scope, true) {
			return
		}
		result, err := t.sysTableService.ImportDesign(ctx.Request.Context(), id, *data.LayoutEdit.Transfer)
		if err != nil {
			_ = ctx.Error(err)
			return
		}
		resp.SetData(result)
		return
	}
	err = t.sysTableService.UpdateTable(ctx.Request.Context(), data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

func (t *TableController) allowDesignTransfer(ctx *gin.Context, scope string, write bool) bool {
	user := ctx.MustGet("user").(model.SysUser)
	required := map[string][]string{"develop_database": {"field_manager"}}
	if scope == "versions" {
		required["develop_database"] = append(required["develop_database"], "query_field", "query_relation")
		if write {
			required["develop_database"] = append(required["develop_database"], "update_field", "update_relation")
		}
	}
	if scope == "module" || scope == "install" {
		required["develop_database"] = append(required["develop_database"], "query_field", "query_relation")
		required["system_menu"] = []string{"query", "query_button"}
		if write && scope == "install" {
			required["develop_database"] = append(required["develop_database"], "create", "create_field", "create_relation", "publish")
			required["system_menu"] = append(required["system_menu"], "create", "create_button")
		} else if write {
			required["develop_database"] = append(required["develop_database"], "update_field", "update_relation")
			required["system_menu"] = append(required["system_menu"], "update", "update_button")
		}
	}
	for menu, actions := range required {
		for _, action := range actions {
			allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, menu, action)
			if err != nil {
				_ = ctx.Error(err)
				return false
			}
			if !allowed {
				_ = ctx.Error(myerrors.ErrPermissionDenied)
				return false
			}
		}
	}
	return true
}

// DeleteTableById 根据ID删除表
// @Summary 根据ID删除表
// @Description 根据ID删除表
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表ID"
// @Success 200 {object} response.Response
// @Router /admin/table/{id} [delete]
func (t *TableController) DeleteTableById(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "delete")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.DeleteTableById(ctx.Request.Context(), id)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// GetTableFieldsByTableId 根据表ID获取表字段
// @Summary 根据表ID获取表字段
// @Description 根据表ID获取表字段
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表ID"
// @Success 200 {object} response.Response
// @Router /admin/table/fields/{id} [get]
func (t *TableController) GetTableFieldsByTableId(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	data, err := t.sysTableService.GetTableFieldsByTableIdResponse(id)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(data)
	resp.SetTotal(len(data))
}

// GetTableFieldById 根据ID获取表字段
// @Summary 根据ID获取表字段
// @Description 根据ID获取表字段
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表字段ID"
// @Success 200 {object} response.Response
// @Router /admin/table/field/{id} [get]
func (t *TableController) GetTableFieldById(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	data, err := t.sysTableService.GetTableFieldByIdResponse(id)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(data)
}

// CreateTableField 创建表字段
// @Summary 创建表字段
// @Description 创建表字段
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param data body request.TableFieldCreateReq  true "请求参数"
// @Success 200 {object} response.Response
// @Router /admin/table/field [post]
func (t *TableController) CreateTableField(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	var data request.TableFieldCreateReq
	translator := t.translators["zh"]
	err := utils.ValidatorBody[request.TableFieldCreateReq](ctx, &data, translator)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "field_manager")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.CreateTableField(ctx.Request.Context(), data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// UpdateTableField 更新表字段
// @Summary 更新表字段
// @Description 更新表字段
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表字段ID"
// @Param data body request.TableFieldUpdateReq  true "请求参数"
// @Success 200 {object} response.Response
// @Router /admin/table/field/{id} [put]
func (t *TableController) UpdateTableField(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	var data request.TableFieldUpdateReq
	data.Id = id
	translator := t.translators["zh"]
	err = utils.ValidatorBody[request.TableFieldUpdateReq](ctx, &data, translator)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "field_manager")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.UpdateTableField(ctx.Request.Context(), data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// DeleteTableFieldById 根据ID删除表字段
// @Summary 根据ID删除表字段
// @Description 根据ID删除表字段
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表字段ID"
// @Success 200 {object} response.Response
// @Router /admin/table/field/{id} [delete]
func (t *TableController) DeleteTableFieldById(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "field_manager")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.DeleteTableFieldById(ctx.Request.Context(), id)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// GetTableRelationsByTableId 根据表ID获取表关系
// @Summary 根据表ID获取表关系
// @Description 根据表ID获取表关系
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表ID"
// @Success 200 {object} response.Response
// @Router /admin/table/relations/{id} [get]
func (t *TableController) GetTableRelationsByTableId(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	data, err := t.sysTableService.GetTableRelationsByTableIdResponse(ctx.Request.Context(), id)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetTotal(len(data))
	resp.SetData(data)
}

// GetTableRelationById 根据ID获取表关系
// @Summary 根据ID获取表关系
// @Description 根据ID获取表关系
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表关系ID"
// @Success 200 {object} response.Response
// @Router /admin/table/relation/{id} [get]
func (t *TableController) GetTableRelationById(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	data, err := t.sysTableService.GetTableRelationByIdResponse(id)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(data)
}

// CreateTableRelation 创建表关系
// @Summary 创建表关系
// @Description 创建表关系
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param data body request.TableRelationCreateReq  true "请求参数"
// @Success 200 {object} response.Response
// @Router /admin/table/relation [post]
func (t *TableController) CreateTableRelation(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	var data request.TableRelationCreateReq
	translator := t.translators["zh"]
	err := utils.ValidatorBody[request.TableRelationCreateReq](ctx, &data, translator)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "field_manager")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.CreateTableRelation(ctx.Request.Context(), data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// UpdateTableRelation 更新表关系
// @Summary 更新表关系
// @Description 更新表关系
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表关系ID"
// @Param data body request.TableRelationUpdateReq  true "请求参数"
// @Success 200 {object} response.Response
// @Router /admin/table/relation/{id} [put]
func (t *TableController) UpdateTableRelation(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	var data request.TableRelationUpdateReq
	data.Id = id
	translator := t.translators["zh"]
	err = utils.ValidatorBody[request.TableRelationUpdateReq](ctx, &data, translator)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "field_manager")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.UpdateTableRelation(ctx.Request.Context(), data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// DeleteTableRelationById 根据ID删除表关系
// @Summary 根据ID删除表关系
// @Description 根据ID删除表关系
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表关系ID"
// @Success 200 {object} response.Response
// @Router /admin/table/relation/{id} [delete]
func (t *TableController) DeleteTableRelationById(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "field_manager")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.DeleteTableRelationById(ctx.Request.Context(), id)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// GetTableIndexById 根据ID获取表索引
// @Summary 根据ID获取表索引
// @Description 根据ID获取表索引
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表索引ID"
// @Success 200 {object} response.Response
// @Router /admin/table/index/{id} [get]
func (t *TableController) GetTableIndexById(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	data, err := t.sysTableService.GetTableIndexByIdResponse(id)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(data)
}

// GetTableIndexesByTableId 根据表ID获取表索引
// @Summary 根据表ID获取表索引
// @Description 根据表ID获取表索引
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表ID"
// @Success 200 {object} response.Response
// @Router /admin/table/indexes/{id} [get]
func (t *TableController) GetTableIndexesByTableId(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	data, err := t.sysTableService.GetTableIndexesByTableIdResponse(ctx.Request.Context(), id)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	resp.SetData(data)
}

// CreateTableIndex 创建表索引
// @Summary 创建表索引
// @Description 创建表索引
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param data body request.TableIndexCreateReq  true "请求参数"
// @Success 200 {object} response.Response
// @Router /admin/table/index [post]
func (t *TableController) CreateTableIndex(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	var data request.TableIndexCreateReq
	translator := t.translators["zh"]
	err := utils.ValidatorBody[request.TableIndexCreateReq](ctx, &data, translator)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "field_manager")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.CreateTableIndex(ctx.Request.Context(), data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// UpdateTableIndex 更新表索引
// @Summary 更新表索引
// @Description 更新表索引
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表索引ID"
// @Param data body request.TableIndexUpdateReq  true "请求参数"
// @Success 200 {object} response.Response
// @Router /admin/table/index/{id} [put]
func (t *TableController) UpdateTableIndex(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(myerrors.ErrParamInvalid)
		return
	}
	var data request.TableIndexUpdateReq
	data.Id = id
	translator := t.translators["zh"]
	err = utils.ValidatorBody[request.TableIndexUpdateReq](ctx, &data, translator)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "field_manager")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.UpdateTableIndex(ctx.Request.Context(), data)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// DeleteTableIndexById 根据ID删除表索引
// @Summary 根据ID删除表索引
// @Description 根据ID删除表索引
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param id path int true "表索引ID"
// @Success 200 {object} response.Response
// @Router /admin/table/index/{id} [delete]
func (t *TableController) DeleteTableIndexById(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "field_manager")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.DeleteTableIndexById(ctx.Request.Context(), id)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// InitTable 初始化表
// @Summary 初始化表
// @Description 初始化表
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param code path string true "表编码"
// @Success 200 {object} response.Response
// @Router /admin/table/init/{code} [post]
func (t *TableController) InitTable(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	code := utils.SanitizeInput(ctx.Param("code"))
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "init_meta")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.InitTable(ctx.Request.Context(), code)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// SyncTableFields 同步表字段元数据
// @Summary 同步表字段元数据
// @Description 将数据库表结构差异同步到 sys_table_field
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param code path string true "表编码"
// @Success 200 {object} response.Response
// @Router /admin/table/sync/{code} [post]
func (t *TableController) SyncTableFields(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	code := utils.SanitizeInput(ctx.Param("code"))
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "sync_fields")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.SyncTableFields(ctx.Request.Context(), code)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// SyncTableIndexes 同步表索引元数据
// @Summary 同步表索引元数据
// @Description 将数据库表索引同步到 sys_table_index 与 sys_table_index_field
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param code path string true "表编码"
// @Success 200 {object} response.Response
// @Router /admin/table/sync/index/{code} [post]
func (t *TableController) SyncTableIndexes(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	code := utils.SanitizeInput(ctx.Param("code"))
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "field_manager")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.sysTableService.SyncTableIndexes(ctx.Request.Context(), code)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// PublishTable 发布通用CRUD菜单
// @Summary 发布通用CRUD菜单
// @Description 为表配置生成侧边栏菜单和默认CRUD按钮
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param code path string true "表编码"
// @Param data body request.TablePublishReq false "发布目录"
// @Success 200 {object} response.Response
// @Router /admin/table/publish/{code} [post]
func (t *TableController) PublishTable(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	code := utils.SanitizeInput(ctx.Param("code"))
	var data request.TablePublishReq
	if ctx.Request.ContentLength != 0 {
		if err := ctx.ShouldBindBodyWith(&data, binding.JSON); err != nil {
			if err != io.EOF {
				_ = ctx.Error(err)
				return
			}
		}
	}
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "publish")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.publication.PublishTableAsMenu(ctx.Request.Context(), code, data.ParentId)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}

// UnpublishTable 下线通用CRUD菜单
// @Summary 下线通用CRUD菜单
// @Description 隐藏表配置生成的低代码菜单并撤销角色授权
// @Tags 表
// @Produce application/json
// @Param Authorization header string true "Bearer 用户令牌"
// @Param code path string true "表编码"
// @Success 200 {object} response.Response
// @Router /admin/table/unpublish/{code} [post]
func (t *TableController) UnpublishTable(ctx *gin.Context) {
	resp := response.NewResponse()
	ctx.Set("response", resp)
	code := utils.SanitizeInput(ctx.Param("code"))
	user := ctx.MustGet("user").(model.SysUser)
	allowed, err := t.sysMenuService.HasUserMenuButtonActionByMenuName(user.Id, "develop_database", "unpublish")
	if err != nil {
		_ = ctx.Error(err)
		return
	}
	if !allowed {
		_ = ctx.Error(myerrors.ErrPermissionDenied)
		return
	}
	err = t.publication.UnpublishTableMenu(ctx.Request.Context(), code)
	if err != nil {
		_ = ctx.Error(err)
		return
	}
}
