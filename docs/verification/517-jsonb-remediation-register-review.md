# CHNHCM-517 存量 JSONB 整改清单复核

## 1 范围与结果

2026-12-04 在 `wt-dev-f` 的 `5e4ef69fe7e5d7ff803aa36ec2f49a971ecd1ace` 基线上，按用户确定的范围复核规则与逐列清单。先前的规则限制存量列扩大用途，未要求所有不合规列逐项销项。004 本次增加强制整改和关闭条件，517 登记每个物理列的所属对象、整改去向、验收重点及当前状态。本次未实施数据库迁移。[现行规则](../architecture/004-repository-layout.md#jsonb) · [逐列清单](../archive/plans/517-jsonb-column-remediation.md#column-register)

## 2 清单完整性

以只读事务查询 `m01-profile-f` 的 PostgreSQL 18.6。先用系统目录列出普通表、分区表和物化视图中的 JSON、JSONB 及其数组、域包装，再用 `information_schema.columns` 与 `information_schema.tables` 独立列出基表列。两种结果和 517 的逐行完整列名三方一致。覆盖 13 个 schema、106 张基表、126 个 JSONB 列，漏项、多项和重复项均为 0。[系统目录查询](004-jsonb-column-review.md#2-如何复查物理列)

按每行的实际去向重算，61 列改具名列，42 列改具名列和明细表，22 列由不可变原修订与关系投影承接，1 列须核实历史后退役。126 行状态均为待整改。各行所链接的 126 处物理定义和 126 处读写或模型依据均已检查文件及行号。首轮发现六类选择草稿的依据指到函数前的空行，修正后复核通过。

## 3 销项边界

| 核对项 | 结论 |
| --- | --- |
| 工资组的原发薪日及支付主体绑定 | 原发薪日由整数列承接，支付主体的逐项绑定归工资组修订。按旧日历所用的工资组版本核对，不能用今天的发薪日解释旧日历。[发薪日及原修订读取](../../internal/contexts/payroll/infra/postgres/groups.go#L604) |
| 六类选择草稿共用查询类型 | 各自仅保存适用的筛选。职务有职务系列、职类与职类缺失条件，岗位有部门及下级范围。恢复时核对固定成员及当前权限，排序和分页不参与查询身份比较。[条件适用范围](../../internal/contexts/staffing/application/reads.go#L500) · [查询身份](../../internal/contexts/staffing/application/selection.go#L17) |
| 人员来源的核验列目前为空 | 当前写入传空，此次只读查询也只确认该固定库无非空值。其他应保留的旧来源仍须核实，发现历史值须先迁存。该列继续待整改。[写入点](../../internal/contexts/personnel/infra/postgres/write.go#L209) |
| 受理计划、增加替代列或冻结旧写入 | 三者均不足以销项。每行须记录迁移编号及原值、历史和相关消费路径的实库验证。004 的有效授权为 0 列。[销项条件](../archive/plans/517-jsonb-column-remediation.md#2-逐列销项条件) |

## 4 文档检查

`make docs` 的 227 项脚本测试和仓库文档检查通过，`git diff --check` 通过。登记表收录 517 为待启动的整改计划。上述结果验明文档、清单及基线，数据库迁移的通过数仍为零。
