# CHNHCM-012 中国大陆 HCM 英文名称字段评估

就名称而言，大陆常规人事通常只需维护员工的正式姓名、用人单位的登记名称和内部组织的主名称。全球国家/地区目录值得保留英文检索。职务配置的六张桌面列表则可优先调整，当前即使英文名为空，它也占用主名称旁的一列。员工的英文惯用名、证件原文和企业对外译名各有独立用途。

## 1 哪些对象有独立英文名

受评版本为 `wt-dev-d` 的 `35fc1ef`，核对日期为 2026-11-29。按能够独立保存英文名的业务对象计数，共 **13 类**。M01 的个人基本信息使用 `englishName`。M02 的六类主数据和 M03 的六类主数据使用 `nameEn`。这些字段都允许空值。列表、历史修订、授权配置和 CSV 引用同一字段，只计一次。[对象登记](../governance/registry.json) · [公开接口](../../api/openapi.yaml) · [页面菜单](../../apps/web/src/app/App.tsx)

| 对象 | 当前在哪里使用 | 大陆使用建议 |
| --- | --- | --- |
| 员工个人基本信息（1 类） | 「人员 → 人员 → 个人资料」的基本信息及更正表单按字段权显示“英文名”。首次登记使用“姓名”。身份证件明细另有可选的“证件姓名” `documentName`，每份证件独立保存。[个人资料合同](../specs/m01/505-personal-profile-contract.md) · [字段与证件标签](../../apps/web/src/features/personnel/profileDraft.ts) | 有国际团队通讯或本人使用外文工作称呼的用途时，保留可选惯用名。办理涉外证件事项按具体证件核对原文。现有“证件姓名”为一个字段，将来对接要求分列姓、名的表单时应核实原文和分栏。 |
| 企业、法律实体（2 类） | 企业的按日详情和维护表单有英文名称。法律实体的详情、维护、列筛选及固定 CSV 也使用该字段，其列表初始隐藏英文列。[企业页面](../../apps/web/src/features/organization/enterpriseAdapter.tsx) · [法律实体详情](../../apps/web/src/features/organization/legalEntityAdapter.ts) · [列表列设置](../../apps/web/src/features/organization/LegalEntityFields.tsx) | 企业层仅在集团确有统一对外名称时维护。双语合同或对外材料需要雇主译名时，从实际签约的法律实体取经核实的值。一个集团下的多家签约单位要分别核对。 |
| 业务单元（1 类） | 中文名称必填，英文名称出现在维护、详情、记录更正和字段变更日志中。标准 CSV 的四列是编码、名称、状态、生效日期。[页面定义](../../apps/web/src/features/organization/businessUnitAdapter.ts) · [Go 导出](../../internal/contexts/organization/application/selection.go) | 集团确有双语组织图或报表时可维护。普通部门归属和本地管理使用业务单元的编码和主名称，标准导出可沿用现有四列。 |
| 国家/地区（1 类） | 「设置 → 基础资料 → 国家/地区」可查看和维护英文名称。Go 将获权的英文名纳入关键词查询。固定包的 **251/251** 条都有英文名，例如“德国 / Germany”。[目录来源](../../internal/contexts/organization/infra/countryseed/countries.json) · [查询实现](../../internal/contexts/organization/infra/postgres/country.go) | **保留英文原值和检索。** 大陆经办人也会拿到境外证件或英文地址，已有的英文名称能帮助定位中文目录项。目录统一供给，员工资料沿用已选的国家身份。 |
| 行政区划（1 类） | 详情、按日维护及获权关键词查询支持英文名。固定区划包中大陆 **0/3,209** 条带英文名。大陆、香港、台湾合计 3,620 条，另有澳门 10 条原名，均未提供单独的英文名称。[区划资料](../../internal/contexts/organization/infra/geoareaseed/areas.json) · [澳门资料](../../internal/contexts/organization/infra/geoareaseed/macau.json) · [区划查询](../../internal/contexts/organization/infra/postgres/geoarea_query.go) | 国内地址选择使用标准地名、代码与上下级路径。需要双语地址且有可靠来源时再维护外文名称。汉语拼音属于地名拼写，自动生成的拼音另作搜索辅助更合适。 |
| 地点（1 类） | 「设置 → 组织配置 → 地点」的详情和表单使用地点英文名，桌面列表初始隐藏该列，筛选与固定 CSV 可用。详细地址是另一字段。[地点页面](../../apps/web/src/features/organization/locationAdapter.ts) · [列表定义](../../apps/web/src/features/organization/LocationAddress.tsx) · [导出](../../internal/contexts/organization/application/location/selection.go) | 跨境派驻、园区对外标识等场景可保留地点译名。国内任职使用已选地点，寄送地址仍从地址资料取得。 |
| 职务、岗位（2 类） | 「设置 → 职务配置」的列表、基本资料、维护表单和固定 CSV 都使用英文名称。职务和岗位各自保存一份。[职务合同](../specs/m03/308-job-foundation-contract.md) · [岗位合同](../specs/m03/312-position-contract.md) | 双语招聘或总部职务目录优先维护可复用的职务译名。只有具体席位有独立对外称谓时才维护岗位译名，避免为同一职务下的每个岗位重录。 |
| 职类、职务系列、职级、职级阶梯（4 类） | 同一菜单下的四个对象共用列表和详情字段。英文名进入列筛选和各自的固定 CSV，属于各对象自己的资料。[列表](../../apps/web/src/features/staffing/List.tsx) · [详情](../../apps/web/src/features/staffing/Detail.tsx) · [职级与阶梯合同](../specs/m03/310-grade-ladder-contract.md) | 大陆内部分类、定级和阶梯排序使用主名称、编码及成员关系。总部分类或双语职级体系有明确接收方时再维护英文名。职务、岗位和这四类对象的列表可按用户有权查看的名称设置默认列。 |

