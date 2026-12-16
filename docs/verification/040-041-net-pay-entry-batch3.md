# 第三批工资经办入口与实付原行核对

## 1 范围与基线

[A 原单](https://github.com/jacksonlee411/CHNHCM-P/issues/200) · [派单索引](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7738420884) · [业务规则](../specs/m10/040-pay-group-entry-rules.md#m10-br-054-entry) · [实施规格](../specs/m10/041-pay-group-entry-contract.md#net-pay-entry) · [方案独评](040-041-net-pay-entry-review.md)

2026-12-15 22:52 北京时间在 X1 Carbon 固定 A 树接单。原分支 1aa6cf4a 快进 08003ea6，后据 D 的交接普通合入 dc568fa1、8cb281d3。22:56 [首交四态](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7739121904)，23:04 [首次自动实收](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7739387374)。[两项范围](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7739185189)分别为范围 5 获权工作台和实付原行与两个账户。方案两者各三轮及整版通过，D [核收后放行](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7739562787)。以下只记录实施阶段。

## 2 实施中发现与定向复核

各组预查由未参与编写的独立评审代理逐项复核。预查与核销不参加 003 §4.4.2 的正式计轮。表中版本表示静态整改，实库、浏览器与联合候选结果按后节分别记录。

### 2.1 原工资工作台

[初查 ea080658](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7740384810) · [复核新增一项](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7740690484) · [独立兼容交接](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7740929374)

| 项目 | 触发条件与后果 | 整改与静态复核依据 |
| --- | --- | --- |
| 重大 1 | 错岗、期、月的付款和成本链接可能作用于原结果 | 19df6d87 带完整定位，F bde4a4b1 复判结果与任职，成本无凭证也核。须同版验 |
| 重大 2 | 撤权时迟到的成功包回填 | 1fae0201 按导航访问和读取结果隔离 |
| 重大 3 | 仅工资读露出税费原件 | a82ffd94 按域核显式可读及原号。3e3e84f0 给 F，a0945cef 合回只保留一份判断 |
| 普通 1 至 4 | 内部观察误标回执、空选择后重选、多结果未明选、月份提示落错 | 1fae0201、74e2d117 及 F 77c24c70 分别整改。F 的同岗多结果用例仍由原支管理 |
| 新增重大 | 准备成功后响应丢失，重读 503 换键重复办 | 983f04c1 在挂载期间按指纹留键，19df6d87 增原请求与零新增断言 |

### 2.2 工作台与来源查回

[初查 8880d2c9](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7741858891) · [首批核销](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7742081286) · [后续核销](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7742221247)

| 项目 | 触发条件与后果 | 整改与静态核销 |
| --- | --- | --- |
| A2-1 重大 | 原请求查回 404 或切窗时，组件卸载使重送丢包，恢复权限又可能出现旧包 | 26e47e34 保留原包，19e3afaa 核具体选择，4d121c7c 原人消失或失权清原包，保留离页对话框 |
| A2-2 重大 | 更换账户、人员或日期带入他人金额、证明及期初 | 26e47e34 保护原稿，放弃后清整表再选择 |
| A2-3 重大 | 唯一记录更正、删除后动作消失，无处查保存结论 | 26e47e34 列表和详情独立恢复，19e3afaa 异记录编辑器也按回执准确重读 |
| A2-4 重大 | 同一路径后退已放弃的原稿仍在，后续可绕过提示 | 26e47e34 按导航访问卸载编辑器 |
| A2-5 普通 | 另一标签已查回导致本页新请求不响应或把明确失败当未明 | 19e3afaa 切代，4d121c7c 按原提交号处理移除 |
| A2-6 普通 | 原行、证明返回时丢定位，失权时错误无法获焦 | 26e47e34 保留原行，19e3afaa 与 4d121c7c 补回落，d61a025c 整域失权仅保留匿名返回意图 |
| A2-7 普通 | 付款方、回执和缺日待核未显示 | 26e47e34 按原行显示付款方、渠道回执和缺日提示 |
| A2-8 普通 | 法定政策套用主数据默认日 | 26e47e34 仅账户、扣缴登记首次默认 |
| A2-9 普通 | 普通查询和迟到错误抢焦点 | 26e47e34 查询不自动移焦，保存后尊重主动操作 |

### 2.3 工资累计、期初及同因检查

[原预查 985169ec..b60945b9](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7743382335) · [扩查要求](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7743444321) · [人期与金额权限](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7743553967)

| 项目 | 触发场景和影响 | 修复及独立复核 |
| --- | --- | --- |
| A3-1 重大 | 选择还在，撤掉的标签或代码仍重现 | 56deaad5 展示复核后的当次投影，静态核销 |
| A3-2 重大 | 在另一份编辑中查到原请求却未读原批，回执与更正批可能错配 | 56deaad5 核回执修订、原件归属、前件和整批。5e20e5f5 成功后独立核新批，旧批失去更正能力不影响重读。6d1b06a2 期初、定义和税费手查时切窗保留重读，静态核销 |
| A3-3 重大 | 同页后退放弃后仍沿用原草稿、离页不再受保护 | 56deaad5 按访问退出，静态核销 |
| A3-4 普通 | 期初及指标切回重读 503 丢失未保存修改 | 56deaad5 分开暂不可核和明确拒绝，静态核销 |
| A3-5 普通 | 原批无独立地址，历史第 2 页后退和原行失焦 | 56deaad5 增链接、失效及主动移焦处理。5e20e5f5 访问保留页码，6d1b06a2 换人员、主体或日期清旧页，静态核销 |
| A3-6 普通 | 已查 A、输入 B 仍见 A，无已应用条件；回退可能用 B 重查 A 页 | 56deaad5 和 5e20e5f5 区分条件与输入，带回原版筛选。6d1b06a2 和 16662cb6 仅分页暂留未应用内容，返回按已查询条件重建，拒绝时清访问缓存，静态核销 |
| A3-7 普通 | 重新选择同一原岗或指标仍触发保存和离页阻止 | 56deaad5 比较业务字段及金额，静态核销 |
| A3-8 普通 | 超过安全整数的账序显示近似数，原时刻丢失 | 56deaad5 拒绝不安全账序，保留 time 原值。5e20e5f5 同查税账，静态核销 |
| 扩查 1 重大 | 第二份拟发沿用前次成功状态，提交无响应 | 6d1b06a2 成功后以已完成请求号更新提交状态，静态核销 |
| 扩查 2 重大 | 同一控制记录下不同成员、修订或工资结果可能错认 | 6d1b06a2 按当前请求与重入查回各自可见的归属核对，静态核销 |

### 2.4 按岗税费与独立菜单

[首批发现](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7744433413) · [逐项核销](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7744940296) · [报文说明](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7744622705)

A 从 ce09e412 依 [授权](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7743865614) 按原作者取 406779b6 为 ba9a60f2。重生一致，28d77c90 全前端类型及 32 项单测通过。下表为对该版预查、整改后的独立静态核销。四项重大、四项普通，扩查归原项。新写入均待同版验证。

| 发现 | 触发及影响 | 整改和复核结果 |
| --- | --- | --- |
| A4-1 重大 | 重核回执指回旧汇总，明示人员或登记修订不符仍报成功 | 47763247 对照原件与登记。扩查发现错误发生在清号之后，0c506386 在销号前拒错人、月、旧汇总版 |
| A4-2 重大 | 手查或自动查回把税号与版不一、参缴岗号不符当成完成 | 47763247 两域先核原号。0c506386 本次请求另核清单与版和所给人员。F c98a87a2 的税务回执仅加任职和月份，无账户，按实际获权原件核账 |
| A4-3 重大 | 提交后原件暂不可读，切窗撤写保留读导致原版入口丢失。另一标签手查挤掉当前草稿 | 47763247 将准确回执独立于编辑器。0c506386 覆盖重入手查。5430633b 保留本页草稿，另页结果单独重读及关闭 |
| A4-4 重大 | 单账只能看现版，无法追原义务额 | f018b53f 走账户、人员、原月、原号及修订，核唯一行与前版。3a99f61f 补控制区 |
| A4-5 普通 | 返回未重查选择，撤单账后拒绝提示及焦点随原选择消失 | f018b53f 返回重读，0c506386 保留不可查看提示并还焦，用户先移焦即取消 |
| A4-6 普通 | 多评估未保留搜索、分页和原链接。拒读时清词换页或迟包抢焦 | f018b53f 原件链接，0c506386 保留切窗条件，5430633b 无权清词不重启焦点，6b1a3b3d 固定错误落点，9fa827fa 只在按岗读取完成后加载列表 |
| A4-7 普通 | 查看证明后无法恢复原义务、展开和原行 | f018b53f 保留访问内来源，返回按权重读、展开及还焦，覆盖按岗、单账、查回 |
| A4-8 普通 | 变更日期或上游人员直接清草稿 | f018b53f 可继续编辑或放弃。0c506386 选择重读失败或未完成时也按本地改动保护 |

整改首败包括参缴汇总修订可空、单账页缺控制区参数，分别于 47763247、3a99f61f 修复。0c506386 全前端类型和 35 项单测过。新增 3a99f61f、6b1a3b3d、be2afc24 独立菜单、迟包、两账户和双标签模拟。9fa827fa 全前端类型及 35 项单测再过，清单校验 1,100 个独立用例、1,180 个执行位，含前置及 16 分片。清单不代表浏览器实跑。

### 2.5 主线和隔离接测

经 [D 核准](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7744445423) 在 47763247 干净点普通合入 62bf261b 为 070e7f97，API 两件相对 A 零差。未接在编兼岗。
[C 预检首败](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7744535206) 是旧税费提交与 F 新合同不匹配。按 [D 指令](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7744552611) 从 3e3e84f0 仅 [单交 Assessment.tsx](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7744675761) 为 0be485f2。只读旧修订，撤下给定额。A 首次在隔离目录修改解析路径找不到 React 和 UI，改用同树依赖和原编译配置，叠 e0f7e585 检查 225 个根文件无诊断。[C 同一组合复验](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7744827276) 02:03:23 通过。[F 叠于 e56f978c 复验](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7744997383) 通过。合回 e5a5aefb 时该单件交叉保留完整实现，和 f018b53f 同树。隔离补丁不作功能交付或跨域验收。

### 2.6 组合版来源

- [A 本地试接](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7745137289)。5b42bf27 的文档检查通过，预览选中数据库 18 片、浏览器 16 片。02:13:11–02:15:12 在 9fa827fa 外部索引只叠 F 56e9eeb1 的两件，组合树 b360f61b。重生与 F 1c67f2b5 逐字节相同，前端 271 个根文件无诊断。未写入本树。
- [D 准许单交](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7745180998)。c0aa9f12 同岗同月多评估时由经办明选原版，参缴登记与义务按中文险种展示。全前端类型与 35 项单测通过。d771e896 仅加双档模拟用例，02:20:09 推送。[交件清单与校验值](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7745273640) 限 apps/web/src/app/App.tsx 及工资目录共 52 件。A 分别在 1c67f2b5、0bddf388 的独立索引试套为 caeeb018、1467a91c。
- [F 实接](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7745382212)。P53 从干净 3a34cd46 叠上述单份差异 297425 字节，保留 F 生成与备样及 C 授权，组合 09727285 树 b0b6abaf，清单和校验值相符，全前端类型通过。没有叠 0be485f2。以上未验证写口与菜单。
- A 后续 ecf24133 增税务累计账按原账序查回及返回当前账，校验人员、年份与账序。02:24:52 前端类型及 35 项单测通过。该增量未包括在 09727285。

### 2.7 工作台多岗与税务原账

[初查与版本](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7745739595) · [D 排窗及交件口径](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7745622808)

9fa827fa 至 2fbc8fe6 独立预查，四重一普。2fbc8fe6 同一付款方的多份任职分别展示应付，切换封存号收起旧展开。以下按原编号合记后续同因反例。F 的接线条件按 3a34cd46 源码对照，不推断隔离组合已通过。

| 编号 | 问题 | 整改和复核 |
| --- | --- | --- |
| A5-1 重大 | 明选后确认或取消，已关闭的候选导致原请求无入口。未明选时刷新会替用新的唯一候选。从另一任职办理，按原拟发任职返回的回执被误拒 | 15db3ba7a 拆开原期查回与行操作。a312f0f2 保留当前访问的唯一候选，异岗回执重读拟发原版。88fa9dde 切换确认记录保留原候选，回执报入口岗也须核原岗、人员、期、清单及修订 |
| A5-2 重大 | 撤读后直接切换结果能打开前次缓存 | 15db3ba7a 切换时重读，按操作和主动移焦还焦 |
| A5-3 重大 | 同付款方同额时到账或归还默认首行，可能记错岗 | 55fb2e7c 多行明选，核任职与唯一原行，区分渠道回执与实际归还 |
| A5-4 重大 | 当前评估不可读，同时挡住仍获权的旧版和原请求 | 54a68fb9 仅在工作区获权时按独立选择查指定原版。8d1375da 允许按原请求回查，另核当前权限 |
| A5-5 普通 | 累计账序不变时漏核期初修订。双标签模拟缺同一版号 | 54a68fb9 补期初修订比对与缺版错版反例，8d1375da 补双标签原版 |

独立静态核销分三次。15db3ba7a 关闭 2、3。a312f0f2 关闭 4、5，1 尚有切换确认记录时替用另一候选、回执错报入口岗两个反例。88fa9dde 关闭 1。三版分别通过全前端类型和 35 项单测。模拟补第三岗、入口岗错误、原岗合法，以及多行明选和同号查回。真实接口、权限和事务另验。

### 2.8 范围 5 评估期初修订的方案差异复评

[D 交接](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7746454093) · [F 的五字段与历史边界](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7746557001) · [A 独立预期](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7746086939)

按 003 §4.4.2，由未参与本次编写、实施及整改的独立评审代理逐轮重新推演 040 §4.3.1 与 041 §4.2.1。只复评工作台选账与首评请求，原实施预查不计轮。

| 轮次和候选 | 核查与首次发现 | 复核与连续无重大 |
| --- | --- | --- |
| 1，c38e1c49a | 9546b8c3 起核同额同账序、无前额期初、两事务先后、原号及承诺。零重一普，041 §4.2 表中“评估只引用拟发清单”易误读，漏交账和期初 | 07e6ca26c 明确限制拟发收入来源并列账、账序和修订，独立定向核销。连续 1 |
| 2，07e6ca26c | 跨岗返回、迟回应答、手动按原号重送、异载、重选、撤动作保留原件读和撤读。零重零普 | 连续 2，F 新交接另验 |
| 3，01bfb83ea | 核原始 UUID 和正账序、400/409、回执裁剪、旧四字段不可新办与已承诺后续，新增细化不改前两轮结论。零重零普 | 连续 3，方案通过 |

01bfb83ea 同版自 9546b8c3 累计确认。对照 321、325 和 F b7232e77 的 522、523。拒绝承诺不新增实扣和应付，合法追加仍为 J1 新付 1828 元、原两账户个人新增实扣零。实付原行和两个账户沿用原方案三轮，不加轮。F b7232e77 生成仍为四字段，后续五字段交接、实测和实施后评审独立记录。

### 2.9 范围 5 封存前预测方案差异复评

[D 增补](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7746892006) · [A 的首次发现](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7747046768) · [F 取件](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7747096773) · [状态与缺项](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7747164960)

按 003 §4.4.2，由未参与本次编写、实施及整改的独立评审代理逐轮复评 040、041 各 §4.5。仅计工作台和累计预测的方案。

| 轮次与受评版 | 首次判断 | 整改与独立核销 |
| --- | --- | --- |
| 1，01bfb83ea 至 62a715b21 | 一重两普。已存同日多份拟发清单离页后无独立选择路径。原文混用账序归属和筛选维度。缺按任职核净额的对照值 | 00bed9d52 改账序和任职预期。96845e2e9 加 forecastProposal 独立分页明选。按 F 交接校正原角色假设，完整岗组 run 必需，seal 不作选择前置。三项已独核。连续 0 |
| 2，96845e2e9 | 核只撤封存、缺兼岗权、筛任职、并发封存、跨月和有据区间。零重一普，目标消失时提示重选与 012 冲突 | f8b864599 对两条回程区分正常缺行、读取失败和主动移焦，逐项独核。连续 1 |
| 3，f8b864599 至 fe271bb50 | 核 F 节点与无分录规则、前笔未决与支付撤回、双读不写、同人两岗及缺月。零重零普 | 新状态细化不改前两轮结论。连续 2 |

fe271bb50 由 01bfb83ea 累计整版确认通过。对照 F 2f66beb0 的 522、523、324 及 94a9347f 的 balance_post.go。清单不推断税状态，候选前件冲突则整件拒绝。J2 无毛薪分录，有净额增量零分录，窗口 8,000 元不变。原期初选版、实付原行与两个账户方案沿用，不加轮。接口生成、实库及双档另验。

[D 字段裁定](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7747687865) 后，fe271bb50 至 58ecbf3fe 定向独核零重零普，不加轮。040、041 §4.5 对照 F d7589758 和本支 58369044b 的动态能力表。核同人两件不同权、缺岗、仅缺封存权、选后撤权及旧版缺键。原方案整版结论保持。单取两件独立重生一致，尚不能据类型证明真实逐件授权。

### 2.10 预测入口与期初冲突预查

[工作台预查与暂停原头](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7747996455) · [F 的跨岗原件](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7748009622) · [D 核定](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7748064376)

A6 从 4c32ad35a、8285986bd 和 3cd107abb 的步骤查 040、041，F 7a6c1582 仅作对照。三重五普。c1ba33eb4 核销五项，eb5eee826 原反例均闭，扩查两项普通。46be08fc7 余一项覆盖，47b2efb80 再独核，八项静态关闭。未计实施后正式轮。

| 编号与首判 | 发现与扩查 | 整改与独立复核 |
| --- | --- | --- |
| A6-1 重大 | 候选按人期列出，J2 进入 J1 的拟发件会误显示来源岗 | c1ba33eb4 入口岗只定位工作台及回程。预测按候选号，任职筛选须明选。原岗和完整岗组由 F 核 |
| A6-2 重大 | 任职搜索 403 仅报局部错误，已选项复读失败仍留预测依据 | c1ba33eb4 搜索和已选项拒读均使本次预测失效，清原号与合计 |
| A6-3 重大 | 前进后退、刷新或缓存淘汰后，唯一新件可能顶替原件。改日、翻页、拒读后仍可能恢复旧定位 | c1ba33eb4 保留访问定位。eb5eee826 固定来源历史项的原候选号，46be08fc7 同时清内存和旧定位，不恢复清单旧行 |
| A6-4 普通 | 期初冲突以外的首次明确失败允许旧选择新办 | c1ba33eb4 明确失败均要求重选，结果未明继续沿原号 |
| A6-5 普通 | 回程暂不可读丢日期、页码，已保存清单缺错误焦点，候选拒读缺重试 | c1ba33eb4 保留合法条件，定位原件或错误，eb5eee826 补候选回程重读工作区与工作台 |
| A6-6 普通 | 复制预测或已存清单链接丢选择 | c1ba33eb4 受控链接只传条件与原号，重入复判，无原标签来路退本域列表 |
| A6-7 普通 | 覆盖互相矛盾、缺月与金额或顶层状态不符、同任职缺对应月份原行 | c1ba33eb4、eb5eee826、46be08fc7、47b2efb80 逐步拒绝矛盾组合并修正模拟数据。保留跨版改码、无分录、未到节点和实零 |
| A6-8 普通 | 拟发顺序填回初值仍拦截 | c1ba33eb4 按字段和实际选择判脏 |

首次前端类型检查缺 RecordPage 的 actions 属性，8285986bd 显式无动作后通过。3cd107abb 文档检查通过。47b2efb80 的 39 项前端单测通过，覆盖选择、拒绝、账序、人员、维度及合法链接。预测模拟、真实联验和正式独评分列。

### 2.11 税务累计账逐笔原件和回程方案差异复评

[D 明确范围](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7748490796)及[记账时刻](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7748535536)。按 [F 逐笔字段](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7748523989)独评 040、041 §4.6。基线 93e76e951，c134b347 的两份规格与末树逐字相同，浏览器用机期间按隔离索引逐版留树，[送 D 核收](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7748676353)。仅限新增方案，既有预测、期初修订、实付原行与两个账户结论不变。

| 轮次与树 | 重大／普通 | 独核与结论 |
|---|---|---|
| R1 2e9129b21 | 0／3 | 当前待确认与指定旧序混淆可泄露后件日期。区分所得日、同日顺序和记账时刻。原行收起与实际跨页回程须能复现。补理论累计 1,038 和已扣 1,068 的不同预期，区分未确认反向与确认后撤回。 |
| R2 335f32be9 | 0／1 | 前三项独核关闭。新增同一账仅后件失权时，当前菜单与准确旧序读口不能互证。 |
| R3 7b50a552b | 0／0 | 原号截至 2 与 3 分测，菜单消失清上下文且不自动降序，第四项独核关闭。三轮无重大，按基线至末树逐项核原反例、三类金额与双回程，独立同版整版通过。 |

[F 对照](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7748711186) 的单账前缀分撤属于受控逐段守卫反例。真实 X03 依人员和扣缴范围，实际撤 T1 保 T2 与反向对照、撤期初写仍可读。不能把前缀模拟写成真实逐岗授权。

### 2.12 目录和各域交接

[D 授权范围](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7748496549)、[原表](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7748511765)、[D 核收](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7748540113)及[补充](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7748890426)。下表为按 [F 十六键](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7748596373)及 [E 五键](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7748575750) 更新的接件对照。以业务对象键定位，每行的页面在工资功能目录，Go 文件在各域 infra/postgres，用例在 internal/bootstrap，省略 Test。只作对照，非交付结论。新切片和目录状态均须待正常获权入口实测后登记。

| 域和对象 | 进入路径 | 页面 | 服务文件 | 对照用例 |
|---|---|---|---|---|
| M10 · `incomeProposal` | `/payroll/workbench` | ProposalDesk | regular_income.go | RegularPayrollProposal、RegularPayrollJoint |
| M10 · `balanceDefinition` | `/payroll/config/balance-definitions` | SourceDesk | balance_definition.go | RegularSourceCommandsHTTP |
| M10 · `payrollOpening` | `/payroll/balances` | OpeningEditor | balance_opening.go | RegularPayrollOpeningScope |
| M10 · `payrollOpeningLine` | `/payroll/balances` | OpeningDetails | balance_opening.go | RegularPayrollOpeningScope |
| M10 · `payrollBalance` | `/payroll/balances` | BalanceResults | balance_read.go | RegularPayrollForecast、RegularPayrollForecastTime |
| M10 · `payrollBalanceEntry` | `/payroll/balances` | BalanceResults | balance_post.go | RegularPayrollJoint |
| M11 · `withholdingRegistration` | `/tax/registrations` | SourceDesk | sources.go | RegularSourceCommandsHTTP |
| M11 · `taxPolicy` | `/tax/policies` | SourceDesk | sources.go | RegularPayrollJoint |
| M11 · `taxIdentity` | `/tax/identities` | SourceDesk | sources.go | RegularPayrollJoint |
| M11 · `taxDeduction` | `/tax/deductions` | SourceDesk | sources.go | RegularPayrollJoint、RegularIncomeLedger |
| M11 · `taxOpening` | `/tax/ledgers` | SourceDesk | sources.go | RegularIncomeLedger |
| M11 · `taxOpeningLine` | `/tax/ledgers` | SourceDesk | sources.go | RegularIncomeLedger |
| M11 · `taxLedger` | `/tax/ledgers` | RegularInquiry | ledger.go | RegularIncomeLedger、RegularIncomeTransfer、RegularIncomeLegacy |
| M11 · `taxLedgerEntry` | `/tax/ledgers` | TaxLedger | ledger.go | RegularIncomeLedger、RegularIncomeTransfer |
| M11 · `incomeItemPlan` | `/tax/commitments` | IncomeControl | commitment.go | RegularIncomeLedger、RegularPayrollJoint |
| M11 · `incomeRecognition` | `/tax/commitments` | IncomeControl | recognition.go | RegularIncomeLedger、RegularPayrollJoint、RegularIncomeLegacy |
| M12 · `agencyAccount` | `/contribution/accounts` | SourceDesk | source_write.go | ContributionRegular135 |
| M12 · `contributionPolicy` | `/contribution/policies` | SourceDesk | source_write.go | RegularSourceCommandsHTTP |
| M12 · `contributionEnrollment` | `/contribution/enrollments` | SourceDesk | source_write.go | ContributionRegular135 |
| M12 · `contributionProof` | `/contribution/enrollments` | SourceDesk | source_read.go | ContributionHistory135、ContributionRegular135、ContributionAuthorized135 |
| M12 · `obligationVersion` | `/contribution/obligations` | ObligationOriginal | determine.go | ContributionHistory135、ContributionRegular135、ContributionBalance135、ContributionAuthorized135 |

- M10「常规工资拟发、期初与累计预测」从工资累计进入。两类期初原件另核 balance_attribution.go，预测核 balance_forecast.go 和 forecast_choices.go，入账对照 balance_read.go。按原指标修订、成员、账序核定，预测不生成流水。
- M11「扣缴登记、税务累计与所得确认」从税务累计账进入。来源另核 source_read.go、source_access.go 和 deductions.go。Joint 的扣除只办明确无项目，另对照多凭据。账和流水沿 choices.go、operator_ledger.go，期初由「个税期初」进入 `/tax/opening-balances`。所得另查 operator_commitment.go。受控上游与真实 HTTP 分记。原 taxAssessment、taxCommitment 键、别名及历史证据保留，新增税务评估与所得确认入口另验。
- M12「参缴账户、参保缴存与义务重核」从参缴义务进入。设置与登记由 SourceDesk、sourceRequests.ts 和 SourceEditor.tsx 接 source_write.go，原修订核 source_read.go，选择及回执分别查 directory.go、statutory.go。参保与缴存登记内的「参缴证明」进入 `/contribution/proofs`。从参缴义务分项查看则由 ContributionItems 带 id、revision、businessAt，RegularInquiry 交 SourceDesk 查同一证明原版并回到原行。按 item、revision、accountId、personId、month 另核义务原版及 regular_read.go。既有 contributionObligation 和 contributionDeduction 分核应缴、实扣与原证据。History135 核删除及跨月，Authorized135 核真实逐项撤权，[其余实库根](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7747076330)保留部分替身边界。
- 目录正门原有活动与新增目的检查分验。后者用 F 的被动接口，设置与人员各自按当前能力取入口。A 以 F fff5e5cd、C d3ec48d97 的 43 件、F [00139 运行准入](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7744202821)和[三件用例](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7746874416)以及 A 93e76e951 的页面与临时目录登记核了 13 个目的路径和分权，SQL 与准入摘要开头分别为 1e550e3f 和 a9aca817。此为隔离索引静态检查，未启用生产路由、未登记新切片，逐笔流水仍待同版接测。

### 2.13 税账逐笔与原件回程预查

[D 核准 §4.6](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7748890426) 后按 F 原提交 478b65b7 取逐笔生成合同，c08d0071 复生一致。A7 从 6ffffdfc 开始，独查两重五普。3aece3d0 修正，c582c869、ee2f2795 依次关闭普通残留。七项均由独立复核者按原反例静态核销，未计实施后正式轮。

| 编号与级别 | 反例 | 修正与复核 |
|---|---|---|
| A7-1 重大 | 换序及冲突重试仍可沿用旧账选择 | 3aece3d0 每次先按原条件复核人员、扣缴范围和当前账版，失败不查旧序 |
| A7-2 重大 | 撤入口读后正文尚有旧值 | 3aece3d0 仅明确许可显示，c582c869 首选、复验、读账拒权均停查并清上下文 |
| A7-3 普通 | 收起、切序后前进再返回可能复原旧行 | 3aece3d0 更新该次访问的账序和展开原号，按当前许可重读，丢失原行不顶替 |
| A7-4 普通 | 暂时故障和越界被混同 | 3aece3d0 入口暂不可用保留合法定位供重读，越界清明细，可显式改序 |
| A7-5 普通 | 重登或待查回件误用旧来路 | 3aece3d0 按登录与原访问找返回点，单独进入和失去原上下文不恢复旧选择 |
| A7-6 普通 | 原生放大后滚动容器不同，迟回抢焦点或卸下控件后焦点丢失 | 3aece3d0 区分文档和正文的实际滚动容器，c582c869 修就绪及错误重试，ee2f2795 由父页跟到选择复验、失权或读账结束，主动移焦即停 |
| A7-7 普通 | 同一件当前待核与指定序确认、失效样本矛盾，分账共用嵌套金额 | 3aece3d0 分开确认前后、撤回件和异序件，补同日与非零扣除。c582c869 深复制，另核主账七月 403.50 和 664.50 元 |

ee2f2795 前端类型检查、42 项单测通过。607c3f6d 仅增逐笔模拟的退出重登、根滚动和入屏断言，040 脚本类型检查通过。独立查询、累计预测、参缴原件、设置查看与编辑五页按同构建工资封存页的 16 像素左右边距、1260 像素最大宽度约束正文。

### 2.14 工作区核验、原件隔离和到账未明的方案差异复评

A8 独立静查 ee2f2795，按 [D 指示](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7749678619) 处理三重大一普通。封存工作区 503 后候选及结果可见，另有旧号失效列其他候选毛薪的分支。参缴旧号查回与当前核定并列时，一件失败仍有另一件金额。导航重取权限不使同域原正文失效。另有登记到账断联后仍显示旧余额和新动作。第一项组合首败见 §3.4。以上是实施预查发现，须另行独核修复。

[送 D 核收](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7749946743)。040、041 §4.7 方案相对 96ac7999，整版 a1a7e40c，三轮分别核范围 5、实付原行与双账户。斜线前后为重大和普通数，跨范围同因各计一次。

| 轮次与候选 | 范围 5 | 实付及双账户 | 发现与定向独核 |
|---|---|---|---|
| R1 17f165c1 | 1／1 | 2／1 | 两范围共同缺少争锁及原件异常被包装为失效历史的末端联合判据。实付另缺重入核对的可执行条件。普通为通用冲突误当多版及撤一账后入口权仍在 |
| R2 589ddbed | 0／1 | 0／2 | 上轮四项按原反例独核关闭。新增评估号和清单号取值阶段不清、按岗拒绝和账户另读未区分、渠道回复与到账观察未区分 |
| R3 a1a7e40c | 0／0 | 0／0 | 三项独核关闭，首轮无回退。核原号迟回、同额行、先变后错和单撤字段。两范围各三轮末两轮无重大，同版整体验证方案通过 |

[F 末端复核](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7749607043) 与 [付款核对限制](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7749818850) 分列。未将合同待接、原号模拟、服务端核验或实施后独评写成已通过。

### 2.15 菜单、独立原件、查回等待及未明付款的实施预查

[D 核收并授权](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7750091262)。按原触发路径逐项独核。f8ccc463 至 aaaed631 仅就已授权的清值、待查锁和工作台复验。付款回执新读口及最终实施轮次另列。

| 项 | 初查与同因 | 修复及核销 |
|---|---|---|
| A8-1 重大 | 封存常规入口暂不可读，结果、工资单及其他候选下拉仍在。1a 普通为旧动作与直达准备页按真值放行 | 974bc55a 统一入口与工资视图，过渡 404 仅适用原权且无常规候选和结果。02e19277、d6e95c08 要求明示布尔许可。修前第 2127 行合并断言改为逐格 |
| A8-2 重大 | 导航重查和正文读取脱节。2a、2b 两重大分别涉及指定修订、账户原件及工作台、历史、试算 | 974bc55a 同域同一轮重取，02e19277 将读取代次传给独立原件与试算。按原号单独核权，撤一项时不从合计推算 |
| A8-3 重大 | 参缴当前件与查回并列。3a 重大为回执取回前和切件时的金额与销号，3b 普通为冲突一律提示多版 | 974bc55a 查回独读，02e19277 从点击即隔离且仅有可选项才提示，d6e95c08 拒绝过期成功回包。扩查另有一普通，前件迟回拒读会刷新后件，aaaed631 按原查回代次隔离 |
| A8-4 普通 | 付款未明后旧余额与新办仍在。扩查一重大为切窗重读先返回旧余额，随后到账成功或拒读仍销号解锁 | d6e95c08 按主体与工资结果锁新办，409 留冲突。7025e272 路由和付款读取代次均须未变，跨代保留原命令号 |

1c526f06 补跨标签同一付款读取和待查未决时的可查入口。aaaed631 定向静态核销上述发现，前端类型检查、43 项前端单测与脚本类型检查通过。按结果查原件仍不能证明本次到账，未以写入代替查回。


### 2.16 同结果付款命令查回方案差异复评

[交接](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7750631059) 以 aaaed631 为基线，仅复评 040、041 §4.8。旧入口与非同结果付款沿用已核结论。F 的 [00427b11 合同和 c8f2b26e 生成件](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7750517203) 提供付款命令的只读引用。核实际路径、三项必有标识和仅到账行号。核过类型并不代表服务端已交。

| 轮次和树 | 独立发现与复核 |
|---|---|
| 一轮 223b83f295288e45da3f62cf3f100c9be76bdfa5 | 零重大两普通。A9-P1 未分首次明确业务拒绝、同号异载及未明后再拒。A9-P2 查回 404 混同失权和无记录 |
| 二轮 3d49fc1eac36cc3be8e2c264c612dbc0d1b75633 | 两项独立复核关闭，零重大。按原错误和尝试次序分流。查回无结果需另读精确原件核权，撤权或无法核验即清内存原包 |
| 三轮及整版确认，同二轮树 | 逆向核对已知异载即使四号相同、查询和重送互斥、换登录、跨结果归还与成本隔离，零重大，核对相对基线差异 |

[D 的同因复核](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7750515881) 和 [F 的原错静核](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7750575162) 对应 A9-P1。静查 c8f2b26e 的 WithResult、payments.go 和 RecordedCommand，同号异载在写入前拒绝，原行超额发生在尝试插入渠道回复之后，错误向外返回且未保存命令回执。实库需另核原请求、回复、观察和回执。

### 2.17 付款查回和税务焦点的实施预查

[差异授权](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7750898916)。11141dd9 采用 §2.16 同树的两件方案。d63057bc 仅取 F 的 c8f2b26e 两件，OpenAPI 重生一致。[1e46f457](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7751069502) 的读口与类型未再变。以下是逐项静态核销，真实命令及回滚证据另记。

- 税务 073083ec、b329adf9 分别核销空页断言及双告警焦点。扩查两项普通，3b6c72d5 让工作区不可用时由父页承接错误焦点，等到回程控件出现才主动移焦。509379cb 限定正文的重读按钮，避开菜单同名动作。四项独核过，原 812 行的拒读断言保留。
- 付款 901c1085、ec8c3633 统一同结果命令的最小待查引用和重送包。跨结果归还与成本保留原路径。初查四重大三普通，c71f19c5 逐项独核关闭。独立核对依据如下。

| 项 | 首败路径 | 核销点 |
|---|---|---|
| A9-1 重大 | 重登后仅留号，原件先可见，随后撤读，查回 404 跳过核权 | 即使无原包也重核原件，核验中及拒权后隐藏原号，禁止重送 |
| A9-2 重大 | 切窗或另一标签占锁即丢原包 | 同访问暂时清掉重送入口。原件仍可见、目标不变时保留原包，手查后才能再用 |
| A9-3 重大 | 已知异载，存储满额时补写冲突标记失败 | 写前预留核对标记，删除即可持久标冲突，重开仍锁。未决引用和预留均无金额、渠道凭据或完整载荷 |
| A9-4 重大 | 退出确认后，注销迟回或失败仍能重送 | 会话失效通知到达即清原包，注销失败也不恢复 |
| A9-5 普通 | 查回命中后原件重读错请求、缺行或空列表 | 保留已核请求与行，重读错件不显示旧值，不开放建立付款 |
| A9-6 普通 | 首办草稿遇另一人已建立请求 | 阻止按旧目标送出，保留取消和重读 |
| A9-7 普通 | 旧付款模拟未拦截新增查回 GET | 拦截并核路径、空查询参数、原号和次数。额外标签无自动查回或重送 |

扩查六项普通。46f002dd 等收到第三次提交再取号，受理及逐行到账使用不同渠道凭号。6df20c23 只在收到有效引用变化时清除另一标签草稿，跨标签命中时传回已核原请求与行。be653e3c 按命令号和标记各自的字段核对，3165df38 等另一标签收到预留及回滚事件后才断言草稿。上述各项独核关闭。8009146b、be653e3c 加退出失败、错件、争锁及跨标签回滚测试。前端类型、46 项单测、040 脚本诊断过，未计为同版整验。

### 2.18 第一次实施后独评和异次查回整改

按 [D 启动](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7751718886) 及 [R1 发现单](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7751953859) 分范围记录。原起点 08003ea6，受评 62bf261b..9da04788，整改 ec687108、8b2d60bb、d8a462fa、d5a02d82。读 040、041、012 和 F 1e46f457，并核 F 718406f7 的接口。独立复算八月常规 18,046.50 元和追加 1,828 元仅 J1、社保四项个人 1,050 元及公积金 500 元、重核养老差额 4.80 元。复用 §3.6 的企业前置、模拟和受测版本，未将此前预查计轮。

| 项与等级 | 反例 | 独立复核到的处理 |
|---|---|---|
| 范围 5，R1-5-1 重大 | 甲工资期初或拟发清单已写失联，重入乙岗期手查，甲金额与乙草稿可同屏 | PriorRequest 与 useRegularCommand 独立处理异次查回。绑定请求号与访问代次，迟回不消费失效引用。等待、失败和成功均独显，关闭后复核当前资料。准备和封存共用，同次回执仍核原包 |
| 范围 5，R1-5-2 普通 | 失效日填后清空、5000.00 改录 5000 或期初切回无发生额，误判修改 | 按实际提交内容判变化，保存按钮和表单共用。无效未完成输入仍保护离开 |
| 范围 5，R1-5-3 普通 | 原参缴登记进入证明后丢失查询与原行 | 同标签只在内存保留搜索及回程。8b2d60bb 仍为按钮，新标签会丢原登记。d5a02d82 改真链接，成对核验登记号和修订，仅显示该人该账户对应修订的证明。与义务证据回程分开 |
| 实付与双账户已接投影，R1-实付-1 普通 | 原付款依据入口遇税务工作区 403、404 或撤读时无返回 | PaymentProof 保留安全返回、错误定位及重读，入口不明不读该行。与独立付款原件现权分开，不抢主动焦点 |

[交叉依赖](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752035079)。E、F 确认 30175c5c、718406f7 缺参缴承担岗、分配及本次新增，另案独立核对。尚未实施的联合投影、正式写口、目录、045 和空库双岗均不计入本次结论。复核 d5a02d82 时四项静态核销，48 项单测通过，应用 typecheck、040 脚本单文件诊断和 git diff --check 通过。浏览器另列。

### 2.19 参缴工资实扣原件的补充方案独评

[D 定界](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752035079)、[E 字段和样本](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752066023)、[二稿](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752110847)、[反向紧邻前件](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752183675)和 [F 共享签名](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7752435874)。按 040、041 §4.9 和 718406f7 的 413 §3.5、414、522、523 独评。续用 §2 的 G12 对标，查证与本产品决定分开。只补 U 的获权单件及共用行，未改变付款和成本合同。基线 d5a02d82，表内为隔离方案树。[交接](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7752267245) 和 [D 实核收件](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7752397020)。

| 范围、轮次和受评树 | 重大 / 普通 | 独立检查及核销 | 连续无重大 |
|---|---|---|---|
| 原件 R1 dd324690 | 1 / 3 | 首稿误排先反向追加再反向已确认常规。拆两个副本。另分初版余额、实时余额和后续扣收，增加换版新办以查旧版截止，分开单撤单位额、必要原件和目标本身。be7cbbf4 四项独销 | 0 |
| 原件 R2 72d2b197 | 0 / 1 | 单账重读不能等同原命令重送。c216966c 分开查个人原件、撤原授权后重送与回执拒绝。独核通过 | 1 |
| 原件 R3 c216966c | 0 / 0 | 反查共享列表与按岗无附组，乙原版已扣零、现扣 592、重核可补 4.80 和两条回程 | 2 |
| 二稿增补 R1 72d2b197 | 0 / 0 | 对照现查状态与反向标记，核紧前事件、无事件版固定判权、后置混合错误 | 1 |
| 二稿增补 R2 c216966c | 0 / 0 | 从已冲重扣反查旧版截止，另核零增量承继和原号 | 2 |
| 二稿增补 R3 c216966c | 0 / 0 | 逆查无事件版撤权、目标失权与故障分流、原核定与本次扣收、迟回 | 3 |

整版确认 c216966c9c24060920f08d8afefff83f06746556 相对 d5a02d82 仅增两份 §4.9，五项独销维持，无新增，不加轮。尚未据此判定实施、真实履行排他、撤权、表级零新增或浏览器联验通过。

### 2.20 第二次实施后独评和连续回程

受评 62bf261b..a02aa2aa，上轮 9da04788。[排机](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7752674803)、[报告](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7752736755)。独立评审未参与编写与整改，逐件复核上轮后 20 件的差异和共享调用，回查原合同、旧记录与跨标签异步反例。范围 5 为 0 重大 3 普通，累计 2 轮连续 1 轮无重大。实付与双账户已接投影 0 重大 1 普通，累计 2 轮连续 2 轮无重大。R1 整改及其页界复验沿用 §2.18、§3.8，目录、045、参缴实扣增补和未接的同版实口不计入。

| 反例 | 处理和独立核销 |
|---|---|
| R2-5-1 从筛选后参缴登记历史第 2 页经登记原件进入证明，再连续退至第 1 页，人员查询丢失 | 5172891d 在本次登录内按访问键保留已应用条件，撤权和退出清除。独立复核前进、后退重读和同一行定位，未在网址增加查询词 |
| R2-5-2 多行期初登记的一项指标换版，重试仍取旧版，只能整单放弃 | 5172891d 区分具体失效项和临时读取错误。仅主动重选指定行的指标或任职，其他项及金额保留，未明写入保持锁定。独立复核公用核定未误用新字段 |
| R2-5-3 关闭其他请求的期初、拟发查回后，焦点落在正文外 | 按同一请求号和本次访问还焦。仍可查时回原按钮，已销号或读取失败定位标题或错误，主动移焦即停止。首改仅在编辑器持有，遇撤权卸载又丢焦，改由工资累计页保留。补人员失效和工作区拒绝，自动 1 次加手查 3 次，原误写 3，1613034f 复核为 4。原反例和脚本静态独销 |
| R2-实付-1 所得确认进入原付款行，撤税读后恢复再返回，选择已清且无节点接焦 | 只保留重选提示，原控制记录及付款号均不带回。提示根节点接焦，用户在等待读取时主动移焦不抢回。初稿断言误落到内层消息，改按提示根节点复核。页面和脚本静态独销 |

3c3404f6 应用及脚本包含余两项修订。48 单测和脚本单文件诊断通过。首次组合脚本因开启 pipefail 且错误筛选无匹配而非零，类型日志无报错，随后单跑 typecheck 返回 0。浏览器实测另记。

### 2.21 参缴实扣隔离接测

[D 核收增补](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7752397020)、[F 单件类型](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7752624781)、[A 六件交接](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7752906618)。按 F 远端 718406f7 的 OpenAPI 同一原对象 e596d76c 核补丁 SHA256 210ae951…，仅取 U2 的 YAML 在隔离目录用仓内生成命令复现 2e92c395…，未动 F 的共用件。A 基于 a02aa2aa 的页面补丁回读 5da1d4f8…，独立于本轮 X1 的 00134 临时库。先按应用 ES2022 误检测试脚本，23 项诊断，区分测试 ESNext 与 allowJs 后增量 7 件通过，隔离单测 49 项通过。

- 单件类型 ContributionDetail 可选附组。列表、按岗和回执维持 ContributionView。成组时按服务次序列 5 项，按紧邻前件复核。空集、缺省、目标不可见和无法核验分开。
- 预查发现历史待核提示误用当前时点，以及五行虽齐但目标险种义务原号不符仍可显示。对照 M12 重核沿用义务号的实现后，隔离版 89fb05bc 明示核定时点，逐次核验所选险种及稳定原号，修订和承担岗可变化。两项静态独立核销，未发现实口实际混件。
- 脚本预查发现闭合明细仍会被全局文字定位命中，另缺逐险金额和等候迟回。修订后分开定位事件总额和展开区，并在请求完成后复核。两种反向用独立样本。后续须用真实投影及获准窗口接测并单列实施后独评。 新增单账脚本首稿在重新读取期间先查单位金额消失，存在空窗误判。e621f394 等个人金额恢复再查单位字段及金额均不存在，独立静态核销。

### 2.22 第三次实施后独评及同因边界

[本轮报告](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7753195535)。62bf261b..3c3404f6，逐件核上轮 a02aa2aa 至受评版的 15 处差异，含 11 个应用文件、040、041、验证记录和脚本。独立评审未参与编写和整改。重核工作台读权与旧入口、多岗、预测与期初换版、原件时期、跨标签同号、双账和单位字段、付款原行、成本隔离。沿用 §3.6–3.9 未变断言及 F 的服务端回滚证据。初判无新的金额、授权或历史破坏，3 件普通，其中所得确认回程跨两个范围。范围 5 0 重 3 普，累计 3 轮连续 2 轮无重大。实付和双账户已接投影 0 重 1 普，累计 3 轮连续 3 轮无重大。定向复核不增轮。

| 反例 | 整改与复核 |
|---|---|
| R3-5-1 按岗税务评估及参缴核定手查其他原号时，编辑和非编辑入口都缺打开与关闭后定位 | e7c4e8da 两入口共用 PriorRequest。关闭后在同号入口、销号后标题及中断错误间选取，并保护主动移焦。第一次复核另发现先关闭时按钮在原请求释放前仍禁用。隔离 20f50944 等同号按钮解禁。再查单撤办理权但保留读权时，子级新挂载先读回本机原号。264962c3 等布局更新再定位，保留主动移焦，新增两档反例，独立静态核销。 |
| R3-5-2 个税期初重复行和参缴证明等来源登记缺少必填标识，漏填时不能定位 | 按 012、F 718406f7 的来源字段、TaxOpeningMonth、CheckOpening 和累计定义核。仅标记可编辑且本次需填的字段，按首个缺项定位，重复明细报行次，未录必要行时定位添加按钮。无前额、未选的扣除明细、可选失效日、只读引用和删除保持原合同。20f50944 独立静态核销。 |
| R3-实付-1 所得确认原件 404 或 503 后，仍可读的同号控制记录失去返回入口，成功往返缺焦点 | 9225a86f 原件失败也可返回同号控制记录。按当前权限重读，仍为同件才定位原按钮。首改仍在确认成功后才监听移焦，重读按钮也会卸载。隔离 20f50944 自确认、查回或重送的按键时监听，主动移焦后不再强制定位。原件重读重新开始一次等待。覆盖 503、404、迟回与控制记录同号读取，独立静态核销。 |

U、目录、045、同版实口及整版确认另计。

### 2.23 封存无号重读独评

[D 修复边界](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7754977275)、[修前复现](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7755078743)及[本次三轮](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7755254120)。沿用 040、041 §4.7 的业务规则、技术规格和独立预期。范围 5 受影响部分重新计实施轮，评审者未参与编写或整改。实付及双账户保留原结论，不加轮。

工资经办人由工作台打开本岗本期的「工资封存与更正」，未指定结果号。3726d0c7 以原选择函数和两件同额合成记录复现，首次唯一 R1，核验期间清空，重读顺序 R2、R1 时丢选。仅 R2 会替选，属合成反例。F 718406f7 读取按件筛权，且核紧前试算，不能据此声称相邻两件能单撤首件或已有越权、误写。

| 独评候选 | 重大 / 普通 | 原轮整改及独立核销 |
|---|---|---|
| 490e9c76 | 0 / 1 | 隐式 R1 按号重读已静核。无号旧链接错月时，记住的唯一候选误作显式指定，复读被拒。6c3c0267 增双档脚本，20003e0e 区分月份提示和指定原件，复核通过。 |
| 20003e0e | 0 / 3 | 旧月提示下常规动作点击无响应、菜单和正文重读同名、复权样本无法排除保留旧号。5477cae7 在核清本期前隐藏常规确认、取消和反向，按本期重核已显示原件。分别定位两处重读，复权先回原件再换件，付款链接有正反对照。复核通过。 |
| 5477cae7 | 0 / 3 | 旧月无号与待查互锁、已核实的候选关闭状态被遮蔽、纠正月份导致另一项在撤权后被代选并失焦。afed729a 允许独立查原请求，区分确证关闭与缺件，同次纠正保留另一项选择状态和移焦意图，独核通过。 |

三轮连续无重大，普通问题定向复核不加轮。afed729a 相对 3726d0c7 的四件阶段整核覆盖工作台无号、显式旧号、预测返回、候选和结果互选、工资单、反向及付款原行链接。只在本次访问内记已呈现编号，切换主体、岗期或新访问不沿用。未核清值，撤权后清除隐式选择，原件缺失不判失效。确认及反向回执另按新号和前件核验。未改 Go、对外合同、付款、成本或参缴双账户。全支同版及真实跨域另验。

### 2.24 同岗月继续评估与旧人月承担岗的补充方案

[组合反例](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7756647082)、[授权边界](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7756770530)、[修前复现](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7756735384)及 [F 的 522、523 增补](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7756889606)。X1 Carbon 以 244f0f8e 为基，08e3e40c 已取相同页面。用实际组件和读取函数在内存替代钩子、请求，10 种返回与 5 种读办能力交叉检查。原版在当前有多份评估时即使足权也没有第三次入口。税与参缴各六种旧件组合中，原岗当前、原岗原号可读，异岗当前和异岗原号都被拒。未启动浏览器或接库。

按 [003](../adr/003-implementation-stages.md#payroll-review-scope) 各自复评 040、041 §4.10。独立评审者未参与编写、整改和实施。表内版本为隔离 Git 树，数字按重大和普通分列。

| 方案轮次 | 同岗月继续评估 | 旧人月承担岗 | 独立检查及处理 |
|---|---|---|---|
| R1 a0222f65 | 0 / 2 | 1 / 1 | 明选信号缺最新件受限等反例，重评缺同拟发修订二次评估及封存副本。旧件只核两岗可读未确证同人属重大，另缺工作区与旧权边界。 |
| R2 c0053399 | 0 / 0 | 0 / 0 | 逐项核销。明确单一决定与历史独读、重评另立修订和冲突零新增。[同人查证](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7756823335)由 Go 核实际承担岗、两岗人员和原件，不凭月初在岗判断。空件、旧件、设置读及未知故障分验。 |
| R3 c0053399 | 0 / 0 | 0 / 0 | 换入口重核原号查回、普通待核叠加列表成功、撤权迟回、月中入职、离岗及同人另一岗已有常规件，四项维持核销。 |

按 F fadf831b 精确列出各域状态、会话终检和事务提交条件。[最终方案](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7756938353) 1eb497ed 的树 86f44a2f 定向复核和整版确认无新增，不增轮。两范围连续无重大分别为三轮、两轮。上述仅为方案结论。F 的同人保证与专用信号、页面实施和真实双档另验。受控错人原件不证明正常写入能产生错件。

## 3 浏览器与数据库

[实接](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7742385278) · [首败](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7742749058) · [原号与复验](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7743088738) · [实还](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7743090282)

北京时间 2026-12-16 00:41:40–01:05:10，X1 Carbon 共 23 分 30 秒。只用 A 的临时空库、开发授权及合成原件。两套已销毁，核两组端口空闲，临时配置、容器、网络和卷已清。持久验收环境未动。

1. 31831af5，00:42:01–00:53:15，`smoke-a200-d36dbce85`，47085 / 48175 / 46203。五项企业前置和两项模拟通过。两档均在原生切窗处失败，自动化强制保焦，未能证明实撤读。回收命令退出 143 后单独重试清场。da9061c5 复用双标签原生切换，逐页检查焦点。
2. c407320b，00:53:46 起建，`smoke-a200-4f5b34392`，46683 / 48715 / 48529。01:01:41–01:04:58 重跑 [040 用例](https://github.com/jacksonlee411/CHNHCM-P/blob/c407320b/tests/e2e/payroll-entry040.spec.ts)，五项企业前置、两档真实旧口、两项模拟共九项通过。共同工资期 77f40f6a-6abe-41f3-8d80-86a51cdded1b。两档均保留实际窗口截图和下列原号。

- 1440×900（100%）。任职 847a5a6a-76ee-4d41-bd63-570c1d619d2d，税务 7fa8ea8b-c08d-4505-ba3a-08c4c5a547e3 → 0d0c1395-71d6-4a27-bc38-b7623467bd02，参缴 6f68702b-f94f-4dbe-ad11-e8bfece44f21，请求 f322252b-e094-4c4f-8364-9d2f94c04752，候选 63f324fb-15d4-4971-857b-b5d95e694086。
- 1280×900（原生 200%，640×450）。任职 afe76681-1651-4125-ab8e-746722a429de，税务 312efb11-a207-43ee-8f12-421c982e1944 → 2afaf3f0-5e6b-4c17-b87d-8ea3e06a8548，参缴 ee72d9e2-5057-4b08-85e0-c077137a4288，请求 915193fd-371d-4626-8c18-12422a997bf4，候选 99fe0ce3-e73b-418a-ba28-11b77396d32a。

从菜单查旧税区、参缴地及明确零，核回原行、Tab 正反向、Enter、Escape、继续编辑、旧链、慢响应期间主动移焦。原先旧金额编辑的保护用例只对该版有效。切窗撤税读后 GET 403，重开无原号。实际准备已提交后截断响应，再注入一次重读 503，恢复后原请求重放返回同一候选。撤权提交后放行迟到 200，候选号、地址及成功提示未恢复。再发原请求 403。撤前和重放后分别查候选、试算和回执，均为一、一、一。该旧口数据并非第三批封存证据。

模拟分别覆盖扣缴登记 404 后同号同载重送、刷新后手动查回，以及所得确认控制记录与同额倒序原行、工资付款读和税读独立撤回。只证明前端交互，未证明真实三域权限、事务或金额。

### 3.1 拟发与期初更正模拟

[原单与清场](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7744275043) · [总单实还](https://github.com/jacksonlee411/CHNHCM-P/issues/197#issuecomment-7744276516)

2026-12-16 01:32:05–01:45:08，X1 Carbon 共 13 分 03 秒。A 临时环境 `smoke-a200-89bd67fc1`，47336 / 48336 / 49336，已核配置、监听、容器、网络和卷全部回收。5e0259e9 于 01:40:24 起五项企业前置和三项模拟通过。期初整批更正缺回执提示，复现时零次提交，页面提示重新选择累计指标。用例解构七项只生成六个标识。ce09e412 补齐原指标修订，产品未改，单项通过。01:44:35–01:44:58 复跑四项模拟全过。新增覆盖跨月多岗拟发、连续两次独立提交、错期、期初更正失联按号核回、503 后重读、单撤人期、历史回程与换人清页。模拟标识仅在当次运行核同号同载，不作数据库原件号。

### 3.2 税务、参缴和实付原行回归

[原单与版本](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7747547840) · [清场与交还](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7747542615)

2026-12-16 03:31:33–03:42:18，X1 Carbon 共 10 分 45 秒。006db2882 相对 00dd6102b 只变更文档。A 临时合成环境 `smoke-a200-3f00769a0`，46263 / 48587 / 48543，迁移 00134，正式构建。03:38:57–03:41:50 企业前置五项及 040 模拟十二项首跑通过，无首败。复核配置、监听、容器、网络及卷已回收。

- 两档留存评估原版、参缴证明回程、追加付款原件三组截图。清单明确选择，先给同账异版拒交，再按期初原版、正账序及原请求核回。参缴分两账户独读，旧版和撤读不恢复。付款按两岗、七八两期及追加核对，两个同额同付款方原行倒序，明确选中才允许办理。
- 另六项为编辑隔离和重送、所得原行和单撤、跨月多岗拟发、期初整批更正、双标签查回另一任职、税务累计原账序。模拟原号只在单次验证中比对。切窗更换期初、409 冲突、封存前预测与真实 045 另验。

### 3.3 期初换版及封存前累计预测模拟

2026-12-16 北京时间 04:18:22–04:30:07，X1 Carbon 共 11 分 45 秒。[实接](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7748535458)后只建 A 临时合成环境 `smoke-a200-c528009bc`，46159 / 47573 / 47357，迁移 00134。正式构建 93e76e951 的产品及步骤与 47b2efb80 相同。[已实还](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7748857580)，临时配置、端口、容器、网络和卷均已核清。

- [首跑与复验](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7748866777)。04:25:54–04:29:10 按 `payroll-entry040.spec.ts --grep 'enterprise304|040.模拟'` 串行。企业维护前置 5 和原模拟 12 项通过，含同账同序换版、切窗、断联按原号复读、冲突后重选。新增两档预测均在 1583 行首败，金额与期间提示同在一个值单元格，纯金额全文断言找不到。0282e176 仅改用例，限定合计字段再核金额与期间提示。04:29:20–04:30:02 同构建 `--no-deps --grep '040.模拟清单'` 复验两项均过。未重跑首过的 17 项。
- 从清单与候选查累计，区分缺月、未到节点、无分录和零。核撤读清旧值、同日另件不替代、唯一候选号刷新、浏览器后退前进再后退、原行展开与用户移焦、迟回不复原。原号在单次模拟中断言，未产生实际税账或工资记录。21 件页界插入、目录和真实 045 分开验。
- 两档均实核文档横向溢出不超过一个像素。下表为本次 Playwright 附件 SHA-256 前 12 位。原生缩放由 Chromium 设为 2，视口实测 640×450、像素比 2。

| 合成原件 | 1440×900 | 原生 200% 截图 1280×900 |
|---|---|---|
| 评估原版 | 69e7337947da | 6306f07ad513 |
| 证明返回 | 7930deb60ad8 | 4b3cfbda3d9c |
| 追加付款原件 | e1dfc340f04d | f6bc59cebaf1 |
| 候选累计 | 75d3b1fc7c5a | 9af8218a8b5b |

### 3.4 逐笔、菜单与同日同序清单模拟

[用机与复验原单](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7749773762)。2026-12-16 04:50:25–05:04:03，X1 Carbon 共 13 分 38 秒。00134，应用 ee2f2795。临时环境 `smoke-a200-cefe8f603`，48555 / 45093 / 47045，清场后核配置、监听、容器、网络和卷无残留，[明还 C](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7749765401)。

- 脚本 607c3f6d 从 04:57:39 跑 5 项企业前置与 17 项模拟。15 项通过后，05:00:20 测试进程退出 143，第 16 项未出结果，原因未定。核原进程已退，同版同库 05:00:37 续跑余 7 项，5 项通过。
- 首败为 21 份同日同序清单两档，2039、2031 行分别在第二次和首次进入预测时找不到拟发修订。模拟未备薪资责任主体，选择口回 404，页面按拒权清值。3452ded0 仅补该项授权选择，05:03:08–05:03:38 两档通过。核原号、撤读后移页、不顶替、空页与迟回。合计 22 项分段通过。
- 逐笔模拟核当前及指定账序、异序同日两笔、撤回前后、复验中断、退出重登、菜单与原账分别拒读、滚动、返回原行及主动移焦。所得日与跨公历年记账时刻分别查。桌面 1440×900，原生放大 200% 在 1280×900 窗口为 640×450 CSS 像素。核两档根无横溢，正常档正文滚动与放大档实际文档滚动。截图 SHA-256 前十二位如下，原生税账取完成复跑的截图。

| 受控场景 | 正常 | 原生 200% |
|---|---|---|
| 评估原版 | f90da6631ac8 | 9f74fc6998b0 |
| 证明返回 | 11394b338e7d | 35208e0c758d |
| 税务流水 | 1ea01b3795f1 | 7986cf570de9 |
| 追加付款原件 | f22850d6da57 | c50874fa1453 |
| 候选累计 | eff0378fb9f2 | 44e94ed21ac9 |

另按 [D 加测](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7749678619) 于 05:03:43–05:03:58 复现一项修前故障。应用不变，脚本 96ac7999 让工作台返回 200，对照工作区 503、403、404、非布尔假值，分别给有效与失效候选号。2127 行合并断言失败，仅证明此组合未满足清值与提示全部要求，未逐格留存明细。此项不计入以上 22 项，也未作真实撤权结论。

### 3.5 拒读、逐格清值与双标签模拟

[原单](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7750853141)。2026-12-16 05:30:30–05:44:15，X1 Carbon 共 13 分 45 秒。00134，应用 aaaed631，临时环境 `smoke-a200-197fa1c38`，44731 / 48579 / 46021。[实还](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7750852349) 前已核配置、监听、容器、网络和卷无残留，未动持久环境。

- 同版脚本 05:38:38–05:43:27 五项企业前置与十八项模拟，21 过、2 败。桌面 1440×900 和原生 200%（1280×900 窗口，640×450 CSS 像素）分别核工作区 503、403、404、字符串假值与有效、失效候选号交叉的八格。正文 200 时清空候选、结果、金额、工资单、封存及预测入口，另测工作区获权后正文断联清值。覆盖 §3.4 末段合并断言的修前首败。
- 参缴两账户、逐笔税账、累计预测及 21 件页界双档通过。双标签同一操作者查另一任职，迟回及失败均未清本页草稿。付款以两岗同付款方、同额 8000 元的不同原行模拟，手选原行提交 17.23 元后中断，核原标签与第二标签隐藏旧值、留原命令号、禁新办。未代替真实首薪、M14 查回或重送实测。
- 两档税务原版 784 行首败。模拟第一页无记录，旧断言要求提示选版。073083ec 仅修断言，05:43:34–05:44:10 同库同应用定向复跑，空页不提示及第二页有提示均过。两档继续至 812 行失败。当前件 409 和原版撤读同时出现，页面把焦点落到当前件错误。b329adf9 按本清单拒读提示定位，保留主动移焦保护及原断言。未计通过。

| 受控截图 SHA-256 前十二位 | 正常 | 原生 200% |
|---|---|---|
| 证明返回 | 40938ac7bfb6 | aa0337f6a712 |
| 税务流水 | ba70f9844a78 | 9acd1de04df8 |
| 追加付款原件 | 9efa38642c5c | ac4d8be910e5 |
| 候选累计 | eff0378fb9f2 | 44e94ed21ac9 |

### 3.6 税务焦点与付款查回合验

[实接](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7751159298)、[原单结果](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7751516623)、[实还](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7751515799)。2026-12-16 05:56:48–06:10:45，X1 Carbon 共 13 分 57 秒。00134，临时环境 `smoke-a200-992221a65`，46873 / 47769 / 45495。清场后核配置、监听、容器、网络和卷无残留，用户验收环境未动。

应用 be653e3c，脚本 3165df38。06:04:35–06:10:40 单进程 33 项一次全过。运行 `payroll-entry040.spec.ts --grep 'enterprise304|040.模拟'`，五项企业前置、二十八项模拟。桌面 1440×900 和原生 200%（1280×900 窗口）分别核对以下关键路径。

- §3.5 首败的空页与有记录页、回程搜索和原行、双告警、撤读后焦点及主动移焦、工作区断联与正文重试通过。继续核参缴证明、当前与历史税账、付款原行、同序页界及工作区拒读。
- 建立请求、登记状态未知、主动查询、受理和到账分别丢响应。原请求仅写所需字段，查询业务动作与被动查回分别统计。五次失联各发一次原命令 GET，另一次首次 8000.01 元明确超额拒绝保留输入，改为 17.23 元后新号提交。六次提交各用不同命令号。查回命中后原件 503 不恢复旧金额，只重读。
- 404 与原件现权分核。同键同载重送再遭明确拒绝仍锁，显式查回迟到不消除待查。同号异载与四号相同回执组合仍锁。原请求、行、命令号按合成样本逐次生成并在运行中比较。单撤、换登录、切到成本、退出未完成、跨标签预留回滚、互斥、首办目标变化和查回后错件通过。未使用返回原付款代替原命令查回。
- 仅核模拟交互与调用序列。真实工资原号和业务事实的逐表回滚、同版首授至首薪及 045 菜单另验。F 1e46f457 对应的三份 045 助手与 57b2dcb6 相同。在临时类型读取中对照助手依赖和加入四题草稿后的诊断，均为 11 条且文件、位置、代码和消息一致。涉及 bu-support、native-zoom-support、payroll225-support、staffing308-support，未据此认定整套测试编译通过。

| 受控截图 SHA-256 前十二位 | 正常 | 原生 200% |
|---|---|---|
| 评估原版 | 059824ed4062 | 9a9814e7febc |
| 证明返回 | b71e94bb7df7 | 226edb99987d |
| 税务流水 | 83957337bd57 | c949c83dde81 |
| 追加付款原件 | 3d9113dc8ad7 | dc77f7e30b98 |
| 候选累计 | eff0378fb9f2 | 44e94ed21ac9 |
| 付款待查 | d4a9924959b5 | ec7166b18250 |

### 3.7 F 的 M14 服务端独立证据

[F 在 P53 的 223、226 原单](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7751633710)。2026-12-16 06:09:54–06:11:53，F e20b3de9 与 E 30175c5c 组合 b9d9dd35。双付款方 226 和渠道争锁通过。原请求 79ab5616-5c48-4f9d-b0f3-6bfa4cd1a901，未知后重登，同号改金额、渠道原串或动作均 409 COMMAND_REUSE，原件查回不改、状态 PARTIAL。223 首败为旧候选新确认 409，[原因及修复](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7751557949)。06:13:36–06:15:18 F 8cd009e5 在独立 00138 复验 TestAnnualBonusToPayable，72.54 秒通过。

223 结果 7f96f64c-f60a-4737-a722-968bf7369cb7，付款 c54a18ab-6d81-44f8-b668-03b0781bb259，原行 c1619d1d-7357-4b0c-8d9d-5b444f3275b4。新号 31d9dea7-c9e2-443c-b635-003a1cd31ed8 超额 18,000.01 元，首次及忽略回复后同载重送均 409 M14_PAYMENT，无该命令和渠道回复，查回 404。另以 prepare 的 15675381-ef85-44d9-bd6d-b45792e9cbf4 送超额收到 409 COMMAND_REUSE，GET 仍指原 prepare，同载重送回复不变。

两次明确拒绝和一次异载，分别比较 payment 的 attempt、attempt_line、observation、channel_reply、command_receipt、receipt_line、receipt_observation、payroll_recovery、settlement_inbox、settlement_payee 以及 tax 的 ledger_entry、command_receipt，十二表行数和整行排序摘要不变。仅用作服务端拒绝和回滚依据。浏览器仍分首次明确拒绝与未明后的再拒，后者保留原号。以上未模拟浏览器丢包，未替代 A 实口验证。

### 3.8 实施后第一轮整改复验

[用机](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7752125642)、[首败](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7752451945)、[复验及独销](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7752540974)、[明还](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7752534377)。2026-12-16 北京时间 06:35:43–06:53:07，X1 Carbon 实占 17 分 24 秒，临时环境 `smoke-a200-3f72be69e`，44893 / 48251 / 48417，00134。06:43:16 完成构建备样。06:53:05–06:53:07 仅清本临时环境，配置、端口、容器、网络和卷无残留。

应用和初跑脚本 d5a02d82，单进程 `payroll-entry040.spec.ts --grep 'enterprise304|040.模拟'`。06:43:17–06:52:01 首跑 38/39，5 项企业前置均过。模拟正常档 19/20，原生 200% 14/14。首次失败为 06:48:10 第 21 项同日同序二十一件，2170、2177 行第一页预期 20 个链接，实际 0。创建与列表均有拟发日，原定位未区分两页，现有证据不能唯一确定是否填入创建页。a02aa2aa 仅改该测试，先等已存清单，再在本区填写拟发日、核值与第一页请求，保留原 20＋1 行、版本、页界、空页、重读和迟回断言。06:52:07–06:53:02 原构建原库，`--no-deps --grep '040.模拟同日同序二十一件' --repeat-each=2` 定点复跑，两档各两次 4/4。合计覆盖 5＋34，未重跑全套。

- 第 6、7 项在普通档核等值清空、回车不写、税工作区 403、404、撤读、入口重读、主动移焦与返回。付款原行独立读取与两账证明的回归另有原生 200%。
- 第 34–37 项在两档核期初甲草稿 357 与乙已保存 789、原请求 503、关后迟回、原件重读和撤权，拟发甲七月 3,400 与乙八月 8,200 及原拟发顺序 7。一次只见获权目标，查回不写入。请求、修订、人员及岗期原号在合成运行中逐件核对。
- 第 38–39 项在两档从参缴登记历史第二页按人员筛选，核原登记及修订、另一原件不混入、修饰键新标签、浏览器返回、页内返回、原链接焦点和撤权清值。均为故障注入及模拟响应，未据此判定同版实账。
- 独核四项整改和首败复验。范围 5 第一轮重大 1、普通 3（含脚本），连续无重大 0。实付及已接双账户第一轮重大 0、普通 1，连续无重大 1。额外定点复验不加轮。[限定路径交 F](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7752553667)，相对 9da04788 有 18 件，相对 718406f7 有 65 件。

| 受控截图 SHA-256 前十二位 | 1440×900 | 原生 200%（1280×900 窗口） |
|---|---|---|
| 评估原版 | 1c341c0a9941 | 8578acf4ab0a |
| 证明返回 | c6d60b3ae34f | 6bf8d704669e |
| 税务流水 | 444cbb0b85e4 | 479a83245a39 |
| 追加付款原件 | 4ed6eb1738bb | 922b5a1b3191 |
| 候选累计 | eff0378fb9f2 | 44e94ed21ac9 |
| 付款待查 | 55cc2fc6f0b5 | ad73976ec0e3 |

### 3.9 连续回程与工资期初多行定点复验

[本窗实接](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7752736755)、[首败](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7752983809)、[复验](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7753026030)。X1 Carbon，2026-12-16 北京时间 07:02:02–07:14:34，12 分 32 秒含备样和清场。应用 5172891d，临时 smoke-a200-110268c7d，网页、API、库分别为 48483、47087、46351。00134，独占，first-hire、sensitive-profile、fixed-web 和企业策略前置。测试工作区初始干净，48 单测、应用类型、脚本诊断和 diff --check 通过。

- 07:09:52–07:13:03 单进程 18/19。enterprise304 5/5，040 定点模拟普通 7/8、原生 200% 6/6。初跑第 16 项 07:12:35 证明请求验账户、人员、日期及历史组合失败，2908、2959 行返回后前进再进登记，等候「已核事件」。原生相同用例过。列表和详情均有「参缴证明」，详情额外绑定登记号及修订。首败证据未留四个具体差异值，不能唯一确定点中了哪个链接。
- 5999253e 只改脚本，每次进入登记均核「返回列表」及证明链接的登记号和修订，保留原 GET 参数断言，另截前进后原行。07:13:27–07:14:31 在已完成前置的同一临时库单排该例，重复 3 次，两档各 3/3，未整版重跑。
- 工资期初先核 503 保留两行，原指标换版后仅重选第 1 行，单撤任职后仅解除第 2 行，金额 11、22、批号 OPEN-2 保留，取消再 Esc 未丢草稿，零写入。另验两账户、独立税务入口和跨人异岗异号查回。采用按次随机合成号，以请求和响应逐笔断言，没有真实工资落账或可重放的真实回执。
- 普通 1440×900，原生 200% 物理 1280×900、CSS 640×450、DPR 2。临时截图 SHA256 前十二位，期初多行 f625342807e8 / 76e24cf4e696，参缴两账户 0fbb64bad847 / a4bf061f242b，独立税务 f81d392c9799 / 4ed3e4bf4ce9，参缴登记 5549616f8e43、8a8ce905f9f8、25e818890b8b / 49a2aa73dc7e、baa20772c458、1b494247f5e5。清场逐项核临时配置、进程、端口、容器、卷及网络。

### 3.10 关闭查回和所得原件回程

[实接](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7753139412)、[首败](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7753387622)、[明还](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7753416866)。2026-12-16 北京时间 07:19:56–07:32:35，X1 Carbon 共 12 分 39 秒。应用及脚本 9225a86f。临时 smoke-a200-7b6568ceb，44869、48583、47835。同 §3.9 的 00134 前置方式，单进程 07:26:56–07:32:29 总计 21/22，5 企业前置、10 普通模拟通过，原生 200% 6/7。

- R2-5-3 两档通过期初和拟发的同人异号、保留草稿、原号已销、明示中断、主动移焦、人员变化及撤读。R2-实付-1 两档通过原付款行撤税读重选和返回后主动移焦。R3-实付-1 同号控制记录正常往返、原件及控制记录中断、原件 404 和等待时主动移焦两档过。证据为受控模拟，后续主动移焦扩至重送期间，另测。
- R3-5-1 第 14 项 07:31:08 原生 200% 超 115 秒。otherAssessment 第 1203 行等待「切换应用」，AppNavigation 在该档实际显示「打开导航」。普通档过。[D 定界](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7753382383) 不在窗口中切换版本，已核临时端口、进程、配置、容器、网络及卷清场。复验另窗，不计本窗通过。
- 截图规格沿 §3.9，SHA256 前十二位，所得原行 ff37bb5d25e5 / 70c3962a2a5f，双账户 5a500bc87e0f / 168e660c2186，期初多行 5d04a9118017 / b1040bbf5d34，异岗税务普通 8b96350a260b。

### 3.11 实施后第三轮整改复验

[实接](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7753452976)、[复验和明还](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7753699999)。2026-12-16 北京时间 07:34:30–07:45:57，X1 Carbon 实占 11 分 27 秒含清场。应用和脚本 73cb6577，树 fdaabb15。临时 smoke-a200-80d636163，44827、48611、46637。沿 §3.9 的 00134 前置方式另起新库，不在测试中途改版。48 单测、应用类型、040 脚本单文件诊断和 diff --check 过。07:41:25–07:45:52 单进程 26/26。enterprise304 5/5，040 普通模拟 12/12，原生 200% 9/9。沿用 §3.9 规格。仅核本次所选路径，未声称普通全量或实口通过。

| 发现 | 复验 | 临时截图 SHA256 前十二位，普通 / 原生 200% |
|---|---|---|
| R3-5-1、§3.10 首败 | 第 17、18 项分别 7.2、13.4 秒，按真实导航按钮打开，原生先确认抽屉已展开，Esc 后两档均等还焦再放行迟包，保留原例的先响应后关闭。第 15、16 项单测持锁先关闭、同号仍禁用、解禁后还焦和单撤办理权保留读权。脚本复核含抽屉退场与主动移焦，不增轮 | 8b96350a260b / 1a54cf1ac70f |
| R3-5-2 | 第 7、8 项测必填选择、截至月份、缺行、第二个月收入和扣除明细、切回无前额、参缴证明缺实际缴费。未触发写入。第 6 项复核扣缴登记的更正、失联与原号重送 | 8caa3f5524c8 / 13ed5e5b832a |
| R3-实付-1，范围 5 所得确认 | 第 9、10 项测命令原号与请求体均相同，重送等候期间主动移焦不抢回。控制记录进入确认原件，503、404、连续重读后仍能返回原控制记录，按现权重新读取 | ff37bb5d25e5 / 70c3962a2a5f |
| 同一 R3-实付-1，实付原行和两账已接投影 | 同例另核付款申请、成员行和付款原行，同额其他行不串。撤税读后原值消失，恢复后回到重选提示，主动移焦不抢回。第 13、14 项验两账、原版、重核及字段单撤 | 付款同上，两账 44815cd2e951 / 3713a176ce7f |
| R2 回归 | 期初人员和工作区撤权、未决查回提前关闭及迟回、跨岗拟发、整批更正、指标换版及任职失效 | b1149347c894 / ab013819e74c |

同号及错号均用各次随机合成值，核验请求、回包和显示对应关系，无真实账载原号。已核临时进程、端口、配置、容器、卷及网络撤除。R3 普通项及继发反例均独立定向核销。范围 5 已接项与实付原行及两账户已接项分别满足三轮和末两轮无重大，未覆盖项仍按 §4 单列。

[组合供件边界](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7753612172)。隔离树 0647f464 使用 73cb6577、F 718406f7、C 9f4eaf293 限定件及 F 的 139 准入。13 入口，21 个新增目录键及 4 个修订键，37 件、43 例。25 项尚缺最终验证证据，21 项尚无 verifiedScope，未登记已交付。仅列举测试，专项前置 5 加 045 四题，普通前置 5 加 040 四十六题。U2 在另一隔离树 fe88dad7 按原六件重套，摘要不变，49 单测、7 件增量诊断过，未与旧服务一起启用。

### 3.12 U2 隔离脚本、接口对版与第十三窗首败

按 [D 排机](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7753718883) 接测。[稳定件](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7753761390) 6bfeae33 对 73cb6577 仅补证据，F 复核全取与增量摘要分别为 11566488、efd4816b。以 62bf261b 为基的 137 预判 82 件、集成 18 片、浏览器 16 片，尚未执行远程门禁。

2026-12-16 北京时间 [07:53:20 实接](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7753851352)，[08:01:36 清场明还](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7754020447)。X1 Carbon 8 分 16 秒含清场。独立的 00134 临时库 smoke-a200-c87b28484，47343 / 45993 / 47579。套件树 41c674a3，A 73cb6577 叠 U2 六件与脚本，F 的 YAML 为 fa447f31，生成摘要 2e92c395。应用类型、49 单测、7 件诊断及差检过。前端 08:01:25 构建完毕，固定构建取清单时失败。纯归档内独立复现 git ls-files 及 rev-parse HEAD 均退出 128，初次摘要筛选未保留原异常行。浏览器 11 项均未执行。已核临时配置、监听、进程记录、容器、网络、卷及临时二进制回收。

- 预查发现省组后补读另一版仍可能通过，新增每次原件请求的完整序列。只验原版历史和新办行会漏掉用新版覆盖旧两次，补两版各次展开核原号、核定修订、义务修订及承担任职。若公积金分配挂在工伤，仅比较四号顺序仍会通过，故按险种逐行核当次号与冲回所指原号。另按四险核单账原行回程、工伤个人零额、换任职及迟到包。各项定向静核销，不计正式业务轮次。
- [F 交接边界](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7753796504) 确定 045 仍为七月单岗、专库四题。[U2 同切预演](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7754109149) 另备 9fcfca4e，045 脚本 d8c05d7b。初查误要求未被脚本引用的生成件进入程序，又漏两件同版助手引发 6 项诊断。显式加载 F 生成、hire-fixture、payroll226-operators、payroll045-support 和 045 后 5 件诊断通过。预查补公积金撤权前后可选账户、回程四险、逐次唯一原件 GET、无写、路径及查询参数无跨账补读、首笔五项无冲回指向。三项及同因静核销。仅列举 040、045，专项 5＋4、普通 5＋50、清单 5＋50＋4。该预演未接 E 七件及 F 正式挂载。
- [E 交件](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7754086026) 在第十四窗启动后到达。[A 对版](https://github.com/jacksonlee411/CHNHCM-P/issues/199#issuecomment-7754108651) 以 e6eea67f 套 fdc8f973 限定七件，58412 字节，摘要 bd1861d4，逐件一致，树 c096b368。核 E 的 Go JSON 名及可省略性与 F U2 定义和生成，单件 7 个字段、扣收事件 8 个、明细 9 个均一致。E 的集成证据、A 的浏览器模拟和 F 的同版服务联验分别计。

### 3.13 U2 第十四窗

[排机](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7754050396)、[对版](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7754064653)。X1 Carbon，2026-12-16 [08:03:37 实接](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7754064164)。独立 00134 临时库 smoke-a200-2ba3b74da，44963 / 45669 / 48053。独立临时 Git 提交 7e3b91f7，树 a4fa976c。先核 Git 清单 2663 件、索引、无工作区差异、49 单测、应用类型和脚本诊断。41c674a3 仅取 512f35c5 的 040 脚本，摘要 dbca8cea，未取脚本来源树的旧接口。应用六件 5da1d4f8、U2 的 YAML fa447f31 与生成 2e92c395 均未改变。按 5 项企业前置及 040 单账、五项两链、按岗原号回执三个模拟双档选测。

[08:12:55 清场明还](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7754264600)，实占 9 分 18 秒。08:11:16 固定构建成功，08:11:19–08:12:46 单进程 [8/11](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7754264993)。企业 5 项和普通 1440×900 三项过，普通档截图摘要依次为 d4b41b489e30、16f672c9a55f、b3d80995c2f9。08:12:28、08:12:38、08:12:46 原生 200% 均未进入业务步骤。启动命令误去除 DISPLAY，触发本机未安装的 Xvfb，报 spawn Xvfb ENOENT。已核进程和临时资源清场。恢复原桌面后，08:13:40–08:13:41 以同一原生窗口助手和拦截空白页预查，从 1280×900、DPR 1 调整至 640×450、DPR 2。

[状态样本差异](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7754122729)。本窗设计的冲回事件为 valid，只能检验从回包分别读冲回标志与核验状态。[E 回核原号](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7754254544) 后逐项对照 c096b368 的集成用例 393–419、450–500。追加链四次为通过、失效、失效、通过，全冲旧版两次均失效，换版新办后第三次通过，新登记使第三次原采用也失效。后继脚本按这四种序列分别对照，后改登记仍核第三次原号和原实扣。应用不从冲回推算状态。公积金承担任职变化为 A 自设投影边界，未认作 E 或 F 同一双岗样本。

### 3.14 U2 第十五窗另库复验

[D 排机](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7754326373)、[实接](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7754336338)、[清场明还](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7754537300)和[原单结果](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7754537615)。X1 Carbon，2026-12-16 北京时间 08:16:17–08:25:40 含清场 9 分 23 秒。08:16:13–14 在原桌面预查原生 200% 窗口及缩放。临时独立提交 91a8d2ba，树 c7005771，Git 清单 2663 件。相对 a4fa976c 仅更新 040 脚本，摘要 cd90ea2c，7 件诊断及定向静核销过。独立 00134 临时库 smoke-a200-b93416f95，46899 / 48639 / 45725。08:23:22 就绪。08:23:26–08:25:30 单进程 11/11，企业前置 5 项，普通模拟 3 项，原生 200% 模拟 3 项。沿 §3.9 双档规格。

| 模拟 | 逐项复验 | 普通 / 原生 200% 末图 SHA256 前十二位 |
|---|---|---|
| 单账 | 甲社保 800、200、50、0，工伤零额。另查甲公积金 500。乙重核应缴 596.80、已扣 592、可补 4.80，单撤单位金额后个人额不消失，上版核定时已扣 0。按原修订和键盘原行返回 | 0f650b510f15 / e7f043f632fc |
| 参缴单件和两次独立反向 | 按 §3.13 四种状态序列，分别核两版截止点、五行原号、任职、修订、当次和全月、分配与前件。工伤无号。旧版 6 次、新版 8 次，另截一件全权迟包，在 404 后释放不得恢复旧值。中间登记失权按服务省组投影，无论有无事件均无提示，复权空组才报尚无实扣。未知状态整件清值，重新获权再查。重办后新登记使同号失效，仍列当次 1,550 | c6796c0a725a / 5b014214eccd |
| 按岗核定 | 选择两账户、核定后断联、原号查回、原件故障重读、证明回程和单撤 | bb75bb3902ea / 02e27e934036 |

原号按每次随机合成值核对，未使用 E 的账载原号。账户控制和扣收事件由脚本供给，未验证真实授权、采用、数据库零增或同版 HTTP。临时环境已核进程、端口、配置、二进制、容器、卷及网络清场。045 同切预演 482a79d9 仅在 9fcfca4e 叠本次 040 状态样本，未接正式服务。

### 3.15 封存重读及付款、预测同因复验

[实接](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7755259964)、[明还](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7755547369)、[结果](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7755555089)。X1 Carbon，2026-12-16 北京时间 09:00:40–09:14:43，含清场 14 分 03 秒。固定树干净，afed729ae65bd795b275b46c4bc8bf849733a023，树 5087b70ddd4cac6a48d9cd200442287aae64e21b。00134 临时独库 smoke-a200-001971257，Web、API、DB 端口依次为 45599、48561、46935。固定构建清单 SHA256 前十二位 574cc8e1f108，核两件产品源码 454e7da5d3b8、836d26ca223c。09:11:11 就绪，09:11:14–09:14:37 单进程，无重试，企业前置 5、040 模拟 7，共 12/12。工作区故障一题内验两档。

| 合成场景 | 实际核对 | 普通 / 原生 200% 图 SHA256 前十二位 |
|---|---|---|
| 封存无号重读 | 首次多件不代选，唯一 R1 经菜单或正文 503 清值，恢复同额两件仍按 R1 读。原工资单及付款链接指向 R1，撤反向资格即无该动作。仅另一件不代选，迟回不复显，主动移焦不被抢走。403 后先回原件仍需重选。更正旧月不代选另一项，失去控件回标题。退出同人重登、换候选、确认及反向新号独立查原件 | 9739885c7fb1 / 0a12a190e63b |
| 菜单与正文 | 菜单 503、403、404 及字符串假值，分别给有效候选和不存在的旧号，均无工资额、选项或动作。正文 503 后重读有效候选及结果原号 | 与上行同构建，按双档断言 |
| 付款与查回 | 两岗同一付款方，跨期追加核全月及逐行付款。候选取消断联，错月页另查同请求得 503，原页仍能查同号。错岗不采用，正确任职查回取消结果，未增加写请求 | 95493885e926 / b99178ac78c7 |
| 清单与候选累计预测 | 逐件授权、缺月、切窗、迟回、返回原行及主动移焦 | eff0378fb9f2 / 44e94ed21ac9 |

普通 1440×900，原生 200% 实窗 1280×900、CSS 640×450、DPR 2。两档独立随机号，封存图 R1 前八位 e3a8d47c、cd889e9c。放大首屏标题省略，收起的原生选择框仅见编号前段，按控件完整值定位，正文另列封存原号。旧月无号时隐藏常规确认、取消和反向，保留本期重核和独立查回。准备、发布、付款和成本等仍依各自条件。显式带号错月拒绝。重登为同账户，换人换岗边界只做静核。脚本未持久化其余随机号，未实测真实权限变化、服务缺证、数据库写入或 135 组合。进程、端口、临时配置、二进制、容器、网络及卷均已核清。

### 3.16 同步 135 与接测边界

按 [D 的合并核对项](https://github.com/jacksonlee411/CHNHCM-P/issues/200#issuecomment-7755368778)，本窗归还后核净树及未跟踪，9f25b7c3 正常合入 9407014e，首亲 afed729a，次亲 9407014e。登记表并入 367 行，186 项编号无重复，双方报告均在。仅分类目录冲突，按 014 重建并运行 --check。登记、分类、标准、检索范围的 Git 对象前八位依次为 ef2b1bf7、f4de9a0a、c5d09e85、7f016ff4。整树 faa0d44657586600e2e5892bef81613369c8b1b5 与独立预演相同。

相对原受测版，两个产品文件、封存定向测试和 040 逐字相同。相对已验主线累计差检、make docs（276 项和结构检查）、make boundaries、运行单测 81 项、网页类型及 040 脚本诊断均过。U2 八件补丁在合后树验套通过，未启用。[045 对版](https://github.com/jacksonlee411/CHNHCM-P/issues/169#issuecomment-7755614282) 仍以可读的 F 718406f7 核实，三份助手同 b7232e77，分组同 895fd280，A 七件独立验套树 0d6c4749，四题脚本 d8c05d7b。合并没有引入 F 正式读写、目录或 045。f9d1892e 阶段整版独立复核确认四件与原轮结论保持，复核不增轮。按复核意见收窄旧月提示下的动作范围表述。以上不计作 135 浏览器实测或空库双岗首薪。

## 4 交付边界

待 [兼岗首授](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7743419152) 和各域同版。按 [首办次序](https://github.com/jacksonlee411/CHNHCM-P/issues/198#issuecomment-7743198639) 以正式部署、普通账户和 G1、G2 同期双日历联验。F 的同组夹具证据与 A 的双档普通菜单实测分列。正式实施后各范围独评、同版整验与远程门禁另记，当前未作交付结论。
