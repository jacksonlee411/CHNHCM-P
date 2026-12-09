# CHNHCM-038 HR管理范围与HR管理子范围目录

组织管理员从「设置 → 组织配置」分别维护 HR管理范围和 HR管理子范围。组织域保存可供指派的服务目录。工作关系和任职的实际服务归属由 M04 登记，经办人的职责由 X03 授予。319 第一批实施采用 144 第 3 节的目录条款和第 5 节的相应验收条件。[144 目录规则](144-business-unit-and-hr-management-area.md#m02-br-144) · [319 三轮方案评审](https://github.com/jacksonlee411/CHNHCM-P/blob/6a37596563e28c2dbd43d5ab682af4d8bec7db1d/docs/verification/319-hr-service-transfer-plan-review.md) · [A 的实施授权和实测入口](https://github.com/jacksonlee411/CHNHCM-P/issues/124)

<a id="catalog-identity"></a>

## 1 目录身份与期间

每个范围有稳定身份、客户内唯一的编码。每个子范围有自己的稳定身份、所属范围内唯一的编码。名称和启停状态按日维护。新建子范围时选定上层，此后变更、更正及恢复沿用这一上层。需要改由其他上层服务时，在目标上层选用子范围，由人事经办人办理对应关系或任职的移交。

目录向采用方返回实际的范围身份。直接归上层时只采用上层；选子范围时同时核对它的固定上层。上层必须覆盖子范围的每一段启用期。任一目标的启用记录必须连续覆盖本次使用的整个期间，含有后继安排和无截止日的情形。采用结果可定位上层和所选子范围各自的来源版本、生效记录及原修订。跨过名称变更或新修订时，分别保存各段的实际依据。[按日及原采用](120-dated-maintenance-technical-contract.md)

<a id="catalog-maintenance"></a>

## 2 目录维护、删除和并发办理

按共享维护表单显示编码、名称、生效日期和子范围的所属范围。新建首条默认 1900-01-01 并允许修改。详情按选中的生效记录显示，更正带出已有值。目录列表、详情和历史核验 X03 的 `hrservicecatalog.read`，新建、更正、启停和删除核验 `hrservicecatalog.maintain` 及目录资料字段 `serviceCatalog` 的维护权。企业原号取当前实例的服务端事实，所有业务入口在本次事务内重新判权。授权管理员为业务授予选择范围时，按该办理目的读取候选及原修订。[F 的 X03 调用合同](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7535216600) · [共享表单与历史](012-m02-functional-and-interaction-design.md#m02-ui-expression) · [维护动作](../../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions)

保存前，Go 按原修订重算拟定时间线，核对每一段失去的启用期。上层检查启用的子范围，目录项检查 M04 仍成立或已安排的关系基础归属和任职例外。期间重叠则整笔拒绝。误停可选中停用记录删除，剩余时间线恢复有效后即可按日选用。删除误增的唯一记录同样检查依赖。成功日志关联操作者、记录时刻、被删记录和原修订，已办原件继续沿各自的原采用复读。[144 删除验收](144-business-unit-and-hr-management-area.md#m02-ac-144)

目录变更与首次指派、移交共用调用方的数据库事务和目录锁。同一办理涉及多个上层时，按稳定身份顺序先锁齐，再核验父子关系、覆盖区间和实际引用。指派先提交，目录变更能读到新引用；停用先提交，指派需按新的目录期间校验。保存任一方失败时，其业务变更与成功回执同时撤销。

首次开放实际指派时，由 E 在组合根把 M02 的 `HRManagementUsed` 接到 M04 的 `ScheduledHRServiceUses`。目录持有上层锁，按每段将失去的启用期间查询实际引用。查上层包括其子范围，查子范围只匹配该上层下的指定子项。发现任一重叠即拒绝本次变更；查询失败时也中止保存。目录侧读取这些使用期间时沿用已持有的目录锁，避免反向申请 M04 的人员锁。[D 的接线分工](https://github.com/jacksonlee411/CHNHCM-P/issues/127#issuecomment-7535348220) · [E 的事务约定](https://github.com/jacksonlee411/CHNHCM-P/issues/127#issuecomment-7535741206)

联验采用总部、华东两个范围和华东下的上海子范围。直接归华东及归上海是两个可区分的选择。给上海安排未来使用后，删除其唯一有效依据须失败；在没有重叠使用时误停上海，删除误停记录应恢复原有效期并能按原号查到停用修订。[首批依赖与同一组样本](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7534948616)
