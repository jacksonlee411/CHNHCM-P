# CHNHCM-408 第一阶段目录维护复验

2026-12-01，wt-dev-e。在上次第一阶段验收提交 `49b9abc` 上重新从正常菜单、保存回执和历史来源核对三类目录。两次产品整改为 `e80b178`、`49053ab440749abf0388fe35182f946edfbd82e1`，末轮实测后者。第一阶段 3/3 通过，末轮未发现新增问题。[408 计划](../archive/plans/408-catalog-maintenance.md) · [首次验收](408-catalog-maintenance-phase1.md) · [213 管理员维护](../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions)

开始时工作区、未跟踪文件和 stash 均为空。获取远端引用后，固定分支 `origin/wt-dev-e` 的 `35fc1ef` 与 `origin/main` 的 `1569e74` 均已在本地基线祖先链中，原有本地提交完整保留。对象预期取自 505、201 和 213，共用详情、日志及按日字段沿用 012、120、121。[个人地址类型](../specs/m01/505-personal-profile-contract.md#profile-address-types) · [地理目录](../specs/m02/201-country-region-geo-area-and-location-maintenance-contract.md#m02-br-208)

## 1 各轮发现、修正及复验

| 轮次与经办路径 | 首败或发现 | 修正后可独立核对的结果 |
| --- | --- | --- |
| 一　从 4497 的 AG、110105 打开已删原件，再到直接前版选同一记录 | 两份原件均缺删除前的操作者与记录时刻，原定 2098-12-16 的标识消失。区划路径中本级节点指向删除后的来源。 | Go 用这次删除所指向的记录、修订和直接前版还原原件。删除动作仍有自己的日志。删除源与直接前版中的原记录摘要、日期标识、区划原路径逐项相同。[国家](../../internal/contexts/organization/application/country/reads.go) · [区划](../../internal/contexts/organization/application/geoarea/reads.go) |
| 一　以现行、历史字段权限不同的角色选未来目录记录，再开「新增记录」或停用 | 表单默认值使用了现行记录的字段权限，选中的未来记录可能带出受限名称，日期受限时仍可取得维护日期范围。仅现行查询的角色读本记录时也会丢失操作摘要。 | 实际角色分别收窄历史名称、日期，核对两类 Go 接口、表单及动作菜单。名称受限时表单省去名称。日期受限时无新增和停用日期范围。另用只可查询现行资料的角色从正常菜单读取该记录摘要，访问历史来源返回 403。[真实库字段用例](../../internal/bootstrap/country200_integration_test.go) · [区划用例](../../internal/bootstrap/geoarea203_integration_test.go) |
| 二　地址类型删除停用，切断成功响应，返回列表。另一会话改名并调序，再从列表「查回结果」 | 基线停在列表。原经办失去维护权但保留读权，按原提交重送已成功删除也返回 403。 | 列表、刷新及重新定位均使用回执中的项和修订。先打开删除当时的只读原件，再看被删停用原件，浏览器后退回到发起控件。Go 在提交锁内先核验原经办与现行读权，新办理另验维护权。重复提交返回原修订，失去目录读权无法查回。[地址类型详情](../../apps/web/src/features/personnel/AddressTypes.tsx) · [回执与重送](../../internal/bootstrap/person_address_type_upgrade_integration_test.go) |
| 三　地址类型用 1899-12-31 往首日 1900-01-01 前安排停用，再输入合法的未来日 | Go 拒绝了非法日期，页面出现提示但焦点未回日期栏。保存未来停用成功，时间轴仍选首日。 | 错误回焦停用生效日，草稿可继续改，提交前修订不变。保存 2099-06-01 后自动选中该停用日，可用键盘返回首日。桌面、短视口与原生 200% 均复验。[表单](../../apps/web/src/features/personnel/AddressTypeEditor.tsx) · [三种视口回归](../../tests/e2e/personnel-address-types.spec.ts) |
| 四　保留未来停用日只更正排序，另从正在保存的新增表单返回列表 | 排序已保存为 6，所选日期跳回 1900-01-01。新增已被 Go 接受，回包在返回列表后抵达，旧表单仍导航并清除了查回入口。 | 独立更正保留选中日期。已离开的表单收到迟到回包后，列表仍可按原提交打开当时的项与修订。实际延迟成功响应、从页面确认离开，再放行响应复现并复测。五项地址类型候选构建用例通过。[正常入口与回包测试](../../tests/e2e/personnel-address-types.spec.ts) |
| 五　最终产品构建 | 按下表逐项重走三类，使用同构建地点详情核对共用时间轴、变更日志、失权与已办地址的原采用。 | 误增删除只针对选中记录，取消零写入，后继独立资料和原采用可回读。末轮各受测角色和路径未发现新增问题。[同构建地理联动](../../tests/e2e/geography205-joint.spec.ts) · [地点资料与历史](../../tests/e2e/location204.spec.ts) |

## 2 三类复验矩阵

| 406 类型键与正常菜单 | 固定样本与复查结果 |
| --- | --- |
| `addrtype`　设置 → 人员配置 → 地址类型 | 管理员可从 P408-CATALOG 的变更日志读删除修订和被删停用原件，旧修订显示留存的操作者标识。专属库给查询账号目录读权后，从正常菜单直达被删停用原修订，维护为 403 且修订未变。收回读权后同一原件为 403，页面清除内容。另验原号重送、过期修订冲突及旧住址的原名称和采用修订。固定环境按既有权限，只有人员资料读权的查询账号访问本目录返回 403。[4497 地址类型原件](http://127.0.0.1:4497/settings/personnel/address-types/4651e709-539a-4a7d-bf89-4bda41bc7e0b?tab=history&revision=40c006ee-cbc7-4b29-8d39-2286c62cdcc2) |
| `country`　设置 → 基础资料 → 国家/地区 | AG 的未来显示资料已删，管理员与查询者可回读同一只读原件。原保存的北京时间为 2026-12-01 13:40:04，删除为 13:40:05，原始时间精度保留。固定来源首条保留，误增逐条删除，现行与新采用按当日资格判断。[4497 国家原件](http://127.0.0.1:4497/settings/basic-data/country-regions/4c2976cd-6180-5263-a1a4-f94c8e836a83?sourceVersion=d56a6280-9038-4026-b249-8b4cd2f6d702&selectedRecordId=444cc4c7-7b5e-4dfa-b418-a2e5d33a9d08) |
| `geo`　设置 → 基础资料 → 行政区划 | 110105 的已删停用原件保持当时的区划路径和日期。原保存北京时间 2026-12-01 13:40:07，删除为 13:40:08。另按 09007 的旧来源检验误停后的独立更名，见下表。区划及地址分区仍可按级别、性质及上级查到，历史地点地址沿原采用读取。[4497 区划原件](http://127.0.0.1:4497/settings/basic-data/geo-areas/c098a52f-19fa-5acc-a41d-cee80ff125ce?sourceVersion=14bf7a66-364b-4898-ad3b-3e92ddfeb09b&selectedRecordId=841c9dcf-e218-486b-b974-7138a035edca) |

两处手工环境保留用户办理。4497 的 09007 在本轮开始时的现行来源为 `c622fd9c-4821-49be-b13d-264df8acde4b`，时间轴为 1900-01-01、2026-11-30。直接把首次验收的四个日期当成现行条件会导致样本定位失败。经现行与旧来源分别核对，12 月的两笔仍可从首次验收时的来源读取。破坏性步骤在首次验收备份恢复的专属副本进行，当前固定环境只读核对。查询账号打开同一来源与记录，可见 16 日停用原修订 `17d9de94-bb94-470a-b2e9-fafc0d7aadec`。[4497 的 09007 历史原件](http://127.0.0.1:4497/settings/basic-data/geo-areas/23281a08-6714-533b-a502-60e033fee7a3?sourceVersion=0ad03532-ccb0-4946-8694-de3a8e650d70&selectedRecordId=929f8000-edda-4c7d-9543-fb609296a621)

| 副本业务日 | 删除 16 日误停之前 | 删除之后 |
| --- | --- | --- |
| 2026-12-16 | 連江縣已停用，无法新选 | 可选連江縣，回到 11 月 30 日资料 |
| 2026-12-17 | 可选連江縣1 | 仍可选連江縣1，后继身份 `97fa847b-83db-4f0d-9384-9c507cd5a3c7` 未变 |

## 3 最终检查与环境

- 干净产品提交 `49053ab` 运行 `make check` 通过，包含 `make docs` 的 217 个治理测试、`make boundaries` 的 877 个 Go 文件和 196 个静态 SQL 源文件、生成物一致性、Go 测试与 vet、TypeScript 检查及 `git diff --check`。复验文档登记与目录在交付前复检。[Makefile](../../Makefile)
- 按变更范围运行 `make integration`，11 个真实 PostgreSQL 用例通过。其中 4 项核对个人地址类型与住址采用，7 项覆盖旧库升级、误停删除、并发与回执、国家重启及 3,630 条区划。两个 Go 测试包分别用时 61.907 秒和 426.591 秒。[人员集成](../../tests/integration/personnel_address_type_test.go) · [升级与删除](../../internal/bootstrap/person_address_type_upgrade_integration_test.go) · [国家](../../internal/bootstrap/country200_integration_test.go) · [区划](../../internal/bootstrap/geoarea203_integration_test.go)
- 最终固定构建在专属环境运行 `make smoke`，49/49 通过，Playwright 用时 7.9 分钟。国家 7 项、区划 13 项、三类地理联动 1 项、地点 23 项、地址类型 5 项。含目录更名停选、响应丢失、旧地址采用、权限变化、列表返回与键盘定位。前轮四份文件 25/25 与最后两项地址回归首败分别记载，计数未相加。[国家](../../tests/e2e/country200.spec.ts) · [区划](../../tests/e2e/geoarea203.spec.ts) · [地点](../../tests/e2e/location204.spec.ts) · [地址类型](../../tests/e2e/personnel-address-types.spec.ts)

两处固定库切换前均为 00071。本次原地替换 API 与 Web。先保存旧构建与完整数据库，两份备份均在专属 PostgreSQL 实际恢复，各有 3,630 个区划。替换时暂停本环境服务、再次备份，再比较所有应用 schema 与 public 的 245 张表。每库切换前后逐表行数及全行内容校验值相同。两处均核对运行中的 API 及用户 HTTP 地址实际返回的 5 个 Web 文件。API 的 SHA-256 为 `d6a0552890e71b27fca7b8a8756320e6bdf16369133a386568ee7bb146d26150`，Web 首页为 `3068d21b1a49c3dcb2e27b306db5190ed6fb26bf15ebf62101f1f94be250884d`。[003 环境更新](../adr/003-implementation-stages.md#acceptance-environment-update)

| 固定环境 | 用户地址实测 |
| --- | --- |
| [t03-first-e 4496](http://127.0.0.1:4496)，API 8496，DB 54496 | 管理员从正常菜单读取居住地址、AG 与 09007。查询账号按原权读取地理目录，目录未授予的删除动作不可用。 |
| [details-407-e 4497](http://127.0.0.1:4497)，API 8497，DB 54497 | 管理员及查询账号从正常菜单检查获权对象。再从第 2 节原件链接回读，比较删除日志时刻和删除前记录时刻，并复查 09007 的现行和旧来源。 |

普通模式实测 1440×900、DPR 1，详情正文可用高度 772 CSS px。关键流程在有界面 Chromium 从实际 1280×900、DPR 1 通过原生快捷键放大至 200%，内视口 640×450、DPR 2。4497 地址类型、国家、区划详情分别可滚动 119、449、563 CSS px，实测横向溢出均为 0。用键盘聚焦正文，End 到底、Ctrl+Home 回顶，菜单及日期均可操作。地址类型从原件返回能回焦发起控件。旧构建、库备份、切换校验和实页复验记录收在本机私有验收目录 `~/.local/state/chnhcm-acceptance/408-stage1-review-n437ihrw`。两个固定环境和备份继续由 wt-dev-e 负责，用户验收结束或下次更新时复查。专属环境的容器、网络和卷已回收。[012 实页验收](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-viewport-matrix)

408 第一阶段按上述三类与关联流程复验完成。第二阶段的五类职务基础目录及第三至第五阶段按原计划接续。407 的 45 类沿用其归档构建的验收记录。[后续阶段与完成条件](../archive/plans/408-catalog-maintenance.md) · [407 归档验收](407-detail-templates-phase3.md)
