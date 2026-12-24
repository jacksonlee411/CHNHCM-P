# cmd/worker

当前没有常驻后台任务。第三批常规工资仅按 [325 第 6 节](../../docs/specs/m10/325-regular-net-pay-integration-contract.md#6-本地合成渠道独立原件的受理) 使用单次本地受理程序。仅在本树临时实例通过 scripts/local-bu.py 的 local-channel 命令指定 LOCAL_TEST 和已归档原件摘要。签发人登记与外部原件由独立出具方保存在临时实例的私有 channel 目录。普通服务不编入写端。受理后仍由出纳、扣缴经办按原菜单核对到账与确认所得。

018 已退役提交证据采集程序；Outbox 只在业务事务内保存，实际投递消费者另行实施。
