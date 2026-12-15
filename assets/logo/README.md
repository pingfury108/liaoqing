# 聊轻 Logo（SVG）

品牌图形：**对话气泡 + 叶片**（气泡代表聊天与附件，叶片代表“轻”）。
主色：晴蓝 `#4C8DFF` → 中蓝 `#2E8BF2` → 青绿 `#22BFA0` 渐变；墨色 `#1C1C1E`。

预览页：`designs/liaoqing-logo/index.html`（本地起静态服务后打开）。

## 文件

| 文件 | 用途 | 说明 |
|---|---|---|
| `liaoqing-app-icon.svg` | 应用图标 / Favicon | 1024 画布，主体 824 + 圆角 186（macOS 图标网格），透明圆角外区域；可直接导出 PNG / `.icns` |
| `liaoqing-mark.svg` | 品牌图形（透明底） | 渐变气泡 + 白色叶片，viewBox `242 258 540 508`；用于顶栏、关于页、网站 |
| `liaoqing-mark-mono.svg` | 单色图形 | 使用 `currentColor`，内联到 HTML/Go 模板时随文字颜色变化；外链 `<img>` 时为黑色 |
| `liaoqing-lockup.svg` | 横向组合（浅底） | 图形 + “聊轻”字标，字色 `#1C1C1E` |
| `liaoqing-lockup-on-dark.svg` | 横向组合（深底） | 字色 `#F5F5F7` |

## 使用约定

- 不拉伸、不旋转、不重新上色；需要单色时用 `liaoqing-mark-mono.svg`。
- 图形四周留白 ≥ 图形宽度的 1/4；最小尺寸：应用图标 32px，品牌图形 16px。
- 浅色背景用 `liaoqing-lockup.svg`，深色背景用 `liaoqing-lockup-on-dark.svg`。
- 横向组合里的“聊轻”字标是系统字体（`PingFang SC`）文本；若目标环境可能缺少中文字体（如网页截图/CI 渲染），发布前把 `<text>` 转为路径。
- 需要其他尺寸 PNG：用 `rsvg-convert` / `resvg` / Chrome headless 对 SVG 导出即可（例如 1024、512、256、128、64、32、16）。

## 代码引用示例

```html
<!-- 页面 / README -->
<img src="assets/logo/liaoqing-mark.svg" width="28" height="26" alt="聊轻">
<img src="assets/logo/liaoqing-lockup.svg" width="180" alt="聊轻">

<!-- 单色图形（内联以继承 currentColor） -->
<span style="color:#007aff;width:22px;display:inline-block" aria-hidden="true">
  <!-- 粘贴 liaoqing-mark-mono.svg 的 <svg> 内容 -->
</span>

<!-- Favicon -->
<link rel="icon" type="image/svg+xml" href="assets/logo/liaoqing-app-icon.svg">
```

```css
/* 顶栏小图标尺寸（保持原始宽高比 540:508） */
.lq-mark { width: 24px; height: 22.6px; }
```
