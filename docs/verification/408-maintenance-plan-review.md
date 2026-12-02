# CHNHCM-408 分阶段维护方案评审

2026-12-01，以 wt-dev-e 的 15f13705bbc4876e2933c7135212c6a2fbe9f221 和工作区新方案为评审对象。核对了 [213 已采纳评估](213-backoffice-maintenance-design-review.md)、[505 地址类型](../specs/m01/505-personal-profile-contract.md#profile-address-types)、[201 地理目录](../specs/m02/201-country-region-geo-area-and-location-maintenance-contract.md#m02-br-211) 及 [408 计划](../archive/plans/408-catalog-maintenance.md)。

首轮发现三处须细化。区划旧恢复行若继续用 BU 的严格恢复前提，则删除 09007 的误停会被拒绝。删除回执只写所选行会把返回定位指向不再属于现行来源的行。地址类型的更名、调序和停用可同笔保存，回退整个修订会丢失其他资料。[时间线](../../internal/contexts/organization/domain/dated/candidate.go) · [地点现行回执](../../internal/contexts/organization/application/location/commands.go) · [地址类型当前写入](../../internal/contexts/personnel/infra/postgres/address_types.go)

修订后复核通过。方案规定旧恢复行的独立资料按原日保留，采用者按原修订读取。被删修订和原日适用记录分别用于原件及返回。地址类型在锁内保留名称排序，删除留在原修订链。查看、更正和目录删除权分别判定，旧回执按原号查回。阶段二至五依次处理五类职务目录、组织地点和主体、薪酬制度及 45 类全表。第一阶段三个对象均有正常菜单、数据前置、独立预期、异常及固定环境边界。本次结论为方案通过。
