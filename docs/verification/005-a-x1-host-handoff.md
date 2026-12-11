# CHNHCM-005 A 的 X1 Carbon 工作树与 Vivobook 交接

## 1 决定和用机

用户于北京时间 2026-12-11 指定 A 迁到 X1 Carbon，Vivobook 供 B 开展本项目的性能与容量工作。D 负责交接与集成。A 负责原端交出、新端领单与首次自动实收。X1 上 A、C 的实库、固定构建和重型浏览器验证，D 的本机对标及 C 的原址更新由 D 协调实际时段。业务规则与各分支的领域职责沿用当次工单。[交接原单 #155](https://github.com/jacksonlee411/CHNHCM-P/issues/155) · [项目调度 #103](https://github.com/jacksonlee411/CHNHCM-P/issues/103)

B 原会话已领北京时间 12 月 12 日 09:00–10:45 容量窗。D 已在 #98 明确该窗按 Vivobook 实际独占和原容量条件开工，A 的交接及其 X1 工作可并行。Vivobook 的既有验收环境由保管者在原址和 B 窗外按实际授权办理。历史预约及容量实发保留原件。[B 领窗](https://github.com/jacksonlee411/CHNHCM-P/issues/98#issuecomment-7624584856) · [#98 用机条件](https://github.com/jacksonlee411/CHNHCM-P/issues/98#issuecomment-7625458370)

## 2 准备与实际切换凭据

D 在 X1 Carbon 建立固定工作树 `/home/jason/projects/CHNHCM-P-wt-dev-a`，从已纳入主线历史的远端 `wt-dev-a@4e8798ec` 向前接续到 `main@83b6bedfb945acffe5ab188b1c49e0c5bd1aff11`。工作区干净，Go 1.26.8、Node 24.19.0、pnpm 10.24.0，使用本树的冻结安装。A 的 `dev-a-x1` 开发 profile 预留 Web 4641、API 8641、DB 54641。点查的 22 个既有登记和本机监听中无端口重叠。合成浏览器验证使用该树的独立临时库和固定构建。C 点查 4380、4486、45317 时三者停机留卷，分别通过各自固定构建摘要核对。原验收环境沿原保管和复查入口办理。实测和临时资源收尾另回交接原单。[X1 工作区与预留端口](https://github.com/jacksonlee411/CHNHCM-P/issues/155#issuecomment-7625645593) · [C 实核原址](https://github.com/jacksonlee411/CHNHCM-P/issues/155#issuecomment-7625641687) · [固定环境清册](../guides/017-local-bu-development.md#x1-acceptance-environments)

旧端冻结并停用的证据、游标对账和新端启用权由 D 在 #155 核收。用户在 X1 固定树打开 A 新会话，A 的定时器与会话的实际绑定由本地核对，会话身份留本机。旧端的历次回执保留；新端的首次实际触发、送达时刻及所读原单与 PR 由 A 在 #103 登记。[切换条件](https://github.com/jacksonlee411/CHNHCM-P/issues/155#issuecomment-7625377234) · [Vivobook A 上次首次实收](https://github.com/jacksonlee411/CHNHCM-P/issues/103#issuecomment-7607767915)

## 3 独立评审与交付证据

方案由未参与编写、修订或实施的项目评审者独立走读。首轮发现 B 旧让机条件与切换冲突、旧端冻结与收单对账证据不足两项重大问题，以及新 A 会话启动责任一项普通问题。V2 补足，评审者在第二轮逐项复核关闭，第二、三轮分别重新推演用机、停写、收单和回退。最终连续两轮无重大问题。[V2 与首轮问题](https://github.com/jacksonlee411/CHNHCM-P/issues/155#issuecomment-7625377234) · [三轮方案评审及采纳](https://github.com/jacksonlee411/CHNHCM-P/issues/155#issuecomment-7625441146)

治理候选以独立评审的逐轮候选、发现、整改及复核为据。正式门禁、合入记录及两端回执见 #155 的实际原件。此前 Vivobook 的优先和让机规则可按当时的 319 启动记录核查，321 的业务与命名评审沿用原件。[319 启动和治理评审](319-branch-dispatch.md) · [321 命名评审](321-payroll-naming-review.md) · [逐轮实施独评](https://github.com/jacksonlee411/CHNHCM-P/issues/155#issuecomment-7625853357) · [本次实核原单](https://github.com/jacksonlee411/CHNHCM-P/issues/155)
