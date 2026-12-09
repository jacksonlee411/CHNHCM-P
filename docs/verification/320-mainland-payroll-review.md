# CHNHCM-320 大陆薪酬对标的实物复核与独立评审

## 1 受评范围与复核基线

2026-12-09，D 树以公共 `main@e21faf353e8957021a88738f15f2f218e49cb4d3` 为本项目功能证据截止点。评审对象包括[对标决定](../adr/320-mainland-payroll-peoplesoft-benchmark.md)、[业务差距与用例](320-mainland-payroll-gap-assessment.md)、[217 项映射](../reference/320-mainland-payroll-coverage.csv)及[三个交互样例](../specs/m09/prototype/320-mainland-payroll.html)。产品进度按各切片自己的受测提交引用。交付前同步主线 `017cfdd1fca0206bd02ea8edd5716812deebeb2c`，其新增内容为 319 派工调整和治理登记。P 仓运行时代码和数据无需变更。

<a id="native"></a>

## 2 本机 PeopleSoft 的现场记录

通过 X1 Carbon 上现有启停入口打开 HR91DMO。首次等待登录地址超时，检查服务启动情况后，从 Windows Edge `158.0.4370.45` 登录中文 PIA，查询已有记录。部署记录为 HRMS 9.1、PeopleTools 8.52.11，本次未重查二进制补丁。下列键足以在同一套演示数据中复查。读取历史工资时，先选人员和日历组，再在“收入和扣减”页从第 1 本缺勤日历翻至第 2 本工资日历。[本机验证约定](../guides/134-parallel-development-baseline.md) · [224 实机来源登记](data/224-payroll-prototype-rounds/local-sources.json)

| 组件与查询键 | 现场核到的事实 | 提取件 SHA-256 前 12 位 |
| --- | --- | --- |
| `GP_RATE_CODE` · `CN RC BASE SALARY` | 指向 HR 薪酬代码 `K6CBS1` | `4098c781c28a` |
| `GP_EARNING` · `MONTH SALARY` | 金额引用上项，显示生成条件 `CN GC ACTIVE` 和调整公式 `CN FM REDUCE SALRY` | `ba45abffeb8f` |
| `GP_PROCESS` · `CN PR PAYROLL` | 处理清单含 `CN SE EARNINGS` | `50f81d6c709f` |
| `GP_ACCUMULATOR` · `CHN GROSS` | 成员页显示 15 项，包含月薪与 `TERM DED` | `f4ee30c5f54b` |
| `GP_DEDUCTION` · `TERM DED` | 欠款页可见净额验证、部分扣减、欠款偿还及两种第三方转款方式。该样本的净额验证及部分欠款均未勾选 | `9db2a64aee8c` |
| `GPCN_PHFSI_REG` · `K6CHNBI` | 第 1/30 项为北京工伤，登记起日 2005-07-19 | `1bf52d7bb53a` |
| `GPCN_TAX_REG` · `K6CHNBI` | 独立的税务登记显示第 1/4 项为北京 | `2617f1c4a916` |
| `GP_RSLT_CAL_RUN` · `K6002/0`、`K6CM06M01` | 第二本 `K6CM06M01JANPAY`，区段/版本/修订均为 1。`MONTH SALARY` 3,409.09 加 `HOUSE ALLOW` 2,727.27 等于总值 6,136.36 元，净值 5,062.41 元 | `6b76f15a5b90` |

另从「员工团队管理 → 职务信息 → 职务数据」打开第九个组件 `JOB_DATA`，查询 `K6002/0` 的 2008-01-01 行。薪资页取到工资组 `K6CHNMONTH`，薪资计划页的计划、薪等、薪级均为空，薪酬页显示 `K6CBS1` 年额 75,000 元、任职月薪 6,250 元，两者币种均为人民币。三份提取 `job`、`job-plan`、`job-pay` 的摘要前缀分别为 `0387e52e118a`、`b3cdb4caace6`、`84332d69f8ac`。2008 年任职与 2006 年留存的工资结果分别代表两个历史时点。

原件由本机仓外受限目录 `~/.local/state/chnhcm-p/wt-dev-d/ps320-PdrOxr0q/` 保管。上述八项分别以 `rate`、`salary`、`process`、`accumulator`、`deduction`、`insurance`、`tax`、`pay-result` 保存页面提取和截图。依表序，每项先 JSON 后 PNG，将“文件名、一个制表符、文件 SHA-256 及换行”串联，合计摘要为 `b8ffdfdbf9f21412df5575fd6a9dfb0083aacd487dc492d085e754072752d966`。本次登录仅读取配置与历史结果。未提交配置、创建工资批次或向外部渠道发送数据。现场读取结束后，使用原管理入口正常停服务并关机，恢复开始时的停机留盘状态。

