# CHNHCM-039 HR 服务归属报表

「报表 → HR 服务归属」回答指定日期哪些任职由哪个范围服务，以及这些任职涉及多少人。X06 持有报告定义、发布快照和导出记录。M04 持有关系及任期原件，M02 持有目录，X03 判定办理人当前获授的动作和范围。319 采用 144 第 4 节的报表条款及第 5 节相应验收条件。[144 按用途使用归属](../m02/144-business-unit-and-hr-management-area.md#m02-br-146) · [319 三轮方案评审](https://github.com/jacksonlee411/CHNHCM-P/blob/6a37596563e28c2dbd43d5ab682af4d8bec7db1d/docs/verification/319-hr-service-transfer-plan-review.md) · [本批授权与后续实测](https://github.com/jacksonlee411/CHNHCM-P/issues/124)

<a id="report-population"></a>

## 1 报告日期、范围和人数

报告按报告日有效的实际任期取数。每份任职的业务管理单元取该任职当日实际采用的 BU。服务归属取同一任职在该日的有效例外，未命中例外时沿用当日工作关系的基础归属。当日两者均无有效归属时单列「未登记」。直接归上层与归子范围分别保留稳定身份和来源。部门转 BU 和服务范围改名均可沿原号查回当时依据。

X06 调用 M04 的 `HRServiceReportTerms` 读取报告日有效的人员、工作关系和任期，包含尚未指派服务范围的任期。逐份保留任职采用的 BU、当日任职来源版本、创设动作号及该动作修订。原采用的 BU 为空时保留空值，该任期不命中指定 BU 的筛选。[M04 任期清单合同](https://github.com/jacksonlee411/CHNHCM-P/blob/bab3688283ead44d82bb54b43909ee38fad68564/internal/contexts/staffing/public/hr_service_report.go)

全部源页和逐份 `HRServiceAt` 读取使用同一事务快照。清单每页请求 1–200 份，首个游标为空，下一页用上一源页最后一份任期号。整页均无权时仍按此游标继续，直到源页短于请求页长。用清单上的关系号、任期号和同一报告日读取实际归属，`employment` 和 `assignment` 保留归属原记录、修订及目录修订，只有 `unregistered` 可将获权任职计入「未登记」。任一源页或归属查询失败时报告取数失败，已读取的部分不发布。[按日归属合同](https://github.com/jacksonlee411/CHNHCM-P/blob/bab3688283ead44d82bb54b43909ee38fad68564/internal/contexts/staffing/public/hr_service.go) · [任期分页实现](https://github.com/jacksonlee411/CHNHCM-P/blob/bab3688283ead44d82bb54b43909ee38fad68564/internal/contexts/staffing/infra/postgres/hr_service_report.go)

先按获权范围和查询条件选任职，再跨全部源页分别按任期号和人员号去重。验收可将源页长设为一份，第一页为无权任期，随后两页分别为同一合成人直归华东的主岗和归上海子范围的兼岗。华东含子范围应得两份任职、一人，仅含上层直归应得一份任职、一人。另一位对照人员只有一岗，部门转乙、任职仍采用甲且直归总部。同一报告日有权查看两边时，将报告限定为此人，「甲 × 总部」应得一份任职、一人，「乙 × 总部」应得零份、零人。[M04 同日状态与统计](../../adr/106-same-day-personnel-actions-and-daily-state.md) · [M02 目录身份](../m02/038-hr-management-area-catalog.md#catalog-identity)

<a id="report-access"></a>

## 2 日常与历史统计授权

X06 在枚举任期前调用 `HRServiceReportEntryAllowed` 核当前企业及本次输出动作。日常模式将该接口的 `reportDay` 留空，专门按报告日统计时传报告日，同时核 `hrservice.report.bydate`。报告没有匹配行也要先核入口。汇总、明细、旧快照回看、导出和下载各自使用 `hrservice.report.` 下对应的 `summary`、`detail`、`original`、`export` 和 `download`。[X03 报表职责合同](https://github.com/jacksonlee411/CHNHCM-P/blob/5998368c2ef2a715d4180f49d79c9eeedc1f520a/docs/specs/x03/028-local-account-and-authorization.md#hr-service-access)

日常报表按服务端办理日用 `HRServiceReportTermAt` 复核同一任期，再取该任期今日的 `HRServiceAt`。今日已登记时，用 `HRServiceAllowed` 核今日归属和本次动作，`ReferenceDay` 留空。获准后按报告日原件分组，报告日尚未登记的可计入「未登记」。今日无有效任期时，旧归属不能充当今日的可见依据。专门按报告日统计时，对报告日实际匹配获授范围的任期核相应输出权，`ReferenceDay` 填报告日。移交出旧中心的员工由此退出旧中心的日常合计，获专门职责的统计员仍可按旧报告日统计。[M04 办理日任期查询](https://github.com/jacksonlee411/CHNHCM-P/blob/7c3b1d32c8fe0c1b16eaefaef418deed472529e7/internal/contexts/staffing/public/hr_service_report.go) · [144 移交与披露用例](../m02/144-business-unit-and-hr-management-area.md#m02-ac-144)

今日有效且 M04 明确返回 `unregistered` 时，日常模式调用 `UnregisteredHRServiceReportAllowed`。传同一工作关系、任期及原修订，连同 M04 的人员、用人单位、办理日部门和职级构造当日 `QueryTerm`。X03 同时核该任期的 `employment.read`、任职安排及任职依据字段，以及覆盖该人员、用人单位或企业的本次报告职责。获准后仍按报告日原件分组。仅获授具名 HR 服务范围时，这一行不进入结果。M04 取数失败应中止查询。[F 的未登记任期调用约定](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7536125986)

发布快照使用 `hrservice.report.publish`。除入口判权外，对每份纳入的真实任期按同一发布动作核验，要求同一可见范围同时具备 `servicePublication` 读写权及 `serviceCount` 汇总读权。仅有汇总或旧快照回看权的经办人即使发布空结果也应被拒绝。发布检查、快照及成功回执在同一写事务完成，被拒提交按请求号查回的快照和成功回执均为零份。[X03 发布接口](https://github.com/jacksonlee411/CHNHCM-P/blob/febfb552026bbcda59f6d32f0a2fdb66abe56372/internal/contexts/access/public/hr_service.go)

发布时固定报告日期、指标版本、筛选条件、任职采用的 BU 及服务归属的来源身份与修订。报告回看和下钻按该次采用的原件及当前授权办理。权利收窄后，按原来源重新计算可见合计，或拒绝读取。仅获汇总者可以读取获准的合计，不能取名单或文件。导出记录绑定报告及导出用途；凭旧快照号、明细号、导出号或下载号重新进入均重新判权。旧文件含已撤权数据时拒绝下载。[X06 快照、导出和原件](../../architecture/target/modules/x06.md)
