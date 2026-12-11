# CHNHCM-321 第 1 批 M04 任期来源实测

## 1 范围和实际构建

2026-12-11，ThinkPad P53 的 E 固定树 `wt-dev-e` 以派工主线 `96be6916ba2858ae9cf41844fdb0fdb56169c27c` 为产品基线。实际固定构建 `4afe5396a6ae140223f7e54b78ba1dca31826a67` 仅增加规格和方案证据，产品代码与派工主线相同。方案受评 `5f34911d`，三轮通过后由 D 在 #146 采纳。用自己的合成临时 profile `e146-m04-proof`，Web 4621、API 8621、PostgreSQL 18.6 在 54621。固定构建清单含 2422 个输入，摘要 `9e1a44d2b5124d6216fb062098082c5bf8eff58741a174e66f4a32af2c32e38b`。本报告仅记录 E 的任期来源和可复读的既有主岗工资采用，C 的新工资资格、兼岗归组差额与 F 的薪资组判权各按自己的原单联验。[M04-BR-015](../specs/m04/506-job-information-records.md#m04-br-015) · [M04-AC-021](../specs/m04/506-job-information-records.md#m04-ac-021) · [技术规格](../specs/m04/403-hire-technical-contract.md#assignment-payroll-source) · [方案三轮](321-m04-assignment-source-plan-review.md) · [D 采纳](https://github.com/jacksonlee411/CHNHCM-P/issues/146#issuecomment-7608217063)

## 2 同一组原号和结果

在 Chromium 140.0.7339.186、1440×900、100% 从「人员」打开新合成人员「321 联验许澄·04」（`P00000004`，`42d39626-c6aa-483f-aa53-fadc543b8fe3`）。关系 `0d0661dd-39c6-4784-8adb-ba7e775bbf05`。从本人办主岗入职，正常进入 0 号「职务信息 → 新增兼岗」。在兼岗办理地点、结束和地点更正，五笔受理均 HTTP 200。没有触碰 4519 的旧样本。桌面用焦点定位后的 Enter 从实际名录开两岗，打开原修订后用浏览器后退核对现行地点。采集的是从 0 号发起新增兼岗后的返回链接，它的选中项为 0 号，未据此断言从历史返回的选中项。

