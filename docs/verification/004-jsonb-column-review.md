# CHNHCM-004 JSONB 字段选型与存量核对

## 1 范围与基线

2026-12-04 在 `wt-dev-f` 的 `5e4ef69fe7e5d7ff803aa36ec2f49a971ecd1ace` 基线上复核此次规范修订。用户要求除明确授权的 JSONB 字段外，一律使用具名列或明细表。本次决定未指定任何例外列。规则和有效授权统一在 [004 第 4.1 节](../architecture/004-repository-layout.md#jsonb) 查阅。

只读核对 `m01-profile-f` 的 PostgreSQL 18.6 系统目录。迁移账本有 80 个已应用的正版本号，最高为 81。**126 个 JSONB 列分布在 13 个业务 schema 的 106 张基表，JSON 列为 0。** 用下节 SQL 取得的 126 个完整列名与前次逐列调查全部一致。其中无 JSON 数组、域包装列或物化视图列。普通视图和运行时组装的 JSON 不计入物理列。该数字记录这个基线上的存量，后续以逐列差异复核。

## 2 如何复查物理列

在迁移前后分别执行下列只读查询，按模式、表、列和类型比较完整结果。即使列总数相同，也能查出删去旧列后在别表新增的 JSONB 列。SQL 数组和域类型按其元素类型及基础类型展开。对同一列新增业务键、改变用途或改用文本序列化，还须在迁移、Go 写入和消费查询中核对。

```sql
WITH RECURSIVE json_types(oid) AS (
    SELECT oid FROM pg_catalog.pg_type
    WHERE oid IN ('pg_catalog.json'::regtype, 'pg_catalog.jsonb'::regtype)
    UNION
    SELECT t.oid FROM pg_catalog.pg_type t
    JOIN json_types j ON t.typbasetype = j.oid
                      OR (t.typcategory = 'A' AND t.typelem = j.oid)
)
SELECT n.nspname AS schema_name, c.relname AS table_name,
       a.attname AS column_name, a.atttypid::regtype AS column_type
FROM pg_catalog.pg_attribute a
JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
JOIN json_types j ON j.oid = a.atttypid
WHERE c.relkind IN ('r', 'p', 'm') AND a.attnum > 0 AND NOT a.attisdropped
  AND n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
ORDER BY n.nspname, c.relname, a.attname;
```

## 3 逐项评审

| 事实或拟议变更 | 按 004 第 4.1 节核对的结论 |
| --- | --- |
| 工资组修订 `payroll.group_revision.details` 的 `payDay` | 现有代码单独取值并转整数，用来比较日历采用的工资组修订。该值应建为修订上的整数列并约束在 1 至 31。旧日历仍按原工资组修订取值。[工资组读写](../../internal/contexts/payroll/infra/postgres/groups.go) |
| 付款指令 `payment.attempt.lines` | 现有到账、退回均逐行匹配行 ID。收款行应建明细表并绑定实例和原指令，保留行 ID 及原回执行的关联。[指令和渠道回执](../../db/migrations/00075_payroll_settlement.sql) · [逐行办理](../../internal/contexts/payment/infra/postgres/payments.go) |
| 职务原来源 `staffing.job_source.snapshot` | 还原原件要知道该来源包含哪些记录、使用哪一版。应保存准确修订及成员关系。使用今天的职务头重建旧原件会丢失历史。[职务来源与修订](../../db/migrations/00017_staffing.sql) |
| 按 M02 早期 Outbox 描述新建 `structural_changes jsonb` | 基线未查到该物理列。013 已明确现行物理布局由第 3.1、6.3 节持有。第 4.4 节的早期表示不能授权再建 JSONB 列。[M02 技术合同](../specs/m02/013-m02-technical-design.md#44-源事件和实际引用) |
| 复制已有带 JSONB 的表，或仅改 Go 写入、给旧 `details` 增加固定业务键 | 两种设计都须改用具名列或明细表。在第二种情形，迁移前后的系统目录完全相同。 |
| 新接外部回执，内部文档由对方定义，协议版本和接收时间供本系统查询 | 协议版本、接收时间单列。只有确须整体保留的可变正文可以提出逐列例外。未取得该物理列的明确授权时，仍执行默认规则。此例为假设。 |
| 部门批量查询传入 JSON 并展开成具名的 ID、日期 | 查询参数未落为 JSONB 列，按输入合同使用即可。[部门查询参数](../../internal/contexts/organization/infra/postgres/department_segments.go) |

本次复核覆盖上列现行代码和规则判例。现有 126 列的物理改造、历史回填与迁移验证由各对象的实施变更承担。前次 004 对接口和原号查回的结论按[原复验记录](004-domain-contracts-and-replay.md)查阅。

## 4 文档检查

`make docs` 的 227 项脚本测试和仓库文档检查通过。`git diff --check` 通过。文档检查覆盖登记与入口，业务选型按第 3 节逐例自审。本次只读核对存量结构，未迁移业务数据。
