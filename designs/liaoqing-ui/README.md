# 聊轻 · UI 设计原型

单文件交互原型：`index.html`（无外部依赖，适合通过本地 HTTP 服务打开）。

```sh
pnpm dlx serve designs   # 或任意静态服务器，打开 /liaoqing-ui/index.html
```

- 设计尺寸 1100×720，演示数据为示例；视觉对齐 MyGo 原生 `ui` 的 macOS 系统风格（浅/深色跟随系统）。
- 顶部控制条：主题（自动/浅色/深色）、场景（正常/扫描中/无权限/不支持 4.x/无数据）、微信运行中开关、视图（会话/隔离区）。
- 可交互路径：点击会话切换详情 → 排序切换 → 勾选文件（含跨会话硬链接「共享 ×2」「外部硬链接」）→ 底栏可释放提示 / 「选择全部链接」→「清理…」确认弹窗（默认焦点取消）→ 移入隔离区 Toast → 隔离区页「还原此批」「永久删除…」（二次确认）。
- URL 参数（便于回归截图）：`?theme=dark&scenario=ready&session=8b21e0f4c39a&sel=s1f1,s1f2&dialog=cleanup&wechat=1`，`seed=quarantine` 可预置一个隔离批次。
- 详细实现方案见 `docs/plan.md`（含与 MyGo `ui` 控件的映射、口径、清理状态机与测试计划）。
