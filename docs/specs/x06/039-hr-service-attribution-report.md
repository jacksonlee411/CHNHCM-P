# CHNHCM-039 HR 服务归属报表

「报表 → HR 服务归属」回答指定日期哪些任职由哪个范围服务，以及这些任职涉及多少人。X06 持有报告定义、发布快照和导出记录。M04 持有关系及任期原件，M02 持有目录，X03 判定办理人当前获授的动作和范围。319 采用 144 第 4 节的报表条款及第 5 节相应验收条件。[144 按用途使用归属](../m02/144-business-unit-and-hr-management-area.md#m02-br-146) · [319 三轮方案评审](https://github.com/jacksonlee411/CHNHCM-P/blob/6a37596563e28c2dbd43d5ab682af4d8bec7db1d/docs/verification/319-hr-service-transfer-plan-review.md) · [本批授权与后续实测](https://github.com/jacksonlee411/CHNHCM-P/issues/124)

<a id="report-population"></a>

## 1 报告日期、范围和人数

报告按报告日有效的实际任期取数。每份任职的业务管理单元取该任职当日实际采用的 BU。服务归属取同一任职在该日的有效例外，未命中例外时沿用当日工作关系的基础归属。当日两者均无有效归属时单列「未登记」。直接归上层与归子范围分别保留稳定身份和来源。部门转 BU 和服务范围改名均可沿原号查回当时依据。

X06 调用 M04 的 `HRServiceReportTerms` 读取报告日有效的人员、工作关系和任期，包含尚未指派服务范围的任期。逐份保留任职采用的 BU、当日任职来源版本、创设动作号及该动作修订。原采用的 BU 为空时保留空值，该任期不命中指定 BU 的筛选。[M04 任期清单合同](https://github.com/jacksonlee411/CHNHCM-P/blob/bab3688283ead44d82bb54b43909ee38fad68564/internal/contexts/staffing/public/hr_service_report.go)

全部源页和逐份 `HRServiceAt` 读取使用同一事务快照。清单每页请求 1–200 份，首个游标为空，下一页用上一源页最后一份任期号。整页均无权时仍按此游标继续，直到源页短于请求页长。用清单上的关系号、任期号和同一报告日读取实际归属。只有 M04 明确返回 `unregistered` 才可将获权任职计入「未登记」。任一源页、归属或其目录采用查询失败时报告取数失败，已读取的部分不发布。[按日归属取数](https://github.com/jacksonlee411/CHNHCM-P/blob/3b6d2f2781ef153093668a93d31f92387b940e49/internal/contexts/staffing/infra/postgres/hr_service_sources.go) · [任期分页实现](https://github.com/jacksonlee411/CHNHCM-P/blob/bab3688283ead44d82bb54b43909ee38fad68564/internal/contexts/staffing/infra/postgres/hr_service_report.go)

对已登记的任期，快照保留 M04 归属的发布版本（`sourceVersion`）、原记录号（`recordId`）及修订（`revision`）。`employment` 取工作关系基础归属的版本，`assignment` 取任期例外的版本。上层及实际采用的子范围分别保留报告日采用的目录身份、名称、来源版本、记录号和修订。直接归上层时子范围留空。[M04 归属及目录原件字段](https://github.com/jacksonlee411/CHNHCM-P/blob/3b6d2f2781ef153093668a93d31f92387b940e49/internal/contexts/staffing/public/hr_service.go)

先按获权范围和查询条件选任职，再跨全部源页分别按任期号和人员号去重。验收可将源页长设为一份，第一页为无权任期，随后两页分别为同一合成人直归华东的主岗和归上海子范围的兼岗。华东含子范围应得两份任职、一人，仅含上层直归应得一份任职、一人。另一位对照人员只有一岗，部门转乙、任职仍采用甲且直归总部。同一报告日有权查看两边时，将报告限定为此人，「甲 × 总部」应得一份任职、一人，「乙 × 总部」应得零份、零人。[M04 同日状态与统计](../../adr/106-same-day-personnel-actions-and-daily-state.md) · [M02 目录身份](../m02/038-hr-management-area-catalog.md#catalog-identity)

<a id="report-access"></a>

## 2 日常与历史统计授权

X06 在枚举报告行前调用 `HRServiceReportEntryAllowed` 核当前企业及本次输出动作。日常模式将该接口的 `reportDay` 留空。专门按报告日统计时传报告日，输出动作与 `hrservice.report.bydate` 须覆盖同一服务范围。报告没有匹配行也要先核入口。汇总、明细、旧快照回看、导出和下载各自使用 `hrservice.report.` 下对应的 `summary`、`detail`、`original`、`export` 和 `download`。[X03 报表职责合同](https://github.com/jacksonlee411/CHNHCM-P/blob/ce8acdaaf02f8f98d31aaf1e3026268bdce54543/docs/specs/x03/028-local-account-and-authorization.md#hr-service-access)

日常报表按服务端办理日用 `HRServiceReportTermAt` 复核同一任期，再取该任期今日的 `HRServiceAt`。今日已登记时，用 `HRServiceAllowed` 核今日归属和本次动作，`ReferenceDay` 留空。获准后按报告日原件分组，报告日尚未登记的可计入「未登记」。今日无有效任期时，旧归属不能充当今日的可见依据。专门按报告日统计时，对报告日实际匹配获授范围的任期核相应输出权，`ReferenceDay` 填报告日。移交出旧中心的员工由此退出旧中心的日常合计，获专门职责的统计员仍可按旧报告日统计。[M04 办理日任期查询](https://github.com/jacksonlee411/CHNHCM-P/blob/7c3b1d32c8fe0c1b16eaefaef418deed472529e7/internal/contexts/staffing/public/hr_service_report.go) · [144 移交与披露用例](../m02/144-business-unit-and-hr-management-area.md#m02-ac-144)

今日有效且 M04 明确返回 `unregistered` 时，日常模式调用 `UnregisteredHRServiceReportAllowed`。传同一工作关系、任期及原修订，连同 M04 的人员、用人单位、办理日部门和职级构造当日 `QueryTerm`。X03 同时核该任期的 `employment.read`、任职安排及任职依据字段，以及覆盖该人员、用人单位或企业的本次报告职责。获准后仍按报告日原件分组。仅获授具名 HR 服务范围时，这一行不进入结果。M04 取数失败应中止查询。[F 的未登记任期调用约定](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7536125986)

发布快照使用 `hrservice.report.publish`。即使筛选结果为空，入口也要能证明 `servicePublication` 的发布读写权与 `serviceCount` 的汇总读权覆盖共同范围。日常模式下，若发布限某人、汇总限某用人单位，可在写事务内用 `HRServiceReportTermAt` 和 `HRServiceAt` 取同一份办理日有效且明确未登记的任期，经 `HRServiceReportEntryAllowed(..., terms...)` 交 X03 核原任职读权及两项职责。该任期须同时属于获授的人员和用人单位。分别取自两份任期的人员、用人单位不能证明交集。[X03 发布入口](https://github.com/jacksonlee411/CHNHCM-P/blob/ce8acdaaf02f8f98d31aaf1e3026268bdce54543/internal/contexts/access/public/hr_service.go) · [M04 指定日任期原件](https://github.com/jacksonlee411/CHNHCM-P/issues/127#issuecomment-7536408046)

零任职快照在同一发布事务内保存 X03 返回的全部原范围和查询条件。具名范围分别保存直归上层、上层含子范围或指定子范围的身份；日常的人员与用人单位交集保留同一份任期、人员和用人单位号。按号重开、读名单、生成导出和下载时，分别用本次动作复核全部原范围。交叉职责重新从 M04 读取同一任期的办理日原件，依赖失效时拒绝办理并保留原回执。另一位经办人有相同范围的相应用途时可以读原件。[X03 原范围合同](../x03/028-local-account-and-authorization.md) · [F 的接口与实库对照](https://github.com/jacksonlee411/CHNHCM-P/issues/124#issuecomment-7545438238)

用于证明交集的任期不自动计入报告。每份纳入的任期均须命中报告筛选，并通过同一发布动作的逐份判权。专门按报告日服务范围发布时，发布、汇总及按报告日统计三项职责须在报告日的服务范围相交，办理日的未登记任期不能替代这项检查。发布检查、快照及成功回执在同一写事务完成。授权通过但筛选结果为空时，按成功请求号应查到一份零任职、零人的快照和一份成功回执。无交集或无法证明交集时拒绝发布，两者均为零份。[F 的修订与用例](https://github.com/jacksonlee411/CHNHCM-P/issues/128#issuecomment-7536451338)

发布时固定报告日期、指标版本、筛选条件、任职采用的 BU 及服务归属的来源身份与修订。报告回看和下钻按该次采用的原件及当前授权办理。权利收窄后，按原来源重新计算可见合计，或拒绝读取。仅获汇总者可以读取获准的合计，不能取名单或文件。导出记录绑定报告及导出用途；凭旧快照号、明细号、导出号或下载号重新进入均重新判权。旧文件含已撤权数据时拒绝下载。[X06 快照、导出和原件](../../architecture/target/modules/x06.md)

办理人可在「报表 → HR 服务归属」按发布请求号查回快照，按导出请求号查回导出号。同一实例、同一经办人按原号和相同条件重试时沿用原件。发布或导出已经成功但响应丢失、之后只撤办理权时，分别核当前原件读权或下载权；条件或用途改变时须发起新请求。旧文件下载逐份复核快照采用的任期及当前用途。切回标签页、刷新与浏览器返回时，重新取数后再显示获权结果。查询职责撤销后清除原受限条件。[共享办理回执规则](../m02/012-m02-functional-and-interaction-design.md#m02-ui-actions) · [报告查询与原件接口](../../../api/openapi.yaml)

与薪酬核定、工资原行联验时，先核对同一工作关系和具体任期。报告侧按发布请求号查回快照号，再查该任期实际入选的报告日及所用归属修订。获准的快照名单和单份任期原件都显示该快照的报告日，包括仅有原件、下钻和相应按日范围的经办人。薪酬侧按其制度业务日及工资期读原行。报告仍按自身报告日取数，并核本次报告用途的权限。[同一任期的报告与工资联验约定](https://github.com/jacksonlee411/CHNHCM-P/issues/124#issuecomment-7535431726)

返回查询时，人员和范围条件随同一经办人的当前登录会话恢复。仅增授其他用途、撤销重复覆盖的职责或得到零份任职，均可保留仍获权的查询。若原用途或范围发生收窄，重新核本次用途；具名范围从报告日目录按身份或名称解析。名称匹配多个范围或子范围时，每个匹配对象均须通过 X03 对原用途的核验。日常统计未登记任职还要核该任期当日的任职读权。撤去同一用人单位的重复汇总职责后可以保留零行查询，撤去该人员唯一任期读权后须清除原受限条件。无权的原视图和受限条件随之清除，剩余的查询用途由经办人自行选择。全范围查询中，原作用途的同一上层整棵授权继续覆盖被撤的本级或子范围授权时，零任职和有任职的查询均保留筛选。日期尚未填完时可以继续修改，并可按号查回获权的原件；名单和发布在日期有效后办理。

同一经办人遇到发布或导出响应中断时，页面自动按原号查回一次。暂时不能确定结果时可以稍后手动查回，或用原号、原条件精确重送。经办人更换条件前须先确认该笔结果。本人查回未见成功回执时，可带当前登录的防伪标识确认该原号。Go 与原提交争用同一笔终态，已成功的按现权查回，尚未提交的在事务中封存。即使迟到的原正文随后到达，封存也持续生效。普通按号查询保持只读。首次封存须有本次发布或导出的办理权。只保留对应原件读权或下载权时，可以核对本人已办或已封存的原号。两项用途全部收回后，确认和重送都按现权拒绝。
