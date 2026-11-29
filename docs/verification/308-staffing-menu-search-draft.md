# CHNHCM-308 重选职务菜单后的搜索草稿复验

## 1 首次失败

PR #51 的首次运行受测提交为 `99d8fee75fe4660f3b0179d789fde775d5dfbb5c`，目标基线为 `8753107c1e89ef759f8975b9415056ffd8894923`。远程 quality、集成汇总和 15 个浏览器分片通过。第 16 分片通过 33 项，余下的「310 job reader 原生缩放」在 200% 下找不到自己刚搜索的职务。首败截图显示搜索框为空、列表仍显示其他职务。[首次 CI](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/46224164279) · [失败分片](https://github.com/jacksonlee411/CHNHCM-P/actions/runs/46224164279/job/141227719194)

## 2 本地复现与修复

在独立临时 profile 中创建足以填满首页的其他职务。只读者从正常菜单进入职务列表，按样本编码查询，打开列筛选，浏览器后退，重选当前职务菜单，再输入同一编码并点击查询。普通速度下原完整用例连续三次通过。将 Chromium 的 CPU 降速设为 4 倍，在固定构建的原生 200% 下首轮即重现相同的目标链接断言失败。

浏览器先进入新的历史条目，输入框收到了完整编码。随后同地址导航完成渲染，搜索框被重置。点击查询发出的真实 GET 只有页码和页大小。职务配置列表现沿用业务单元列表的处理方式，同地址重选时保留搜索草稿。浏览器前进或后退时，输入仍按目标地址恢复。[职务配置列表](../../apps/web/src/features/staffing/List.tsx) · [业务单元列表](../../apps/web/src/features/organization/DatedPages.tsx) · [搜索草稿合同](../specs/m02/012-m02-functional-and-interaction-design.md#m02-ui-query-state)

## 3 修订后的复验

保留原临时数据库并更新固定前端构建，以 Chromium 的同一降速条件重复「搜索、打开筛选、后退、重选菜单、再查详情」12 轮，每轮两次查询都发送正确的样本编码，共 24 次。新增仓内用例还核对了只读者重选当前菜单后保留未应用的草稿，点查询才按该编码读取，浏览器后退时回到地址中的空关键词。[职务菜单回归](../../tests/e2e/staffing308.spec.ts) · [310 原生缩放用例](../../tests/e2e/staffing310-zoom.spec.ts)

7 项正式 Chromium 用例全部通过。包括新增菜单回归、既有查询及前进后退、职级阶梯和职务的管理员与只读者原生 200% 缩放，以及只读者 1440×900 的完整职务流程。原失败用例沿用原断言和超时，回归通过后回收自有临时环境。[桌面用例](../../tests/e2e/staffing310.spec.ts) · [PR 检查记录](https://github.com/jacksonlee411/CHNHCM-P/pull/51/checks)