<a id="cubebox"></a>

## 3 CubeBox 来源、离线原型与公开文档

固定原仓 `2deaf9276086f68e07aaa0c2cf7f35025046a9ee`。将 008 的 217 个唯一能力 ID 和原题名逐行与输出 CSV 核对，再按能力 ID 与 91 条观察的关联核对层级。008 记录 66 个不同组件。无逐项关联处保留原状。217 项覆盖的是工资及相邻能力。基本薪酬、薪档、经理分配和总报酬另按对应的 PeopleBooks 产品章节补查。[原仓材料指纹](../assets/inventory.json) · [业务逐项结论](320-mainland-payroll-gap-assessment.md)

| 原仓材料 | 复核结果 |
| --- | --- |
| `docs/reference/peoplesoft-payroll-008-capabilities.json`、`peoplesoft-payroll-008-local-evidence.json` | 能力目录 SHA-256 为 `143cebf6de7d5f616476a979c7187c5ad4b7422069a06f6af577c8f61429d378`，观察登记为 `9240ebba27bcb1d912efdeaa18364bf1d9c7ae6aaee0795fb41066e5ff08bddc`。搜到组件、打开参数页、看到已保存业务记录和看到工资结果按原层级登记。 |
| `docs/reference/payroll-108-peoplesoft-evidence.json` | 登记 SHA-256 为 `14064683fb1163233828b321e714128e16d5661e107c21dbf7afd2cf45d32040`。24 个组件、48 份详情各有页面提取及截图，96 件逐一比对摘要相符。 |
| `docs/dev-plans/tooling/212-peoplesoft-wage-bonus-verification.md` | 原生客户实验的原期、重算和封存足以核对两种奖金计税办法，临界点还可检查选档精度。采用的是已记录的客户实验，本轮没有重跑该实验。 |
| K3–K5 已有浏览器原型 | 同提交离线构建，薪酬角色可查看“原期缴费调整”“净转毛”。前者区分员工收退、单位义务、机构缴款，后者列出目标净额、容差、迭代上限。未指定原奖金直接进入“已付奖金计税方法更正”时，得到要求从原奖金进入的提示。 |
| 原型领域算例 | 在原仓以 Node 测试运行器复跑 `apps/prototype/src/domain/` 下 `payroll-debt`、`payroll-net-gross`、`payroll-china-contribution-layers`、`payroll-china-bonus-method`、`payroll-banking-reissue` 五个 `.test.ts` 文件。TAP 终态 24/24 通过，失败和跳过均为零，终态文件 `cube-tests.tap` 的 SHA-256 前缀为 `21c68918f074`。原库亦含以美元计的银行重发样例，此处采用查原请求及防重行为。 |

