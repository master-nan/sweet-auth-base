/**
 * @Author: Nan
 * @Date: 2026/1/25
 */

package request

// GeneralizationCreateReq 通用新增请求
// data 为动态字段集合
// table_code 必填
// data 必填
type GeneralizationCreateReq struct {
	RequestID       string                 `json:"request_id"`
	ConfirmWarnings bool                   `json:"confirm_warnings"`
	Details         []DocumentChanges      `json:"details"`
	TableCode       string                 `json:"table_code" binding:"required"`
	Data            map[string]interface{} `json:"data" binding:"required"`
	MenuId          int                    `json:"menu_id"`
}

// DocumentTransition identifies the action the user confirmed, not a client-defined write.
type DocumentTransition struct {
	FieldID int    `json:"field_id" binding:"required"`
	Name    string `json:"name" binding:"required"`
	From    string `json:"from" binding:"required"`
	To      string `json:"to" binding:"required"`
}

// GeneralizationUpdateReq 通用更新请求
// id 必填
// table_code 必填
// data 必填
type GeneralizationUpdateReq struct {
	RequestID       string                 `json:"request_id"`
	Revision        string                 `json:"revision"`
	Transition      *DocumentTransition    `json:"transition,omitempty"`
	ConfirmWarnings bool                   `json:"confirm_warnings"`
	Details         []DocumentChanges      `json:"details"`
	Id              int                    `json:"id" binding:"required"`
	TableCode       string                 `json:"table_code" binding:"required"`
	Data            map[string]interface{} `json:"data" binding:"required"`
	MenuId          int                    `json:"menu_id"`
}

// GeneralizationDeleteReq 通用删除请求
// id 必填
// table_code 必填
type DocumentChanges struct {
	RelationID int                      `json:"relation_id" binding:"required"`
	Added      []map[string]interface{} `json:"added"`
	Updated    []DocumentUpdate         `json:"updated"`
	Deleted    []int                    `json:"deleted"`
}

type DocumentUpdate struct {
	ID   int                    `json:"id"`
	Data map[string]interface{} `json:"data"`
}

type GeneralizationDeleteReq struct {
	Id        int    `json:"id" binding:"required"`
	TableCode string `json:"table_code" binding:"required"`
	MenuId    int    `json:"menu_id"`
}

type GeneralizationBatchDeleteReq struct {
	Ids       []int  `json:"ids" binding:"required,min=1"`
	TableCode string `json:"table_code" binding:"required"`
	MenuId    int    `json:"menu_id"`
}
