# 开发文档

[根 README](../README.md)定义 The World 的产品要求。实现状态以代码和对应运行证据为准。

| 阅读目的 | 入口 |
| --- | --- |
| 开发人生模拟 | [人生模拟详设](life-simulation-design.md) · [实现路线及验收](../task/life-simulation-roadmap.md) |
| 查阅旧版世界模拟 | [V2 架构概览](architecture-v2/PROJECT_V2_OVERVIEW.md) · [代码映射](architecture-v2/CURRENT_CODE_MAPPING.md) · [Demo 实施方案](demo/DEMO_IMPLEMENTATION_PLAN.md) |
| 维护写作兼容工作区 | [小说记忆原详设](../详设.md) · [核实与决策基线](详设_V1.1_核实与决策基线.md) · [记忆规范](memory_model_spec.md) · [小说续写路线](../task/roadmap.md) |
| 查阅工作台接口与验收 | [功能清单](features.md) · [验收](acceptance.md) · [问题记录](issues.md) · [M2/M3](api_m2_m3.md) · [M4/M5](api_m4_m5.md) · [M6/M7](api_m6_m7.md) |

`docs/acceptance-evidence/` 保留历次验收证据，`task/` 保留迭代和发布记录，`eval/` 保留评测夹具，`tools/` 保留脚本和整合资料，`opensource-ref/` 保留参考项目。旧架构文档中的目标、字段和步骤按各自版本解读。

运行配置样例位于 [milestone.yaml](../milestone.yaml)。[配置加载器](../internal/milestone/milestone.go)读取 `-data` 指定目录下的同名文件，缺失时使用内置默认。M1–M7 对应写作及工作台能力，V2 对应世界观察 Demo；部署开关和人生模拟开发阶段使用各自的记录。运行数据留在所选本地数据目录，迁移和测试使用独立副本。
