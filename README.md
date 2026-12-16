<p align="center">
  <img src="assets/logo/liaoqing-app-icon.svg" width="128" alt="聊轻">
</p>

<h1 align="center">聊轻 · LiaoQing</h1>

<p align="center"><strong>给电脑版微信的聊天存储做一次体检：看清占用，清理可逆。</strong></p>

<p align="center">
  <a href="https://github.com/pingfury108/liaoqing/actions/workflows/ci.yml"><img src="https://github.com/pingfury108/liaoqing/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/pingfury108/liaoqing/releases/latest"><img src="https://img.shields.io/github/v/release/pingfury108/liaoqing" alt="Release"></a>
</p>

<p align="center">
  <a href="#下载安装">下载安装</a> ·
  <a href="#核心功能">核心功能</a> ·
  <a href="#微信-4x-无密钥文件分析">4.x 支持</a> ·
  <a href="#安全与隐私">安全与隐私</a> ·
  <a href="#开发">开发</a>
</p>

---

## 聊轻是什么

微信只告诉你“一共占了多少”，却不告诉你“哪个会话、哪类文件、哪个文件最占空间”。

**聊轻**是一款原生桌面工具（Go + [MyGo](https://github.com/egoist/mygo) 自绘界面，无 WebView）：

- 只读扫描微信本机附件目录，按 **会话 / 类型 / 文件** 列出占用排行
- 同时给出 **逻辑大小、去重后大小、预计可释放空间**，硬链接不会虚报
- 勾选不需要的文件 → **移入隔离区**（可还原）→ 确认后再 **永久删除**
- 不读取消息正文，不导出聊天记录，不修改或删除消息数据库

## 下载安装

从 [Releases](https://github.com/pingfury108/liaoqing/releases/latest) 下载最新版本：

| 平台 | 安装包 |
|---|---|
| macOS（Apple Silicon + Intel 通用） | `liaoqing-<版本>.dmg` |
| Windows x64 | `liaoqing-setup-<版本>-amd64.exe` |
| Windows ARM64 | `liaoqing-setup-<版本>-arm64.exe` |

- 首次启动不会自动扫描，点击「开始扫描」后才开始只读盘点。
- 应用内置自动更新：安装版会在启动后检查 GitHub Releases，有新版本时弹出更新窗口，下载、校验签名并重启安装。
- 公开构建目前 **macOS 为 ad-hoc 签名、Windows 未做代码签名**，首次打开可能被 Gatekeeper / SmartScreen 提示；自动更新内容由 MyGo updater 签名密钥校验。

## 核心功能

### 只读盘点与可视化

- **自动发现账号**：支持多账号、手动选择目录；启动不自动扫描，避免占用资源。
- **会话排行**：总占用、去重后占用、会话大小、文件数、类型占比条；支持按会话名称或标识搜索。
- **文件详情**：文件名、相对路径、类型、大小、修改时间；标记原始视频、缩略图、共享硬链接、外部硬链接、未识别类型。
- **矩形树图（方块视图）**：会话级 / 文件级下钻，方块面积 ∝ 占用；只绘制最大的 120 项，其余数量在底部提示条说明。
- **大文件入口**：跨会话列出大文件，可按「全部 / 原始视频 / 缩略图」过滤，同样支持列表 / 方块切换。
- **预览与右键**：用系统默认应用打开文件；右键支持预览、在访达中显示、复制路径、复制会话标识、选中。
- **图片缩略图**：方块中的图片文件懒加载缩略图（最大边 160px）。
- **会话别名**：给哈希会话起中文名字，本地保存，不修改微信数据。
- **文件筛选**：按类型、大小、时间、文件名、原始视频/缩略图筛选，一键全选筛选结果。

### 清理闭环

```
勾选文件 → 清理确认弹窗 → 移入隔离区（可还原） → 清空隔离区 / 永久删除（真正释放空间）
```

- 隔离区位于用户目录，与微信数据保持同卷原子移动（`rename`），不复制大文件。
- 每个批次包含 `manifest.json` + `journal.ndjson`，支持还原、永久删除、移动中断后的启动恢复。
- 还原校验原路径冲突、文件身份（大小/mtime/inode），冲突文件保留在隔离区且不覆盖。
- 只允许白名单内的附件；数据库、配置、密钥、未知目录永不进入清理候选。
- 微信运行中不会强制拦截：确认弹窗显示风险提示，由用户选择是否继续；隔离区页还原同样只提示风险并保留冲突保护。
- 永久删除仅在隔离区页面进行，默认焦点在「取消」。

### 体验

- 原生 MyGo 界面，深浅色跟随系统，无 WebView，无网络依赖（除更新检查）
- 扫描进度与取消
- 扫描缓存：重开先显示上次结果（含上次扫描时间），扫描 / 清理 / 还原后更新缓存
- 统一单顶栏、单行工具栏、筛选弹出层与条件芯片
- 自动更新（见下）

## 支持范围

| 数据源 | 支持情况 |
|---|---|
| macOS 微信 3.8.x（`Message/MessageTemp`） | ✅ 完整功能：会话排行、详情、清理/还原 |
| macOS 微信 4.x（`xwechat_files`） | ✅ 无密钥文件分析模式（见下） |
| Windows | ✅ CI 构建与安装包；平台数据发现适配仍在计划中 |
| 会话昵称/备注自动解析 | 需授权取钥，当前使用「哈希短标识 + 手动别名」 |
| 导出聊天记录 / 查看消息正文 | ❌ 明确不做 |

## 微信 4.x（无密钥文件分析）

不读取、不解密 4.x 的 `db_storage` 数据库，不取钥、不注入进程；只按文件路径与元数据分析：

| 路径 | 归类 |
|---|---|
| `msg/attach/<会话md5>/<YYYY-MM>/Img\|Rec/...` | 按 attach 目录 md5 分组的会话 |
| `msg/video/<YYYY-MM>/*` | 伪会话「未归属视频」 |
| `msg/file/<YYYY-MM>/*` | 伪会话「未归属文件」 |
| `cache/`、`temp/`、`msg/migrate/`、`business/` | 伪会话「缓存与临时」 |
| `db_storage/`、`config/`、`resource/`、`apm_record/`、未知目录 | 仅统计受保护目录大小，不参与清理 |

限制说明：

- 4.x 无法仅靠文件系统得到会话昵称/头像；视频和聊天文件无法归属到具体会话，放入「未归属」伪会话。
- 4.x 图片 `.dat` 是加密格式，未取钥模式不调用系统预览，只显示文件信息与提示。
- 4.x 清理白名单：`msg/attach/`、`msg/video/`、`msg/file/`、`msg/migrate/`、`cache/`、`temp/`、`business/`；数据库/配置永不触碰。
- 4.x 的 `hardlink.db` 内容共享信息不读取；仅识别文件系统硬链接。

## 安全与隐私

- 全程本机运行，**无遥测、无数据上传**；应用唯一网络请求是检查 GitHub Releases 更新。
- 扫描 / 查看阶段对微信目录只读，不写入。
- 不读取消息正文，不导出聊天记录；3.8.x 不碰加密数据库，4.x 不打开 `db_storage`。
- 路径围栏：清理/还原拒绝 `..`、绝对路径、符号链接逃逸、白名单外路径。
- 同卷隔离区：移动/还原为原子 `rename`，失败逐条报告原因，不静默跳过。
- 操作前复检文件身份（大小、mtime、inode）；微信运行中提示风险但不强制阻止，由用户决定。
- 自动更新包由内置公钥校验签名（Ed25519），私钥只存在于发布者的 GitHub Secrets 与本地，不进入仓库。

## 介绍视频

<video controls width="100%" poster="video/liaoqing-intro-poster.png">
  <source src="video/liaoqing-intro.mp4" type="video/mp4" />
  你的环境不支持内嵌视频，请直接<a href="video/liaoqing-intro.mp4">下载观看</a>。
</video>

▶ [直接观看 / 下载 MP4](video/liaoqing-intro.mp4) · [封面图](video/liaoqing-intro-poster.png)（30 秒 · 1920×1080 · 30fps）

介绍视频由 MotionScript（`mos`）以代码生成（原生 TSX 合成，GPU 渲染）：

- 源文件：`video/intro.tsx`
- 分镜与制作说明：`video/README.md`
- 成片：`video/liaoqing-intro.mp4`（30 秒 · 1920×1080 · 30fps）

```sh
cd video && mos still intro.tsx --frame 60 -o preview.png   # 关键帧检查
mos render intro.tsx -o liaoqing-intro.mp4                  # 渲染
```

## 开发

前置：Go 1.27+。本项目为 MyGo 原生 UI 项目（与 `mygo init -template native` 布局一致），CLI 作为 `go tool mygo` 固定在 `go.mod` 中。

```sh
go tool mygo dev                         # 开发运行
go tool mygo build                       # 打包当前平台
go tool mygo build -platform "darwin/universal"
go tool mygo build -platform "windows/amd64,windows/arm64"
go test ./...                            # 单元测试 + ui.Tester UI 测试
go vet ./...
```

### 目录结构

```
main.go                 MyGo 原生 GUI 入口（自动更新插件、菜单、窗口）
mygo.json               应用名 / 标识 / 版本 / 更新公钥与发布仓库 / deltas
resources/icon.png      应用图标
internal/wx             数据发现、3.8/4.x 布局、路径围栏、分类、平台适配
internal/index          只读扫描、硬链接口径、缓存、快照更新
internal/quarantine     隔离区：move / restore / purge / 恢复 / journal
internal/treemap        squarified 矩形树图算法
internal/app            状态层与 MyGo 原生视图、对话框、筛选、别名、树图
assets/logo             SVG Logo（应用图标 / 品牌图形 / 单色 / 横向组合）
designs/liaoqing-ui     UI 交互原型（HTML）
designs/liaoqing-logo   Logo 预览页
docs/plan.md            完整实现方案与进展记录
video/                  mos 介绍视频合成
```

### CI 与发布

- `.github/workflows/ci.yml`：push `main` / PR 触发；macOS（vet、test、构建 `darwin/universal`）与 Windows（Ubuntu runner + NSIS，构建 `windows/amd64,windows/arm64`）双平台 CI。
- `.github/workflows/release.yml`：push `v*` tag 触发；创建 draft release，构建并上传 macOS / Windows 安装包与更新清单，使用 Secret `MYGO_UPDATER_PRIVATE_KEY` 签名更新包。
- `updates.deltas: 1`：发布新版本时只生成**相邻 1 个版本**的增量更新；更老版本自动使用整包更新。
- 发布流程：更新 `mygo.json` 的 `version` 与 `CHANGELOG.md` → 提交 → `git tag vX.Y.Z && git push origin vX.Y.Z` → 查看动作完成后发布 draft：
  `gh release edit vX.Y.Z --draft=false --latest`。

## 已知限制与后续

- 会话名称自动解析需要用户显式授权的取钥能力，暂未实现；当前手动别名已可用。
- 4.x 无密钥模式下视频/文件无法归属会话、`.dat` 图片不可预览。
- Windows 平台数据发现（3.8.x/4.x 路径与进程检测）仍需适配；目前 CI 构建与交叉编译通过。
- Windows 硬链接去重暂未启用（身份字段按独立文件处理）。
- macOS 签名与公证、Windows 代码签名尚未配置（详见 `docs/plan.md`）。
- P1/P2：授权取钥名称解析、重复文件识别、快照差分、清理历史、定时体检、菜单栏入口。

## 文档

- [实现方案与进展](docs/plan.md)
- [UI 交互原型](designs/liaoqing-ui/index.html)
- [Logo 与图标](designs/liaoqing-logo/index.html)
- [更新记录](CHANGELOG.md)