部门的名称字段是主名称和简称。薪酬计划、职级薪酬标准、任职和录用页面使用主名称或引用已有对象。学校、雇主、证件等资料原本就可能用外文书写，保留原文即可。[部门合同](../specs/m02/118-department-business-requirements.md) · [人员资料合同](../specs/m01/505-personal-profile-contract.md)

### 1.1 详情中的英文代码和缩写

- **职级薪酬标准的币种**显示为“人民币（CNY）”。中文便于办理，代码便于核对导出或对接系统，可保留并列显示。[薪标详情](../../apps/web/src/features/compensation/RateDetail.tsx)
- **安全管理的接口说明**在“查看对应 API”中按需展示操作标识，例如 `departmentCreateDepartment`。授权详情还可展开“动作来源”查看原始权限代码。管理员核查接口映射时用得到这些原值。[接口说明入口](../../apps/web/src/features/access/ManagementFields.tsx) · [动作目录](../../internal/contexts/access/application/management.go) · [授权详情](../../apps/web/src/features/access/GrantWorkspace.tsx)
- **角色及字段策略的基本资料**也有可能露出英文键。角色的“业务动作”在当前授权可选目录以外会直接显示动作键，例如存量角色里的 `job.read`。字段策略的“可读字段”和“可写字段”遇到词表未覆盖的键会显示原值。建议在基本资料展示中文业务名称，例如“查看职务”，保留原始键供展开核对。此项依据页面及 Go 的存量角色处理逻辑，45317 的管理员本次查询到的角色与字段策略版本数均为零。[角色及字段详情](../../apps/web/src/features/access/SecurityManagement.tsx) · [字段词表](../../apps/web/src/features/access/management.ts) · [存量动作名称](../../internal/contexts/access/application/management.go)

## 2 大陆办理依据

以下依据按 2026-11-29 核对，适用范围为中国大陆。上表中的总部报送、双语组织图和招聘是企业可能选择的用途，客户实际使用情况需要从对应的报表、合同或接口确认。

