# CHNHCM-321 薪资组更名与薪酬术语对照评审

## 1 取证与范围

2026-12-09，D 以 `wt-dev-d@9f8c84e4f5ec312a687c693b36b50206da5cba89` 复查[原 320 的本机取证](320-mainland-payroll-review.md#native)、[321 路线图](../plans/321-mainland-payroll-peoplesoft-roadmap.md#name-plan)和现行术语源数据。用户决定的首选名为「薪资组」。其他候选按所属批和两份规格办理。本次范围覆盖命名决定、术语表、现行合同文字及实施规划。

| 来源 | 本次查验 | 能证明的内容 |
| --- | --- | --- |
| 本地 HRMS 9.1 中文 PIA 的原保存件 | 复读任职薪资、薪资计划、薪酬、收入、薪酬代码、累加器、处理列表、扣减欠款、结果等页。薪资、薪资计划、薪酬三份摘要前缀分别为 `0387e52e118a`、`b3cdb4caace6`、`84332d69f8ac`。 | `JOB_DATA` 及 `GP_RSLT_CAL_RUN` 可见「薪资组」，`GP_PROCESS` 可见「处理列表名称」，`GP_EARNING` 可见「生成控制」，累计配置与结果用词不同。原件仍由 320 的仓外受限目录保管。 |
| CubeBox `2deaf9276086f68e07aaa0c2cf7f35025046a9ee` | 108 的 24 个组件、48 份页面提取及配套 48 张截图逐件核摘要，读取配置页的中文控件。008 按固定索引核模板、员工自助、运行控制、纳税报告等的文字与观察层级。 | 108 P02 为「薪资组名称」，P03 为「适用资格组」，P07 为「取整规则」，P12 为「处理列表成员」。008 自助有「查看所有薪资单」，当次列表为空；税报及工资运行的参数页各按其观察范围使用。 |
| Oracle HCM 9.2 Update Image 56 | 核对 Global Payroll 的 Pay Group、Eligibility Group、Rounding Rule、Generation Control、Process List、日历组、扣减，以及中国薪资单模板等章节。 | 用英文对象及行为核同义或差异。9.1 中文以原页面为准，各批仍要复查当时最新的公开版本与可用翻译。[Oracle HCM 官方目录](https://docs.oracle.com/en/applications/peoplesoft/human-capital-management/index.html) |

旧版截图、已关闭工单、受测代码及原验收继续按各自版本查阅。现有产品中的业务用语在本次被列入批次，页面更新与工资回归由实际承接分支办理。
