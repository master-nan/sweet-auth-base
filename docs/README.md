# Sweet Platform 文档导航

本目录只保留当前系统的使用、开发和部署资料。

## 用户与管理员

- [系统使用手册](user-guide/PlatformUserGuide.md)：登录、列表、查询、查询方案、业务操作和常见问题。
- [平台管理员使用手册](user-guide/PlatformAdministrationGuide.md)：权限、Metadata、Organization、Integration和平台配置。
- [低代码配置手册](user-guide/LowCodeManual.md)：低代码表、按钮、发布和配置示例。
- [业务应用设计图解](user-guide/LowCodeManual.md#24-业务应用设计图解)：以 TMS 运单演示列表、表单、详情、主子表和业务规则如何配合。
- [设计配置包迁移](user-guide/LowCodeManual.md#25-设计配置包迁移)：选择「仅设计」或「业务模块」，核对 TMS 运单的主子表、菜单和按钮差异，备份、应用与恢复。
- [目标环境初始化](user-guide/LowCodeManual.md#26-目标环境初始化)：补齐业务表、列、明细关联和主菜单，可选创建明细与关联表菜单。
- [上线检查](user-guide/LowCodeManual.md#27-上线检查)：按账号或单个角色核对 TMS 运单的查看、新增、编辑、删除权限，复制待核对清单。
- [配置版本与恢复](user-guide/LowCodeManual.md#28-配置版本与恢复)：自动留档、命名保存、历史对比与整单设计恢复，含 TMS 运单操作截图。
- [单据操作履历](user-guide/LowCodeManual.md#29-单据操作履历)：在详情中按保存时间查看主表修改、明细新增、修改和删除，核对修改前后的值。
- [单据流转](user-guide/LowCodeManual.md#30-单据流转)：配置状态和动作，用 TMS 运单试跑发车、结算与退回，检查必需明细、权限和履历。
- [我的待办](user-guide/LowCodeManual.md#31-我的待办)：给动作指定人员、角色或部门，从顶栏找到应办的单据，按来源筛选并进入详情办理。
- [Excel 批量导入与导出](user-guide/LowCodeManual.md#32-excel-批量导入与导出)：用 TMS 运单演示主单与三张明细的模板、字段映射、预校验、错误清单和整批新增。
- [单据冲突与数据保护](user-guide/LowCodeManual.md#33-单据冲突与数据保护)：用 TMS 运单看版本差异、保存重试、重复导入、关联删除及单字段和组合唯一。
- [单据自动编号](user-guide/LowCodeManual.md#34-单据自动编号)：配置单号样式、流水重置、手填原号和 Excel 混合导入。
- [单据状态保护](user-guide/LowCodeManual.md#35-单据状态保护)：用已结算运单演示整单只读、禁止删除、混合批删及授权退回的边界。
- [业务提醒](user-guide/LowCodeManual.md#36-业务提醒)：在流转动作上设置日期与必需明细提醒，按办理权限筛选。
- [个人提醒处理](user-guide/LowCodeManual.md#37-个人提醒处理)：区分通知已读、个人提醒和业务办理，演示如何恢复。
- [待办检索与排序](user-guide/LowCodeManual.md#38-待办检索与排序)：按单号、标题、记录 ID 检索，跨业务对象按到期或缺明细优先。
- [详情办理条件](user-guide/LowCodeManual.md#39-详情办理条件)：在单据详情查看流转前置条件和提醒，点击直达对应明细。
- [返回原待办](user-guide/LowCodeManual.md#40-返回原待办)：保留办理前的检索条件，返回时重新查询，自动处理空页。
- [运单办理实测](user-guide/LowCodeManual.md#41-运单办理实测)：从登录、铃铛、处理记录到确认发车和返回待办。
- [从详情补录明细](user-guide/LowCodeManual.md#42-从详情补录明细)：直接编辑必需子表，保存后回到原单核对。
- [跨窗口刷新](user-guide/LowCodeManual.md#43-跨窗口刷新)：同一浏览器不同窗口重新查询待办、提醒和铃铛计数。
- [从履历定位明细](user-guide/LowCodeManual.md#44-从履历定位明细)：从操作记录定位当前详情中对应的子表行。
- [分页核对明细](user-guide/LowCodeManual.md#45-分页核对明细)：按当前子表的显示值检索，区分匹配合计与整张子表合计。
- [从明细反查履历](user-guide/LowCodeManual.md#46-从明细反查履历)：只看一笔明细的前后值，或切回同次保存的全部可见变更。
- [大单据按需加载](user-guide/LowCodeManual.md#47-大单据按需加载)：用 1,004 行收入核对末页、整单毛利和跨页定位。
- [大单据并发办理](user-guide/LowCodeManual.md#48-大单据并发办理)：双窗口修改末页收入，核对结算拦截与重试。
- [大单据分页编辑](user-guide/LowCodeManual.md#49-大单据分页编辑)：跨页增删改并定位未填的必填项。
- [字段类型指南](user-guide/FieldTypeGuide.md)：Storage Type、Logical Type、Input Type和Display Format。
- [字段联动配置](user-guide/LinkageConfig.md)：关联选择、级联和联动过滤。
- [数据权限操作手册](user-guide/DataPermissionUserGuide.md)：资源、归属、策略、授权和验证。
- [组织管理使用说明](user-guide/OrganizationManagementUserGuide.md)：组织、人员、岗位、任职和同步记录。

## 开发

- [平台工程架构指南](engineering/PlatformEngineeringGuide.md)：后端边界、事务、权限、Metadata和测试原则。
- [项目结构说明](engineering/ProjectStructureGuide.md)：目录、领域入口和“我要改什么”。
- [生产代码文件与方法说明](engineering/CodeReferenceGuide.md)：逐个生产文件说明职责、使用时机、命名方法和扩展注意事项。
- [前端架构指南](engineering/FrontendArchitectureGuide.md)：页面类型、查询、Toolbar、组件和Theme。
- [扩展开发指南](engineering/ExtensionDevelopmentGuide.md)：新增模块、低代码、权限、数据权限和Integration扩展流程。

## 部署与运行

- [平台部署运维指南](operations/PlatformOperationsGuide.md)：配置、Compose、Migration、TLS、备份、健康检查和排错。

## 维护规则

- 用户操作写入`user-guide/`，工程规则写入`engineering/`，部署运行写入`operations/`。
- 临时分析、原始响应、截图、实现记录和个人环境资料不进入tracked docs。
- 文档只描述当前系统；变更实现时同步更新对应长期指南。
- 相对链接、目录结构和空文档由`make docs-check`检查。
