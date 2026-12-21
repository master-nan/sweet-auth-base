package controller

import (
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/utils"
	"backend/model"
	"backend/service"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

func TestFollowReminderAfterAuditBodyCapture(t *testing.T) {
	for _, test := range []struct {
		decision string
		want     error
	}{
		// A valid decision must reach the permission check, even with an empty service.
		{"confirmed", myerrors.ErrDataPermissionRuntimeFailed},
		{"later", myerrors.ErrDataPermissionRuntimeFailed},
		{"active", myerrors.ErrDataPermissionRuntimeFailed},
		{"invalid", myerrors.ErrParamInvalid},
	} {
		t.Run(test.decision, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			body := `{"table_code":"tms_waybill","record_id":450923973214720,"action":"提交结算","stamp":"` +
				strings.Repeat("a", 64) + `","decision":"` + test.decision + `"}`
			ctx.Request = httptest.NewRequest("POST", "/admin/runtime/document-tasks", strings.NewReader(body))
			ctx.Request.Header.Set("Content-Type", binding.MIMEJSON)
			ctx.Set("user", model.SysUser{})
			var audit any
			if err := ctx.ShouldBindBodyWith(&audit, binding.JSON); err != nil {
				t.Fatal(err)
			}
			NewGeneralizationController(&service.GeneralizationService{}, nil, nil).FollowReminder(ctx)
			if len(ctx.Errors) != 1 || ctx.Errors.Last().Err != test.want {
				t.Fatalf("got %v, want %v", ctx.Errors, test.want)
			}
		})
	}
}

func TestMenuAllowsTableCode(t *testing.T) {
	tests := []struct {
		name      string
		menu      model.SysMenu
		tableCode string
		want      bool
	}{
		{
			name:      "menu uses explicit bound table code",
			menu:      model.SysMenu{PageType: enum.MenuPageTypeLowCode, TableCode: "sys_user"},
			tableCode: "sys_user",
			want:      true,
		},
		{
			name:      "menu name no longer grants table access",
			menu:      model.SysMenu{Name: "sys_menu"},
			tableCode: "sys_menu",
			want:      false,
		},
		{
			name:      "system menu page uses explicit table binding",
			menu:      model.SysMenu{Name: "system_menu", PageType: enum.MenuPageTypeFixed, TableCode: "sys_menu"},
			tableCode: "sys_menu",
			want:      true,
		},
		{
			name:      "system role page without binding is rejected",
			menu:      model.SysMenu{Name: "system_role"},
			tableCode: "sys_role",
			want:      false,
		},
		{
			name:      "audit page uses explicit table binding",
			menu:      model.SysMenu{Name: "system_audit", PageType: enum.MenuPageTypeFixed, TableCode: "access_log"},
			tableCode: "access_log",
			want:      true,
		},
		{
			name:      "audit page without bound option is not special cased",
			menu:      model.SysMenu{Name: "system_audit"},
			tableCode: "access_log",
			want:      false,
		},
		{
			name:      "option no longer grants master detail access",
			menu:      model.SysMenu{Name: "develop_dictionary", Option: "sys_dict,sys_dict_item"},
			tableCode: "sys_dict_item",
			want:      false,
		},
		{
			name:      "generic generalization shell cannot open arbitrary table",
			menu:      model.SysMenu{Name: "develop_generalization"},
			tableCode: "access_log",
			want:      false,
		},
		{
			name:      "wrong explicit option is rejected",
			menu:      model.SysMenu{Name: "sys_menu", Option: "sys_role"},
			tableCode: "sys_menu",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := utils.MenuAllowsTableCode(tt.menu, tt.tableCode); got != tt.want {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}
		})
	}
}
