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

日常查询先根据办理人今日能读取的实际任职裁剪样本，再计算报告日的归属。专门获授「按报告日服务范围统计」时，按报告日归属匹配当前仍有效的统计职责。旧中心今天已移出一人时，该人退出其日常查询、明细与总数；获专门历史统计汇总权者按旧报告日可计入该人。每次分别核验汇总、下钻、发布、导出和下载所需的动作、范围及字段。[144 移交与披露用例](../m02/144-business-unit-and-hr-management-area.md#m02-ac-144)

X06 将同一任期的实际归属交 X03 判定。日常模式传办理日事实并将 `ReferenceDay` 留空，按报告日统计时填写报告日，传该日事实。在 `hrservice.report.` 动作下，汇总、明细、旧快照原件、导出和下载分别对应 `summary`、`detail`、`original`、`export` 和 `download`。新快照在发布事务内核验发布权及所含数据范围。[F 的调用约定](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7535677169)

发布时固定报告日期、指标版本、筛选条件、任职采用的 BU 及服务归属的来源身份与修订。报告回看和下钻按该次采用的原件及当前授权办理。权利收窄后，按原来源重新计算可见合计，或拒绝读取。仅获汇总者可以读取获准的合计，不能取名单或文件。导出记录绑定报告及导出用途；凭旧快照号、明细号、导出号或下载号重新进入均重新判权。旧文件含已撤权数据时拒绝下载。[X06 快照、导出和原件](../../architecture/target/modules/x06.md)