原生 200% 使用有界面 Chromium 实际标签页缩放，1280×900 变为 640×450，设备像素比 2。从原菜单开同一兼岗和原修订，回到现行地点，再由已聚焦的返回链接按 Enter 回到原姓名查询，无整页横向溢出，之后恢复 100%。原生 200% 不重复写入。两档覆盖的是键盘激活与源件复读，不含顺序 Tab 到达、自动还焦到兼岗原行、历史短条或完整滚动矩阵，也不把点击保存计作键盘保存通过。既有返回实现及此前专项仍按其各自候选读 [319 的返回专项](319-staffing-service.md#4-任期服务归属的返回入口)。[HTTP、视口、授权与原号原始摘录](data/321-m04-assignment-source/actual.json)

| 实际原件 | 读回的身份和事实 |
| --- | --- |
| 主岗 | 0 号 `128b7af0-f3d5-4caa-be1f-2ed08103b254`，自 2027-04-01，有效上界为空。更正前后日资料和发布 `cd8dd2bc-300f-488e-9330-0ed2846eaf38` 相同。首聘原办理 `337b0a3d-db49-428f-9334-2e5d7ef86a5d`／`24271dbc-61f2-4a94-88f9-269423377cdb` 仍可读组织及职务原采用，见原始摘录。 |
| 兼岗 | 1 号 `6116d56c-14a9-4f70-ab47-4197d793fa64`，`[2027-04-21, 2027-05-01)`。在准备结束的 05-01 当日，主岗仍有段，兼岗没有。04-20／04-21 实测从无段变有段，04-30 为最后在职日。 |
| S0 尚未排结束 | `360f0139-cdf5-4950-bb26-228194a59f80`。结束和更正后仍能从该原发布查回 05-01 有日段、无止期，不能用今天的止日覆写。 |
| S1 结束已登记、更正前 | `5c514b21-88cb-4749-b599-d921de6aa6d6`。04-22 地点乙，05-01 无日段。原结束办理 `32093550-7995-4f89-abb7-66f01f65e8c6`／`851abf7b-6701-43d6-8e3e-04b858dd2cf0` 中的首个不在职日是 05-01。 |
| S2 更正后 | `f8709b00-ea89-4807-bbf4-ef5815cfd1c6`。04-22 地点丙，05-01 无日段，整任期起止不变。地点动作保留 `6381d3c0-e9c8-4d45-a00e-6a4ca83da660`。R0 `47bfc297-e87c-4cb3-bb14-fc1de069a0f2` 查到原乙，R1 `aa80f67b-38de-4771-b14f-04b64d4566c2` 查到新丙。实际提交记录于北京时间 11:02:56，资料业务日仍是 04-22。 |
| 同一主岗的原试算 | 在兼岗更正前从工资工作台执行一次主岗四月试算，更正后从同一主岗的「试算记录」打开原试算 `b9f4355f-1c26-4cf4-807c-b8770b99d1a7`，行 1 的来源、明细和金额全等，原采用 `83a01867-d7ad-484b-a4c9-929e8e6af54f`。30/30、8,000.00 元，计划支付日 2027-05-10。个人核定 `6fefdbea-64c9-4ee1-ace9-9274bd979512`／`cb036609-6f08-4ba6-aac6-70eaf8a9757d`，归组修订 `de84f25a-aae5-4b4b-a5db-87cc1d8b4f76`，日历修订 `f6569177-13bb-4f9b-8a92-d5ad5a04c6f1` 保留。应付、封存候选和结算回执实查均为零。 |

未把 S0 从原地点修订读回的值误认成 S1。关闭版 S1 从更正前的任期和原结束动作两处对上。结束原单的准确 HTTP 读取在地点更正前。更正后的归档离线核到 S1 与 S2 均采用同一个结束动作和同一结束修订，`assignment_exit` 仍是原号和 05-01，未把此次离线核对当作更正后的 HTTP 再读。把主岗发布误用于兼岗或拿首聘修订查地点原单均得到 404，无原件正文。实装按确切来源读取，不需补 M04 接口或修改产品。

同一隔离实例在试算及复读后，于北京时间 11:05:20 查询 `payroll.payable`、`payroll.settlement_receipt`、`payroll.settlement_candidate` 各自的 `count(*)`，返回 `0|0|0`。临时环境回收后，离线解出同一归档的上述三表及 `payroll.trial`，再次核到三表零行和同号一笔试算。归档只解出表行对照，不回放 SQL、不运行数据库还原。[结束成员及零应付核对](data/321-m04-assignment-source/actual.json)

## 3 现权和复验读法

真实安全管理菜单为独立读者授具名人员识别和具体任期职责。历史另用隔离夹具中的既有 M04 `history` 权，实际历史 GET、撤权结果和书签均走正常应用。M04 的历史不由工资分组权推定。仅撤这项历史权时保留现行任期；再补回历史夹具并从真实安全管理菜单撤兼岗授权时，保持主岗授权不动。核 1440×900 的同一会话和另一个仍获权的控制会话。

| 当前职责 | 兼岗当前／锁定 S1 与 S2／R0 与 R1 | 主岗和控制情况 |
| --- | --- | --- |
| 只授主岗 | 当前、锁定版和原办理均 403，名录只见主岗 | 主岗 200 |
| 同一兼岗获读且具历史 | 当前、两版及两修订均 200，分别可见乙和丙 | 两任期均可从名录进入 |
| 仅撤历史 | 现行 200，锁定版与两修订均 403 | 主岗 200 |
| 恢复历史夹具，再从菜单撤兼岗职责 | 当前、锁定版与两修订均 403，名录只见主岗，旧书签无资料 | 主岗 200，控制读者按旧原号仍 200 |

正常入口是「人员 → 本人任职 → 职务信息／变更日志」，工资读回用「工资 → 工资工作台 → 试算记录」。API 以 `GET /api/v1/assignments/{id}?businessAt=YYYY-MM-DD&sourceVersion={发布}` 对比该任期各日，`GET /api/v1/employment-actions/{id}?adoptedRef={修订}` 读原办理，`GET /api/v1/payroll/trials/{id}` 读原试算。无 `state` 是该日无任职日事实，不等于任期原件已消失。

独立 Go 验证另建同样日期的合成双岗，HTTP 和事务内 Go 对照使用该次同一对任期。真实 PostgreSQL 18.6 运行 `TestAssignmentPaySource321Evidence`，37.484 秒通过。以 `[2027-04-20, 2027-05-02)` 取当前主岗覆盖全窗、兼岗 `[2027-04-21, 2027-05-01)`。不只是取四月总天数。S0 的原取数覆盖 05-01，S1/S2 不覆盖。S0 对当前 `PayCoverageChanged=true`，仅改地点的 S1 为 `false`。过期原版本再更正返回 409，四次发布与原修订链未变。Go 样本是独立复跑，不能把其 UUID 当作第 2 节菜单原号。

若需重放，在固定树将[本次探针](data/321-m04-assignment-source/go-replay.txt)复制到 `.local`，通过 Go overlay 映射成 `internal/bootstrap/assignment_source_probe_integration_test.go`，不加入产品测试入口。以下命令会另建并回收一个测试容器。也可按第 2 节从自己的隔离业务实例建两岗，先办地点乙和兼岗结束，保存同一主岗原试算，再更正为丙，最后按同一原号复读。跨实例重办的业务名与日期一致，系统生成号不同。

```bash
mkdir -p .local/e146-replay
cp docs/verification/data/321-m04-assignment-source/go-replay.txt .local/e146-replay/probe.go
python3 -B - <<'PY'
import json
from pathlib import Path
r = Path.cwd()
work = r / ".local/e146-replay"
key = r / "internal/bootstrap/assignment_source_probe_integration_test.go"
assert not key.exists()
(work / "overlay.json").write_text(json.dumps({"Replace": {str(key): str(work / "probe.go")}}))
PY
go test -overlay .local/e146-replay/overlay.json -tags=integration -timeout=10m ./internal/bootstrap -run '^TestAssignmentPaySource321Evidence$' -count=1 -v
```

## 4 首败、复验和未覆盖范围

最初地点夹具把 1900-01-01 用在当时未有效的国家／地区，地点保存 409。沿既有同类地点夹具显式采用有效日 2026-01-01 后通过。入职表单两次键盘提交未捕到 POST，仍在草稿界面。成功复验既等待控件启用又改用鼠标点击，未分别定位首次未提交的原因，不认定键盘保存已过。首轮独立 Go 试验漏传新增兼岗的显式 `parallel=false`，400。补正确既有输入后通过。固定产品构建可定位，浏览器探针各次未单独封存源码版本，实际结论以记录的断言和已核结果为限。未重办 9.1 或跨机复制私有资料，不声明 C 的两组资格、兼岗差额或正式封存已验。

4519（`hr319-e`）只读回 319 的林禾 `P00000003`，2027-04-30 同人两任期及关系均 200，实际号与 #127 一致。该次 `admin` 直查 #126 的旧工资试算返回 `M10_UNAVAILABLE`，不据此推断原件已删除或基线工资原行已复验。旧案以此前正确角色的原记录为证。4519 与 4497、4386、4380 均未升级或写入业务。[#127 原样本](https://github.com/jacksonlee411/CHNHCM-P/issues/127#issuecomment-7536741106) · [#126 原行及授权](https://github.com/jacksonlee411/CHNHCM-P/issues/126#issuecomment-7604813710)

## 5 交接和环境收尾

在 [#146](https://github.com/jacksonlee411/CHNHCM-P/issues/146#issuecomment-7608360016) 交实际原号，再把同一组交 [C #148](https://github.com/jacksonlee411/CHNHCM-P/issues/148#issuecomment-7608375179)、[F #147](https://github.com/jacksonlee411/CHNHCM-P/issues/147#issuecomment-7608374514)。合成源件的 PostgreSQL 自定义归档由 E 在 P53 的仓外私有位置保管，已核目录及指定表行，归档未上传，整库还原未运行。需要同号复验时由 E 按范围协调在自有隔离库还原，在 C/F 联验核收或本样本下次更新时复查归档保留需要。公开摘录省略会话、浏览器查询上下文和私有归档路径。北京时间 11:05:41 已回收 E 临时 profile 的进程、容器、网络和卷，三端口均无监听。F 于 11:07:48 登记接机。此交付无新运行代码，无需更新固定验收原址。[D 错峰](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7607988653) · [F 接机](https://github.com/jacksonlee411/CHNHCM-P/issues/147#issuecomment-7608390966)

## 6 实施后独立评审

实施后按 [003](../adr/003-implementation-stages.md#independent-review-rounds) 单独从第 1 轮计。独立评审代理 `review146` 未参与实现、验证脚本、报告编写或整改。逐轮对照固定运行构建、实际日志、公开投影和相关原单，不把静态复核当作新一次浏览器或实库运行。

| 轮次与受评提交 | 首次发现 | 修订及独立复核 | 连续无重大 |
| --- | --- | --- | --- |
| 实施后 1，`ffc040ebf7bbdb6be37eba90d31692d48286e624` | 重大 0，普通 3。返回/键盘声明超过已测断言，未区分更正前结束单 HTTP 和更正后的证据，零应付缺实际查询口径。 | `45e49d4bed2df656811c38a9b57b4cbe16c63277` 收窄键盘与返回声明，保留三份运行日志摘要，从同一回放归档补结束原修订以及零应付的离线对照，并给出原实库 SELECT 与结果。逐项独立复核关闭。 | 1 |
| 实施后 2，`45e49d4bed2df656811c38a9b57b4cbe16c63277` | 重审五笔正常受理、现权和原试算，无重大。普通 1，归档登记仍仅称目录已核，未反映同一归档已核指定表行。 | `734ec4d7b0c344c70c1afe4747fb67b2cc76873b` 对齐报告与登记，明确未整库还原、200% 不重复写入、不声明自动还焦。独立复核关闭。 | 2 |
| 实施后 3，`734ec4d7b0c344c70c1afe4747fb67b2cc76873b` | 重审既有产品与确切通过的范围，复核 F 接机、C 同号核收、原址保护、备份及 CI 适用层。重大 0，普通 0。 | 四项均独立闭环，无新整改。仓库差异仅规格、登记、报告和不作为构建/测试输入的 JSON/TXT 原证，DB/API 和浏览器不需远程分片，实际业务检查已经分列。 | 3 |

三轮通过，最后两轮无重大，本交付保持文档和证据范围。F、C 各自真实联验及 D 对最终 PR 三项汇总的核收另行办理。[C 核收同号与日期](https://github.com/jacksonlee411/CHNHCM-P/issues/148#issuecomment-7608557763)
