package impl

import (
	"context"

	"backend/model"
	"backend/repository"
)

// Resolve through current account bindings and all effective assignments (including concurrent posts).
func (g *GeneralizationRepositoryImpl) DocumentMemberships(ctx context.Context, userID int) (repository.DocumentMemberships, error) {
	db := g.DBWithContext(ctx)
	var n int64
	if err := db.Model(&model.SysUser{}).Where("id = ? AND state = ?", userID, true).Count(&n).Error; err != nil || n == 0 {
		return nil, err
	}
	result := repository.DocumentMemberships{"user": {userID: true}, "role": {}, "department": {}}
	var roles, units []int
	links := db.Model(&model.SysUserRole{}).Where("user_id = ?", userID).Select("role_id")
	if err := db.Model(&model.SysRole{}).Where("id IN (?) AND state = ?", links, true).Pluck("id", &roles).Error; err != nil {
		return nil, err
	}
	for _, id := range roles {
		result["role"][id] = true
	}
	scope := repository.OrgReadScope{AsOf: model.Now()}
	staff := applyEmployeeReadScope(db.Model(&model.OrgEmployee{}), "org_employee", scope).
		Where("user_id = ? AND state = ?", userID, true).Select("id")
	assignments := applyAssignmentReadScope(db.Model(&model.OrgAssignment{}), repository.OrgAssignmentReadScope{AsOf: scope.AsOf}).
		Where("employee_id IN (?) AND state = ?", staff, true).Select("org_unit_id")
	err := applyOrganizationReadScope(db.Model(&model.OrgUnit{}), "org_unit", scope, true).
		Where("id IN (?) AND unit_type = ? AND state = ?", assignments, "department", true).Pluck("id", &units).Error
	if err != nil {
		return nil, err
	}
	for _, id := range units {
		result["department"][id] = true
	}
	return result, nil
}