原仓读者可从 008 的能力调查和 108 的配置差距回到 PeopleSoft 原组件，从 013 对照目标和 018 功能规格查原型取舍。K4/K5 的实际范围分别以阶段原件为据。链接固定到上述原仓提交，访问沿用原仓权限。[008 能力调查](https://github.com/jacksonlee411/CubeBox/blob/2deaf9276086f68e07aaa0c2cf7f35025046a9ee/docs/dev-plans/ui-ux/008-peoplesoft-payroll-capability-survey.md) · [108 基础配置差距](https://github.com/jacksonlee411/CubeBox/blob/2deaf9276086f68e07aaa0c2cf7f35025046a9ee/docs/dev-plans/ui-ux/108-peoplesoft-payroll-foundation-gap-analysis.md) · [013 对标设计](https://github.com/jacksonlee411/CubeBox/blob/2deaf9276086f68e07aaa0c2cf7f35025046a9ee/docs/dev-plans/ui-ux/013-payroll-prototype-first-stage-alignment.md) · [018 原型功能规格](https://github.com/jacksonlee411/CubeBox/blob/2deaf9276086f68e07aaa0c2cf7f35025046a9ee/docs/dev-plans/ui-ux/018-payroll-p1-functional-specification.md) · [K4 中国规则](https://github.com/jacksonlee411/CubeBox/blob/2deaf9276086f68e07aaa0c2cf7f35025046a9ee/docs/dev-plans/ui-ux/215-payroll-k4-china-rules.md) · [K5 支付与报送](https://github.com/jacksonlee411/CubeBox/blob/2deaf9276086f68e07aaa0c2cf7f35025046a9ee/docs/dev-plans/ui-ux/217-payroll-k5-payment-filing-accounting.md)

Oracle 9.2.055/056 补充本机没有现成样本的周期预算、基础薪酬、第三方扣款、非周期核算、国内银行和委外接口。大陆法定口径另查人社部工资折算、国家税务总局累计预扣与奖金公告、上海主管部门相应期间的社保和公积金文件。章节和文件随对应的业务判断就近列出。[功能范围及证据边界](320-mainland-payroll-gap-assessment.md#sources)

## 4 本仓原型验证

Chromium `140.0.7339.186` 通过本地文件打开合成原型。1440×900、100% 状态下走三个入口，以 Tab、方向键和 Enter 切换税法、原期/更正、扣款协议与转款协议，展开来源，再用浏览器返回，查看选择是否保留。另在固定 1280×900 桌面窗口调用浏览器原生标签页缩放到 200%，实际内容视口为 640×450。完成相同键盘路径，两次均无整页横向溢出，随后复原 100%。首轮在 200% 直接复用自动化固定坐标时未命中控件，复验采用真实焦点和键盘事件。现场尺寸记录 `prototype-check.json` 的 SHA-256 为 `ce028ab7c58deaee6ef1196601a509298ade5cc0884f254f3c725ce3111bb2ac`。[原型与算例](320-mainland-payroll-gap-assessment.md#cases)

| 核验场景 | 实际核到的结果（元） |
| --- | --- |
| 居民工资、一次性奖金 | 单独计税实发 64,170，并入综合所得实发 62,420 |
| 上海历史期间、单险种合成费率 | 原个人 640、单位 1,280。重核后个人 680、单位 1,360，个人差 40、单位差 80，尚无新增实缴 |
| 扣款不足与第三方转款 | 允许部分扣时实扣 400、欠 200。按实扣转为本期 400、次期 200，按应扣转为本期 600、次期 0。仅准整扣时实扣 0、欠 600，次期可用 300 仍欠 600。若按应扣转，付款方垫付 600 |

## 5 独立评审与整改

评审者为本会话未参与编写、整改或测试脚本开发的独立项目评审代理 `review320`。D 负责编写及整改。每轮四份受评交付按相同仓内路径复制到上述受限目录的 `review-1`、`review-2` 或 `review-3`。下表列主报告、CSV、HTML 的 SHA-256 前 12 位，各轮 ADR 同为 `9990bf80dbd3`。[003 独立评审约定](../adr/003-implementation-stages.md#independent-review-rounds)

| 轮次与候选（报告 / CSV / HTML） | 首次问题及影响 | 整改、独立复核与连续无重大轮数 |
| --- | --- | --- |
| 一 · `03c5e25a734e` / `155872ca52e3` / `09dafab22005` | 重大 1。遗漏按应扣额向第三方转款，可能少付当期并在下期重复划转。普通 6。分别涉及个人账户与支付用途归属、原生奖金实验覆盖、M03 编制预算责任、离职工资构成、逐项证据分层、年度总报酬和市场参照。 | 二轮候选复核全部七项。原型加入扣款方式与转款协议的四种组合，修正原期和次期应转，按受测事项逐行更正索引，并分别写明预算、总报酬和离职给付的输入及出口。连续无重大 0 轮。 |
| 二 · `1c93ba323253` / `e2113e86f179` / `6f2cffd0b50a` | 重大 0、普通 2。工资累计示例混用了 M10 薪资责任主体和 M11 扣缴主体，第三方转款的文字及 EP92-003 的多账户支付容易与其他分摊混读。 | 独立评审者在三轮候选核对 G09、G10 和 EP92-003，两项均关闭。M10 按薪资责任主体示例各计 10,000 和 2,000，M11 在税务归集条件成立时合计 12,000。多账户付款另归 M14。连续无重大 1 轮。 |
| 三 · `5927392acf5e` / `cb69744432e1` / `6f2cffd0b50a` | 重大 0、普通 0。重新抽核任职费率频率、九组件与两年样本的区别、96 份历史原件、217 个原编号及观察层级、三个旧原型入口和 24 个用例。另查 M01/M03/M09–M15 分责及三批补齐顺序。 | 独立评审者用 Chromium 验证三个入口、八种情形和历史返回，复核两种转款约定及次期防重。连续无重大 2 轮。 |

方案三轮共首次发现重大 1 项、普通 8 项，全部经独立复核关闭，通过本次对标决定、缺口分析及合成原型的方案评审。编写方的 `make docs` 通过 230 项脚本测试及仓库结构检查。后续产品实现按第 5 节列明的业务结果分别验证。[分批验收条件](320-mainland-payroll-gap-assessment.md#priorities)
