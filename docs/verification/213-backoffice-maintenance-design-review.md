# CHNHCM-213 后台维护、删除记录与多段启停评估

2026-12-01，在固定工作树 `wt-dev-e`，以 `0025a430c792cd2a9fadefd8c5a77740adc7ba57` 的合同、页面和 Go 代码为基线。407 已按当时合同验收 45/45 并归档。本次审阅用户对后台维护的四项决定及其影响。下表的扩围建议供决策，产品实现差异单列在第 2 节。[406 对象原表](data/406-detail-object-survey/objects.csv) · [407 最终验收](407-detail-templates-phase3.md)

## 1 对 45 类对象的判断

判断依据是停用后同一身份再次生效会改变什么业务结果。词表选项可以只设一次起用和停用。名称、成员、规则或金额的历次调整仍须准确定位。涉及实际运营、任期或授权时，还要能回答某一天能否任职、引用、计薪，或某个时刻有无权限。[选用日期与维护动作](../architecture/316-object-and-configuration-models.md#selection-date)

| 406 类型键 | 判断及范围 | 对业务与历史的影响 |
| --- | --- | --- |
| `addrtype`、`country`、`geo` | **已决定单区间。** 个人地址类型、国家／地区、行政区划及地址分区均取消目录多段启停。 | 名称逐条更正，误增停用直接删除。已有住址、地点沿原修订读当时的名称和路径。新选仍须核对日期和权限，有上级的区划还须核对祖先资格。[505 地址类型](../specs/m01/505-personal-profile-contract.md#profile-address-types) · [201 地理目录](../specs/m02/201-country-region-geo-area-and-location-maintenance-contract.md#m02-br-208) |
| `function`、`family`、`job`、`grade`、`ladder` | **建议优先取消目录的反复启停。** 职类、职务系列、职务、职级、职级阶梯现有合同接入了停用、恢复和成对期间。 | 每个身份可用一次起止表达退出选用。仍按日保留职务的职类和系列、可用职级，以及阶梯成员和顺序。删除误停后扩大可用期间时，仍核对真实的上下游引用。[308 职务基础](../specs/m03/308-job-foundation-contract.md) · [310 职级与阶梯](../specs/m03/310-grade-ladder-contract.md) |
| `legal`、`location` | **建议把法律实体基础档、企业地点名录的选用改为单区间。** 两类当前都支持固定启停期间。 | 法律实体的登记资料与允许担任用人单位等用途分别维护。地点如确有停业再开，须保留真实运营期间，岗位要求地点覆盖任期。落地时须先能在停业日拒绝无效岗位安排，不能把任用空档填平。[207 法律实体及用途](../specs/m02/207-legal-entity-design.md#legal-entity-purpose-handoff) · [312 岗位引用](../specs/m03/312-position-contract.md) |
| `enterprise`、`bu`、`dept`、`position` | 企业、业务单元、部门、岗位宜保留已有业务后果的运营期间。普通名录不再另加多段开关。 | 企业首日限制下属资料，部门的整个启用期须由 BU 和行政上级覆盖，岗位期间约束任职和编制。暂停新增调入、停岗、撤编分别有自己的结果。[011 组织记录](../specs/m02/011-m02-business-requirements.md) · [118 部门](../specs/m02/118-department-business-requirements.md) · [313 编制](../specs/m03/313-position-capacity-contract.md) |
| `rate`、`plan` | 职级薪酬标准和薪酬计划建议按制度版本生效、结束及后续新版本办理，省去单独的目录式反复启停。现行 211 明确支持重新启用。 | 若标准三月真实停用、四月再适用，三月必须保留缺口。依赖它的计划须完整覆盖用期，个人核定保留实际采用的标准、计划和金额。[211 薪酬配置](../specs/m09/211-compensation-configuration.md#m09-br-005) |
| `purpose`、`staffrule`、`component`、`scope` | 法律实体用途及绑定、任职与占编规则行、计划组成项和适用范围无须增加独立多段启停。 | 分别维护用途关系的期间、整份规则或所属计划的版本。单个行的改变不得抹去当时实际采用的版本。[207 用途](../specs/m02/207-legal-entity-design.md#legal-entity-purpose-handoff) · [313 任职与占编](../specs/m03/313-position-capacity-contract.md) · [211 计划组成与范围](../specs/m09/211-compensation-configuration.md) |
| `hierarchy`、`quota` | 岗位汇报关系、部门及岗位额度保留业务起止和多次变更。 | 一天向谁汇报、是否撤编、核定为零或后来再核，都有可查的业务后果。[312 汇报关系](../specs/m03/312-position-contract.md) · [313 额度](../specs/m03/313-position-capacity-contract.md) |
| `person`、`document`、`address`、`contact`、`relative`、`education`、`credential`、`bank` | 人员及七类个人明细无需目录多段启停。 | 更正、移除误增资料、主要标记、证件或凭证期限均按本人和所选行办理。地址类型的选用规则不改变个人地址的保存单位。[505 个人资料](../specs/m01/505-personal-profile-contract.md) |
| `employment`、`assignment`、`action`、`contract`、`appoint`、`appointrow`、`observation`、`offer`、`award` | 工作关系、任职、人事办理、合同、任用原单及名单行、出勤原件、招聘录用、个人核薪按业务事实维护。 | 再聘建立新的关系段，续订可查前后合同，原单、人员行及工资核定保留当时的采用。保留这些期间、办理和修订，无需目录启停开关。[407 九类办理及原件](407-detail-templates-phase3.md) · [406 对象合同与入口](data/406-detail-object-survey/objects.csv) |
| `role`、`scopeDef`、`fieldDef` | 角色、范围策略、字段策略按已发布版本使用，无需为同一版本增加反复启停。 | 新版本由具体授予显式采用。停用原版会影响仍绑定它的授权，必须保留其实际生效结果。[028 角色和策略](../specs/x03/028-local-account-and-authorization.md#x03-br-005) |
| `account`、`grant`、`mandate` | 保留账号按实际时刻停用、重新启用。每份业务授予、管理职责保留自己的生效、到期和收回。 | 账号恢复仍是同一主体，旧会话失效，已收回的授予维持原结果。撤销一份授权只结束该份，另一份仍按自身期限判权。[028 账号与授权](../specs/x03/028-local-account-and-authorization.md) |

## 2 已决定规则与受测版本的差异

- **维护输入与删除。** 上轮建议的「填写依据后一次提交」增加了普通维护没有要求的字段，区划批量更正也超出当前任务。现行 213、012 和需求模板规定直接维护、删除所选误增记录并查日志。未来撤销审批获批后触发同一个删除处理。来源已签发的业务原件、真实终止或收回授权另按原业务合同办理。[213 后台维护](../adr/213-administrator-maintenance-and-effectivity.md#maintenance-actions) · [012 页面动作](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-actions) · [需求模板](../templates/business-requirements.md)
- **个人地址类型。** Go 当前已保存首日和一个可空停用日。旧表单在「更正地址类型」调整或清除停用，仍须把误增停用的操作改为从选中记录直接删除并回查日志。只删除停用安排，即使改名和停用曾在同一修订保存，名称仍保留。旧项的停用日期未知时保留未知范围，不能用首次生效日充当停用日。[Go 单区间](../../internal/contexts/personnel/domain/address_type_period.go) · [现有编辑表单](../../apps/web/src/features/personnel/AddressTypeEditor.tsx)
- **国家／地区与行政区划。** 受测 Go 分别接收停止和重新启用命令，普通写入未接删除。后续实施须同步页面和 Go 写入口。区划可逐条更正名称，以后开放的资料同样逐条更正，当前代码、层级和父节点仍为受控字段。删除一条误增停用后，只对新的资格判断采用剩余事实，旧地址采用及原提交仍可读。[国家命令](../../internal/contexts/organization/application/country/candidate.go) · [区划命令](../../internal/contexts/organization/application/geoarea/candidate.go) · [区划更正与删除](../specs/m02/201-country-region-geo-area-and-location-maintenance-contract.md#m02-br-211)

**09007 可区分误停和真实停用。** 407 样本中，2026-11-30 为「連江縣」，12-16 停用，12-17 的独立资料为「連江縣1」。若 16 日确为误停，按新设计在副本中只删除 16 日停用。其他资格满足时，16 日可选「連江縣」，17 日仍取「連江縣1」，旧来源和删除日志可查。若停用真实，则 16 日仍不能新选。若 17 日的名称也抄错，直接更正 17 日那一条。本轮未改动固定环境中的样本。[407 样本与原构建](407-detail-templates-phase3.md) · [201 目录维护合同](../specs/m02/201-country-region-geo-area-and-location-maintenance-contract.md#m02-br-211)

## 3 复核范围

用 406 CSV 的「类型键」逐项比对本报告表格第一列，45 个键各出现一次。再从共享标准、需求模板复查到 M01、M02 对象的页面、Go 命令及原件读取合同。复审时将日期填错的办理限定在各对象允许的日期更正范围内，区划继续只开放获准的显示字段。

初稿的仓库入口超过 8 KiB，精简后为 8,187 字节。`make docs` 的 217 项测试和仓库结构检查通过。目录生成一致性与 `git diff --check` 通过。此次结论限于规范和设计。国家及区划的单区间入口、三类对象的误停删除及新构建实页验收尚待实施。
