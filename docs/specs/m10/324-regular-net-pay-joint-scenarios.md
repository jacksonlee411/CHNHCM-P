# CHNHCM-324 一地常规净薪与累计联验业务规则

## 1 交付边界

[321 第三批](../../plans/321-mainland-payroll-peoplesoft-roadmap.md#batch3-plan)在 [#103 正式启动](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7738338547)。D 在 [#197](https://github.com/jacksonlee411/CHNHCM-P/issues/197) 负责联合预期，配套 [325 联验技术规格](325-regular-net-pay-integration-contract.md)。从 [522、523 受评稿](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7654973455)沿用七个规则 ID 和全部原反例，叠加 [D 两项补充](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7655192747)。限上海合成居民常规工资。下文均为验收预期，域内算法、权限与页面分别由[本批责任人](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7738951627)维护。

## 2 原件和取舍

按 [320](../../adr/320-mainland-payroll-peoplesoft-benchmark.md#before-design) 于 2026-12-15 复核 [X1 中文 HR91DMO 历史页](../../verification/320-mainland-payroll-review.md#native)八组摘要及 [CubeBox 008 来源索引](../../reference/320-mainland-payroll-coverage.csv)。[原件复查](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7654197129)的 CHN GROSS、CHN NET 为区段、按人、成员计算时累计，六个用户键空。后者含 27 项，不能从这两个样本推出税账维度。支付实体 K6CHNBI 只见税区及险种登记。下表区分原厂可选能力与样本。未见官方中文的选项保留英文，中文名待核。

[Oracle 当前目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html)同日为 HCM 9.2 Update Image 56。核过[累计定义与级别](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/defining-accumulators.html)、[追溯](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll/setting-retroactive-processing.html)、[税务登记](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/defining-tax-registration.html)、[累计预扣](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/normal-tax-calculation.html)、[中国卷税务章](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/peoplesoft-global-payroll-china.pdf)、[奖金](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/annual-bonus-tax-calculation.html)、[参缴设置](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/setting-public-housing-fund-social-insurance-data1.html)及[个人覆盖](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/9.2.056/peoplesoft-global-payroll-for-china/overriding-employee-phf-si-deduction-information.html)。与 522 §2 同版，沿用其中路径与字段出处。

| 来源及原件 | 实际办理或缺项 | 本项目采用及去向 | 区分结果 |
| --- | --- | --- | --- |
| CORE-025 累加器 GP_ACCUMULATOR | 定义选期间，级别选人员及键 | M10 工资累计按所属期、人、薪资责任主体、币种、指标，可细到任职 | 不用所得月覆盖工资月 |
| CORE-026 Members | CHN GROSS 的 TERM DED 减，其余 14 项加 | M10 按原定义时点和符号算，封存入账 | 毛薪汇总之后的行不提前计，重试零增 |
| CORE-027 Retroactive Processing | 9.1 未实做追溯 | M10 差额、反向及原版，复杂追溯到批 5 | 100→120→130 只增 100、20、10 |
| CN-015 Normal Tax | 2006 年工资只证当时结果 | M11 另取 2025 年适用规则 | 旧总净差不能充税 |
| CN-016 Tax Registration CHN | 实体登记不证明个人身份 | M11 核扣缴范围、身份、税区并给评估 | 换银行不重开税账，身份不明待核 |
| CN-023 离职结算 | 仅见 TERM DED 成员 | 批 5 接离职和余额 | 未分类补偿挡常规封存 |
| CN92-004 年累计 | 默认键 CN VR TAX REGNO 可因改号重置 | M11 只按核实的法定范围分账 | 更正同主体号码保留，换 T2 另算 |
| CN92-005 专项附加 | 9.2 中国卷列扣除项 | M11 按资格、份额、月份去重，同年补扣，跨年改报到批 5、7 | 换凭据不再享 |
| CN92-006 Annual Bonus | ANN BON TAX 成员不证明选法 | 批 5 核选法及次数 | 普通追加不占奖金次数，单发回归 |
| CN92-007 特殊身份 | 缺本机劳务及非居民例 | 批 5、10 按身份另核 | 不支持的组合拒绝 |
| CN-012 PHF/SI | 原单位行只见险种和地区 | M12 按地、期、险种、基数分别出双方义务 | 社保调基不联动公积金 |
| CN-013 PHF/SI Registration | 9.1 GPCN_PHFSI_REG 与 9.2 GPCN_PHFSI_REGT 为单位登记 | M12 另核个人参加关系供 M10 采用 | 双岗同一义务只扣一次 |
| CN-014 Use Probation Processing | 9.2 可暂记并期满并入 | M12 依据有效资格，未采试用递延 | 仅切试用标记仍扣 800，缺登记待补 |
| CN92-001 Country、Company | 支持单位和个人分层 | M12 留政策、单位及个人命中层 | 单位越界拒绝 |
| CN92-002 Mapping、Salary Guideline | 地点映射与年度参数 | M12 参缴地、M11 税区分别核版 | 改税区不动参缴 |
| CN92-003 Payee PHF/SI Setup | 9.2 GPCN_CONT_EE 支持基数算法、基数及金额覆盖 | M12 给出确切选择和依据，报送归批 7 | 撤去个人值重判资格与上层，旧期不改 |

### 2.1 本次 X1 补证

2026-12-15 用中文 PIA、Edge 159.0.4402.55 在 HR91DMO 查既有页。以下均为读取，未保存配置、未重新跑薪，9.1 历史结果不代证现行中国税法。原件按 [134](../../guides/134-parallel-development-baseline.md#local-peoplesoft-validation) 留在仓外，括号为提取件 SHA-256 前 12 位。

- 定义工资规则 → 累加器 GP_ACCUMULATOR，CN AC SAL SUM YTD 的期间为年初至今，使用支付实体日历，指定日期 CN DT BASED ON YTD，定时值 1，按受款人，员工记录键 N，六个用户键空。唯一成员 CN AC SAL SUM SEG 从 2006-01-01 起加，结束空（定义 816b93d36a7f、级别 705c2f6435bc、成员 ff1f6af0ca0d）。此为薪资和，不能类推扣缴账键。
- 管理工资处理 → 日历组结果 GP_RSLT_CAL_RUN，沿 [320 同一演示键](../../verification/320-mainland-payroll-review.md#native) 选第 2 本工资日历，区段、版本、修订均为 1。收入与扣减展开 12/12 行（3ff727ff64b5），住房津贴 2,727.27 加月薪 3,409.09，减个人住房 400、医疗 40、养老 160、失业 10 和正常税 463.95，得 5,062.41。另五行单位额 400、6、180、400、30 不减个人。累计 20/20 行中 CN AC SAL SUM SEG、MTD、YTD 均 6,136.36，用户关键字页六列均未显示值（56032471fc2e、e5cc3ca1b507）。
- 维护工资数据 → 指定缴纳（中国）GPCN_PHFSI_SET，K6 前缀的十个演示样本全见当日默认日期，八类选择均未勾选（60579d165b1e）。未取得已有有效参加行，不能证明个人实际覆盖或据此推定免缴。CN92-003 只按 9.2 手册对照，E 用独立原件验证本项目。

## 3 从首次授权到第一笔净薪

沿 [045 普通账号首办](045-first-payroll-contract.md#preparation)和 [322 首次办理](322-payroll-input-batch2-business-scenarios.md#first-payroll-acceptance)。每个隔离新库分别记管理预置与菜单结果。关闭试验夹具，初始化管理员只从「设置 → 安全管理」授予普通账号最小动作、对象、字段、期限。管理方用已授权来源账号导入国家目录，普通经办核目录、法人及用人、薪资责任和付款用途，建组织、职务、任职规则、人员留存政策，经登记、直接首聘、定薪、归组、日历和计薪规则到试算。缺留存政策不得登记，只有代付资格不能建组。先验旧例 8,000＋22×25.50＝8,561 元毛薪。另建以下适期事实，不能沿用旧候选或无交集任期。

- 主例 SH。居民甲 P1、乙 P2 在原单位持续任职，上年月均分别 10,000、7,400 元。T1 兼具本例用人、薪资责任、付款、扣缴和参缴资格，逐项取证，参缴用途声明及绑定须覆盖 U1-S 和 U1-H 的实际作用段。U1 为账户组别名，社保 U1-S、公积金 U1-H 各自独立，两人分账户登记。甲主岗 J1 属 G1，兼岗 J2 属 G2，乙 J3 属 G1。两个薪资组各发 2025 年 7、8 月整自然月日历 G1-07、G2-07、G1-08、G2-08。双方任期与核定覆盖整期。甲主岗和乙至迟自 2024-01-01 持续，兼岗至迟自 2025-07-01 在岗。两人各月 23 日另给按账户及险种分开的合成合规缴付凭据。[乙独立工资来源](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7739111923)为每月 12,000，J3 承担，税期初四项为 48,000、30,000、6,882、333.54。两月各税 175.59、净 10,677.41，不合入甲三笔。
- 工资配置员维护累计指标、成员、符号、顺序、量纲和有效段。首次主数据默认 1900-01-01 可改，政策和实际交易取自身日期。税务经办核居民身份、登记、扣除和税账期初。参缴经办准备政策、参加关系、双方义务与合规缴付凭据。普通更正带原值，独立误增行可选行删除留日志，有采用则保护并走后继。无额外理由、附件或会签。
- 从「工资 → 工资核算 → 工资工作台」选期、人和任职。核算员取 24 日已齐的两岗固定行试算拟发，封存员另行准备、确认或取消候选。取消留稿不入账。封存时工资累计、税承诺、个人实扣一起生效。出纳按 M14 原行核实到账，税务经办再以独立的实际支付与扣缴原件确认所得。每笔确认后才接下一笔。日历和拟支付日只供评估。实际日不符、拆付或缺证，保留未决。
- M10-BR-054、M10-AC-053 贯穿全程。工作台四态分别为正常、无权、待核、失效。仅有试算权不能准备封存，缺依据定位获权补录处，失效必须重取。撤动作后旧页和同号重送零新增，撤读后清除受限缓存、原号与合计。仅撤来源读保留获权工资行。断联按请求号查回，迟到响应不夺焦点。按权返回原期、原岗、条件、页码和原行，核未保存保护、键盘、1440×900 的 100% 及关键操作原生 200%。

## 4 两期、追加与独立对照

### 4.1 双岗和累计

对应 [522 §5 的 M10-AC-051](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7654973455)。沿 M10-BR-051、052、053 与 M11-BR-051、052、053。单位为元。普通居民无其他减免，符合实际缴付条件的专项扣除另有证明，排除 522 §3 所列特殊情形。按[累计预扣办法第六条](https://fgk.chinatax.gov.cn/zcfgk/c100012/c5194838/content.html)、[税率表一](https://fgk.chinatax.gov.cn/zcfgk/c100015/c5200946/content.html)和[缴付条件](https://fgk.chinatax.gov.cn/zcfgk/c102416/c5203070/content.html)复算。TAX06 是 T1 截至 2025-06-30 的六个月税期初，收入 48,000、费用 30,000、专项 9,300、已扣 261。拟发日与合成实付日预期相同，必须分别取证。

| 本次发放与拟发日 | 本次毛薪 | 累计收入－费用－专项＝应税 | 累计税－已扣＝当次税 | 本次个人实扣 | J1、J2 本次净额 | 本次合计 |
| --- | ---: | --- | --- | ---: | --- | ---: |
| R07　2025-07-25 | 12,000＋8,000 | 68,000－35,000－10,850＝22,150 | 664.50－261＝403.50 | 1,550 | 10,046.50、8,000 | 18,046.50 |
| R08　2025-08-25 | 12,000＋8,000 | 88,000－40,000－12,400＝35,600 | 1,068－664.50＝403.50 | 1,550 | 10,046.50、8,000 | 18,046.50 |
| R08A　2025-08-29 | ADD08 新增 2,000 | 90,000－40,000－12,400＝37,600 | 1,240－1,068＝172 | 0 | 1,828、0 | 1,828 |

追加以 R08 为同月前件，37,600×10%－2,520＝1,240。八月全月毛薪 22,000，税 575.50，净薪 19,874.50。两月 42,000－3,100－979＝37,921。首次只显示已覆盖的工资期间。另导 PAY06 六个月工资毛薪各 8,000，重送两遍，工资年累计毛薪 90,000、滚动两月仍为 42,000。税期初和工资期初独立去重。另将两行各 1.235 同次合计得 2.47，分两次各 1.24 得 2.48，已发尾差不再分配。

### 4.2 选账与确认

对应 [522 §5 的 M11-AC-051](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7654973455)。以下各用独立副本。工资所属期决定工资累计。税账按人、法定扣缴范围、实际所得年、所得类别和币种划分，评估只预测，封存承诺不增加已确认收入。

- 从 R07 已确认状态换八月扣缴主体 T2。重新核实各项主体用途（含扣缴、参缴）、任职、登记、两类账户、扣除和授权，当年在 T2 无前额。本对照控制有据扣除同额，不照搬原单位基数。八月应税 13,450、税 403.50，追加后累计 15,450、税 463.50，追加税 60、净增 1,940，较 T1 多 112。T1 停在 22,150 和 664.50。仅换岗时追加税仍 172。
- 从 R08 已确认状态分别追加 400 或 401。核 36,000 命中 3% 与速扣 0，增税 12。36,001 命中 10% 与 2,520，增税 12.10。另补已核同年未享扣除 3,000 再追加 2,000，应税 34,600、累计税 1,038，本次扣零，不退已扣。换号、换单位不重复享受。
- 倒录 2025-07-29 的 2,000 转原期核对，不能用八月累计算 172。若按时在七月办理应增税 60。同日顺序不明、跨年缺适用政策或前件未决，均不续正式封存。

**调入正例与受控对照分列。** 保留原题的 403.50 元同税对照和等额扣除前提。实际上海月初调入且本月收入 22,000 元时，按 [413](../m12/413-regular-contribution-rules.md) 不能直接沿用 1,550 元。真实办理按调入首月确认个人缴费 3,410 元，单位 6,754 元。T2 无期初，首发 20,000 元，扣税 347.70 元，主岗净额 8,242.30 元，兼岗 8,000 元。追加 2,000 元不重复缴费，累计应税 13,590 元、预扣 407.70 元，新增税 60 元、净增 1,940 元。该结果用于 [#197 第 22 项](https://github.com/jacksonlee411/CHNHCM-P/issues/197)，不能替代原同税前提。T1 原账及四历样本独立保留。

### 4.3 应缴、实扣和调基

对应 [522 §5 的 M10-AC-052](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7654973455)。沿 M10-BR-053 和 522 §§3、5.3。养老、医疗、失业、工伤按[上海单位](https://rsj.sh.gov.cn/tdjjf_17554/20250120/t0035_1430072.html)、[个人](https://rsj.sh.gov.cn/tdjjf_17554/20200828/t0035_1393484.html)、[失业及工伤](https://rsj.sh.gov.cn/tshbx_17729/20250103/t0035_1429759.html)和[阶段医保](https://shanghai.chinatax.gov.cn/tax/zcfw/zcfgk/sbf/202508/t477427.html)核期。单位工伤 0.2% 为样本核定假设。公积金另按[调整办法](https://www.shzfgjj.cn/images/ywzlb.pdf#page=104)双方各选 5%，不推导非整元取整。E 核定资格、单位实际选值、证明和精度后才发布。

| 每月个人／单位（元） | 养老 | 医疗 | 失业 | 工伤 | 公积金 | 合计 |
| --- | --- | --- | --- | --- | --- | --- |
| 甲 10,000 | 800／1,600 | 200／900 | 50／50 | 0／20 | 500／500 | 1,550／3,070 |
| 乙原 7,400 | 592／1,184 | 148／666 | 37／37 | 0／14.80 | 370／370 | 1,147／2,271.80 |
| 乙社保 7,460 | 596.80／1,193.60 | 149.20／671.40 | 37.30／37.30 | 0／14.92 | 370／370 | 1,153.30／2,287.22 |

两人各先按当时依据封存两月。[2025-09-18 公布的社保限额](https://rsj.sh.gov.cn/tgsgg_17341/20250918/t0035_1435637.html)追至 2025-07-01。乙两月个人待补 6.30×2＝12.60、单位 15.42×2＝30.84。公积金基数不动，甲两月重核各留零差。重核不改旧工资和税账，不产生新实扣、所得或机构实缴。并发重核不重复应收。未缴副本单验 J1 养老个人义务 800、工资采用及实扣 800、机构新增实缴零，三种事实逐号分开，税前按可证缴付重评，不套用主例净额。

## 5 判定结果

按 [325](325-regular-net-pay-integration-contract.md) 核每个提供方与实际消费结果。缺来源、金额不平、无权、回滚不完整或历史查不回，停止受影响路径并保留首败。先走通空库至 R07 确认，再验完整两期和追加。组级运行、一般跨期更正、新渠道、申报和新过账分别回后批。
