# CHNHCM-321 第 2 批联合方案独立评审

## 1 实际派工

北京时间 2026-12-12，按用户授权从 `main@a710b2c6999e11007ba10933380047a5585b8075` 开始第 2 批。四张产品实施单及 B 的容量验收单各设一个牵头。A、C、E、F 本人已在各原单领单。B 在 Vivobook 原会话优先办理 #98。D 已预排 A 在 X1 本机核 PeopleSoft/CubeBox，实际起止和编辑页证据由 A 在 #161 回填。P53 的 E、F 先核现行原件及公开接口。4380 由 C 保管。[派工和实际领单登记](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7627278089) · [整批交接原单](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7627298723) · [A 取证窗口](https://github.com/jacksonlee411/CHNHCM-P/issues/161#issuecomment-7627459813) · [B 的 #98 提前开窗](https://github.com/jacksonlee411/CHNHCM-P/issues/98#issuecomment-7626508717)

## 2 联合方案三轮复核

独立评审者 `placement_review` 未参与 322、323 的编写和整改。三轮逐次检查业务结果、事实所有者、消费身份及实际可交接边界。C、E、F、A、B 的对象规格及产品实测分别在其原单办。评审方法与关闭条件按 [003](../adr/003-implementation-stages.md#independent-review-rounds)。

| 轮次与受评版本 | 所查内容、整改与独立复核 | 连续无重大 |
| --- | --- | --- |
| 1 · `ca91246dccd4ec38264b3c84be039606baba4569` | 重大 3、普通 3。分别检查混用输入动作、停止范围，确认撤回及其对缺勤覆盖的后继结果，以及多来源、M13 和读权。普通项覆盖稳定规则 ID、独立数字边界和 012／137 验证入口。D 在 `9e0fd727` 修订，第二轮逐项复核关闭。[首轮和整改](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7627562321) | 0 |
| 2 · `9e0fd7271065a5cf8d7ff6e4e9a91f6c3be41623` | 重大 0、普通 2。重走现有出勤、计薪动作和 322 的六个联验案例。发现已获权的停止动作与 300 元资格覆盖同场，以及 Worktime 直接 GET 的来源权限缺少独立判据。D 在 `f0ff0405` 补齐，第三轮关闭。[第二轮和原件交接](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7627619969) | 1 |
| 3 · `f0ff0405fdc3d7297f73558c93bd3de906257dd7` | 重大 0、普通 0。推演同场 300 元、合法停算无行、撤停恢复 300 元及日历排除。另分别推演有、无 Worktime 来源权的读者走当前与原修订 GET，以及仍获权的工资原件和 Go 内部采用。逐项复核六个案例与独立数值预期，核该候选的目录和差异，Git 树为 `12c7dbdde6ef54812115f18b04a180585fd4caae`。两项普通均关闭，方案可采纳。[第三轮与采纳](https://github.com/jacksonlee411/CHNHCM-P/issues/157#issuecomment-7627694255) | 2 |

## 3 交付与产品证据

当前记录对应方案采纳。D 的文档与派工候选按实施后阶段从第一轮独立评审。A、C、E、F 各交本域产品候选，C 根据 322、323 汇总真实接口、合成样本、修订与原号、角色和浏览器结果，4380 原址复验另行回执。B 在 #98 当窗实际收尾、正式输入入口可用及 D 排定独占窗后，按 #162 交规模、防重和复测证据。各阶段的实际候选、评审、合入和留卷记录见本批及相应分支原单。[322 业务规则](../specs/m10/322-payroll-input-batch2-business-scenarios.md) · [323 技术规格](../specs/m10/323-payroll-input-batch2-integration-contract.md) · [D 实施原单](https://github.com/jacksonlee411/CHNHCM-P/issues/157) · [B 容量验收单](https://github.com/jacksonlee411/CHNHCM-P/issues/162)