- **用人单位名称。** 市场监管总局《企业名称登记管理规定实施办法》自 2023-10-01 施行，第七条规定登记名称使用规范汉字，企业需要对外使用译名时依相应原则翻译。该条适用于登记企业。企业内部的职类、岗位等对象可按实际接收方决定是否维护译名。[市场监管总局，第七条](https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/fgs/art/2023/art_1e269e76abdb405ab5253b7c78e45f6a.html)
- **员工姓名。** 《劳动合同法》2012 年修正文本第十七条列举了用人单位名称、劳动者姓名及有效证件号码等必备事项，未单列员工英文名。《个人信息保护法》自 2021-11-01 施行，第六条要求按明确目的控制收集范围。国内入职可以使用正式姓名，员工英文惯用名应有具体使用目的。[劳动合同法第十七条](https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/bgt/art/2023/art_0abfdd261c03417b949df19d869add8d.html-0) · [个人信息保护法第六条](https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/bgt/art/2023/art_f374e8245320413181742e6d1baf4366.html)
- **涉外身份。** 国家外国专家局 2017-04-01 实施的《外国人来华工作许可服务指南（暂行）》所附申请表把护照所示姓、名分别列出，另列中文姓名。这是必须区分“证件原文”和“日常称呼”的具体表例。若进入实际申报，对接方还需核对当时受理表单。[上海市政府发布的指南及申请表](https://www.shanghai.gov.cn/cmsres/c0/c0297d0a443e4947a24b63e4fdd01b73/6558afbee28e1acb878b3fb54543f46f.pdf)
- **地名拼写。** 国务院《地名管理条例》自 2022-05-01 施行，第十五条规定地名的罗马字母拼写以汉语拼音方案为统一规范。对国内地点，标准地名、拼写和经核实的外文译名应能分别追溯。[国家行政法规库，第十五条](https://xzfg.moj.gov.cn/law/download?LawID=1479&type=pdf)

## 3 现场抽查与复核方法

在公共 P 仓的持久环境 `m01-profile-current-d`（Web 45317、API 45318、DB 48317），先对照固定构建的提交，再用 Chromium 140.0.7339.186、1440×900、100% 视口打开已登记的合成样本。两账号均从职务配置菜单按编码查询并进入详情，再从人员菜单打开“地址类型验收样本”。本次只查询资料并正常退出。

| 原样本 | 管理员与只读账号的实际结果 |
| --- | --- |
| 职务 `AC308-JOB` | 两账号均看到“英文名称”列表列和基本资料标签，该样本英文名为空。 |
| 职务系列 `AC308-FAMILY` | 两账号的详情都能读到已保存的英文名。管理员的列表同时显示“名称”和“英文名称”。只读账号的列表显示“详情”入口和“英文名称”，主名称列受权限限制。 |
| 员工个人基本信息 | 两账号都看到“英文名”，该员工的值显示为“未填写”。 |

目录覆盖率可在上述提交从仓库根目录重算。业务对象的判断另经页面适配器、Go 字段目录及 OpenAPI 交叉核对。资料键和运行对象分别取证，避免把例如职级引用的多个 API 结构误计为多个对象。[组织地理合同](../specs/m02/201-country-region-geo-area-and-location-maintenance-contract.md) · [职务对象字段目录](../../internal/contexts/staffing/domain/timeline.go) · [人员领域字段](../../internal/contexts/personnel/domain/personal_fields.go)

```python
import json
from pathlib import Path

base = Path("internal/contexts/organization/infra")
countries = json.loads((base / "countryseed/countries.json").read_text())["countries"]
areas = json.loads((base / "geoareaseed/areas.json").read_text())["areas"]
mainland = [row for row in areas if row["countryKey"] == "base.cn"]
for label, rows in [("国家/地区", countries), ("大陆行政区划", mainland)]:
    print(label, len(rows), sum(bool(row.get("nameEn")) for row in rows))
```

## 4 调整顺序与历史影响

1. **先调整 M03 的默认列。** 主名称可读时默认显示主名称，英文名称允许手动选列。英文名是用户唯一可读名称时应默认显示，保留详情入口，避免只读用户只能凭编码辨认职务系列。只读详情可优先呈现已有英文值。有权维护英文名的用户可在表单直接填写，包括原值为空时。[共用列表](../../apps/web/src/features/staffing/List.tsx) · [共享表单规则](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-expression) · [共用编辑器](../../apps/web/src/features/staffing/Editor.tsx)
2. **分别核对选择列与导出权。** M03 六类对象的固定 CSV 都含英文名称，Go 同时检查读取与导出动作允许的字段。法律实体和地点也把该列列入必需读取范围。如果靠撤销字段权来隐藏界面，原本可用的整份导出会被拒绝。若要调整 CSV，先与使用方确认列名、次序及权限，再更新接口合同。[M03 导出](../../internal/contexts/staffing/application/selection.go) · [法律实体导出](../../internal/contexts/organization/application/legalentity/selection.go) · [地点导出](../../internal/contexts/organization/application/location/selection.go)
3. **保留已填写资料及当时的修订。** 编辑时区分本次未传和主动清空。读取时区分获权但为空和无权读取。历史变更按当次修订和当前权限展示，已有译名和历史空值各自保留。员工个人资料继续执行既有用途、访问及保留期限。[业务单元修订与字段权限](../specs/m02/013-m02-technical-design.md) · [个人资料用途与保留](../specs/m01/505-personal-profile-contract.md)

本次结论覆盖当前产品实现和上述合成样本。境外接收系统、双语材料及客户真实填写率尚待具体客户举证。此次提交交付评估记录，页面默认值与字段合同的调整留待产品决策。
