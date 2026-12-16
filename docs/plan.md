# 聊轻（LiaoQing）完整实现方案

> 基于 `~/dsh/liaoqing-requirements.md` 与本机实测目录（macOS 15.8.1 / 微信 3.8.10，账号目录 14G，`MessageTemp` 491 个会话、约 12.6G 逻辑大小）。
> 目标：**看清占用 → 勾选 → 可逆清理**。只读分析，不碰消息正文与加密库。
> UI 原型：`designs/liaoqing-ui/index.html`（交互式，含浅/深色与状态切换）。

---

## 1. 先给结论：需求评审中的 6 个关键判断

| # | 判断 | 说明与建议 |
|---|---|---|
| 1 | **P0 显示不了 wxid/群 ID，只能显示「头像 + 会话哈希短标识」** | `MessageTemp/<md5>` 是单向哈希，不解密数据库无法还原用户名。需求 4.3 写"会话标识（wxid/群 ID）"需要修正为“哈希短标识（如 `a3f9c2e1`）”，并在 UI 上明确标注为会话标识。名称解析留在 P1。 |
| 2 | **可释放空间必须把 `nlink > 扫描到的链接数` 也算进去** | 只按“选中的链接数 == 全部链接数”还不够：文件可能还有指向扫描范围之外的硬链接（`nlink` 大于我们在 MessageTemp 内看到的份数），此时删掉所有可见链接也释放不了空间。这类标记为「外部硬链接」，可释放永远计 0。 |
| 3 | **“占用排行”用逻辑大小，汇总同时给去重后大小** | 会话按逻辑大小排序（与直觉、基线 1.7G 最大会话一致）；顶栏汇总给「逻辑 12.6G · 去重后 12.0G」。硬链接在会话内重复计入逻辑大小，需在提示里说明。 |
| 4 | **隔离 ≠ 释放** | 同卷 `rename` 只是把文件挪到隔离区，磁盘空间未释放。底栏「预计可释放」口径 = 勾选项移入隔离区且之后清空隔离区的可释放量；确认弹窗里要明确说“清空隔离区后才真正释放”。 |
| 5 | **永久删除只放在隔离区里做**（回答待确认 #3） | 清理动作永远是“移入隔离区”，可逆；永久删除只在隔离区页面按批次/条目操作，并二次确认。降低误删风险，也简化 M2 范围。 |
| 6 | **macOS 访问其他 App 容器可能被 TCC 拦截** | 新应用读取 `~/Library/Containers/com.tencent.xinWeChat/...` 可能拿到 `EACCES`。需要专门的「无权限」页：说明原因 + 「打开系统设置 › 隐私与安全性 › 完全磁盘访问权限」按钮，授权后重扫。不能当成扫描失败静默处理。 |

另外两点事实澄清：

- 微信 3.8.10 的账号数据在 `.../com.tencent.xinWeChat/2.0b4.0.9/<account>/`，**`2.0b4.0.9` 不是微信版本号**。版本识别按目录结构签名做，不按目录名猜。
- 本机 `Message/Hardlink/hldata.db` 与若干硬链接存在，硬链接可能跨会话也可能指向 MessageTemp 之外；实现里不做任何数据库读取。

---

## 2. 总体架构

```
main.go                   MyGo 原生 GUI 入口（根目录，遵循 mygo init -template native 布局）
mygo.json                 应用名 / 标识 / 版本 / 图标配置
resources/icon.png        应用图标（1024 PNG，由 assets/logo 导出）
internal/wx/              数据根发现、结构校验、版本判定、路径围栏、类型/标记分类、微信进程检测
internal/index/           扫描器、文件/会话/硬链接组模型、可释放估算、排序筛选、扫描缓存
internal/quarantine/      隔离区：batch、manifest、journal、move/restore/purge、崩溃恢复
internal/app/             应用服务层（无 ui 依赖）：状态机、异步任务、事件通道、选择态
internal/view/            MyGo `ui` 视图：左右两栏、列表/表格、对话框、隔离区页、状态页
designs/liaoqing-ui/      UI 设计原型（HTML）
docs/plan.md              本方案
```

依赖：Go 标准库 + `github.com/egoist/mygo`（`ui` 原生窗口）。不引第三方库；头像解码用 `image/jpeg`、`image/png`。单二进制，无运行时依赖。

数据流（单向）：

```
磁盘只读扫描 ──► index.Snapshot（不可变快照，带 generation）
                        │
选择操作（主线程）──► app.State（selection / 排序 / 当前会话 / 视图）
                        │
清理任务（goroutine）──► quarantine 结果事件 ──► 主线程合并到 State ──► ui 重绘
```

- 扫描、清理、头像解码都在 worker goroutine；**绝不阻塞主线程**。
- 扫描进度/结果通过 `chan Event` + 快照原子发布；view 在扫描期间用 `c.After(100ms)` 拉取，不直接跨线程改 State。
- 测试注入同步 fake（scanner/cleaner/process checker），不依赖 sleep 与真实时钟。

### 2.1 应用状态

```go
type Status int // Idle, Scanning, Ready, Unsupported, NoPermission, NoData, Failed

type State struct {
    Status     Status
    Root       wx.Root          // 账号根、MessageTemp、Avatar、版本
    Progress   index.Progress   // 已扫会话/文件数、当前路径（截断）
    Scan       *index.Snapshot  // 不可变；会话/文件/硬链接组/错误
    SessionID  string           // 当前会话 hash
    View       ViewKind         // ViewSession | ViewQuarantine
    Sort       FileSort         // SizeDesc | TimeDesc | NameAsc
    Query      string           // 会话标识搜索
    Selection  map[FileID]bool  // 跨会话
    Dialogs    DialogState      // 清理确认 / 永久删除确认 / 结果
    Quarantine []quarantine.Batch
    Busy       string           // 正在执行的清理/还原/删除，用于禁用按钮
}
```

---

## 3. 数据模型与口径

```go
type Category uint8 // Video, Image, File, OpenData, Audio, History, GroupNotice, Other(保留原名)

type File struct {
    ID       FileID  // "<sessionHash>/<category>/<rel>"
    Session  string
    Category Category
    Rel      string  // 相对 MessageTemp/<session>，无 .. / 绝对路径
    Name     string
    Size     int64
    ModTime  int64   // UnixNano
    Dev      uint64
    Ino      uint64
    Nlink    uint32
    Group    int32   // 硬链接组下标，-1 表示不需要分组
    Flags    uint16  // RawVideo | Thumbnail | Shared | ExternalLink | UnknownCategory
}

type LinkGroup struct {
    Files         []int32 // 扫描到的全部路径（File 下标）
    Size          int64
    ExternalLinks bool    // 组内任一文件 Nlink > 扫描到的链接份数
}

type Session struct {
    Hash         string
    Files        int
    LogicalBytes int64
    ByCategory   [CategoryCount]int64
    Avatar       string // Avatar/<hash>.jpg 存在才有
}
```

**口径定义：**

- 逻辑大小 `Logical`：每条路径的 `st_size` 求和（硬链接按路径重复计）。
- 去重大小 `Dedup`：每个 `(dev, ino)` 组只计一次 `st_size`。
- 已选逻辑 `SelLogical`：勾选项的 `st_size` 之和。
- 预计可释放 `Releasable`（移入并清空隔离区后）：
  - 单链接文件（`Nlink == 1`）：选中即加 `Size`。
  - 硬链接组：组内**所有扫描到的路径**都被选中，且 `!ExternalLinks`，才加一次 `Size`；否则加 0。
  - `ExternalLinks` 的组永远加 0。
- 增量维护：`selection` 持有 `selectedCountByGroup` 与两个累计值；每次勾选/取消 O(1) 更新，避免每次刷新全量重算（14k 行、跨会话勾选必须轻量）。
- 硬链接提示：UI 徽标「共享 ×N」；未全选时汇总显示「预计释放 0 B · 需同时选中 N 处共享链接」；文件右键/行内提供「选中全部共享链接」。
- 已知局限（写入界面帮助/文档）：APFS 克隆文件不算共享；稀疏文件按 `st_size` 而非 `st_blocks`；与基线口径一致。

**分类与标记规则（fixture 驱动，可扩展）：**

- `Category` 取 `MessageTemp/<session>/` 下一级目录名：`Video/Image/File/OpenData/Audio/History/GroupNotice`；其他目录计 `Other` 并保留原名显示，不静默跳过（F9）。
- `RawVideo`：文件名以 `_raw.mp4` 结尾（大小写不敏感）。
- `Thumbnail`：图片名符合 `*.pic_thumb.jpg` 或含 `_thumb` 后缀规则（规则集中在 `internal/wx/classify.go` 并由真实样本测试固定）。
- `Shared` / `ExternalLink`：扫描后由硬链接组回填。

---

## 4. 数据发现与扫描（F1–F4、F9、F10）

### 4.1 定位与校验

- macOS 自动探测顺序：
  1. `~/Library/Containers/com.tencent.xinWeChat/Data/Library/Application Support/com.tencent.xinWeChat/<ver>/<account>/`：存在 `Message/MessageTemp` + `Contact/` + `Avatar/` → 3.8.x 结构，取含有效账号（有 MessageTemp）的那个 `<account>`；多个账号时取修改时间最新的，并在顶栏提供账号下拉切换（P0 单账号即可，存在多个时给出选择）。
  2. 发现 `xwechat_files/`（4.x 结构）→ 明确返回 `Unsupported`：「检测到微信 4.x 数据结构，当前版本仅支持 3.8.x」，不猜不扫。
- 手动选择目录：用户可选账号根或 `MessageTemp`；校验签名；非法给出具体缺什么。
- 版本信息：尝试读 `/Applications/WeChat.app/Contents/Info.plist`（二进制 plist 用最小解析或 `plutil -extract`? 不在 P0 内硬依赖）；结构签名通过即视为兼容 3.8.x。缺 App 时只展示“3.8.x 结构”。
- 微信进程检测：`pgrep -x WeChat`（抽象成 `ProcessChecker` 接口，测试注入）。仅用于清理/还原前判断，扫描不要求微信退出。

### 4.2 扫描器

- 单遍 `filepath.WalkDir(MessageTemp)`：
  - 不跟随符号链接（`DirEntry.Type()&fs.ModeSymlink != 0` → 记入错误列表并跳过）。
  - 会话目录下第一层目录映射 `Category`；未知目录归 `Other`。
  - 常规文件调用 `d.Info()` 取大小、mtime、`syscall.Stat_t` 的 dev/ino/nlink。
  - `ctx` 取消，支持中途取消；每 N 个文件/每目录发进度。
  - 权限错误、消失的文件、非常规文件 → `[]ScanIssue{Path, Kind, Err}`，不中断整体扫描，UI 右上角/底栏可点开查看（F9）。
- 硬链接分组：扫描完成后一次遍历建 `map[devIno][]fileIdx`；只有 `Nlink>1 || len(files)>1` 才建组并回填 Flags。
- 统计：会话按逻辑大小降序；类型堆叠条按占比；筛选按哈希短标识子串。
- 性能预算（65k 文件 / 12.6G / ≤10s，常驻 ≤200MB）：
  - 单 goroutine 顺序 walk 预计 SSD 上 1–3s；不预先做并发分片。M0 先测量；只有实测 >8s 才按会话目录 worker 池并行（结果归并）。
  - 内存：File 用定长字段 + 短字符串（Rel/Name 不存绝对路径），预估 < 40MB；头像只保留长宽 + 按需解码 LRU（上限 300 张，超出淘汰），不把全部头像放进内存。

### 4.3 缓存（重开 ≤1s）

- 位置：`~/Library/Application Support/LiaoQing/cache/scan-v1-<rootHash>.gob`，目录 0700、文件 0600。`encoding/gob` + 版本号与 schema 校验，损坏/版本不符直接丢弃重扫。
- 内容仅元数据：文件路径、大小、时间、inode、分类、会话统计。**不含消息内容**。
- 打开流程：加载缓存 → 立即渲染（<200ms）→ 后台做增量校验：对 `MessageTemp`、每个会话目录 `Lstat` 比对 mtime（491 次 stat，<50ms），目录未变的会话直接沿用缓存；有变化的会话后台重扫并合并；顶栏显示“已更新”或“无变化”。手动「重扫」= 忽略缓存全量扫。
- 缓存失效条件：root 变化、结构校验失败、审批版本不一致。

---

## 5. 清理闭环（F6–F8）

### 5.1 隔离区布局

- 默认 `~/Library/Application Support/LiaoQing/quarantine/`；可在设置改。清理前校验隔离区目录 `st_dev` 与微信文件 `st_dev` 一致，不一致 → 拒绝并提示选择同卷目录（不跨卷 copy，不做非原子操作）。
- 布局：

```
quarantine/
  20261215-213045-01/          # batchID = 时间 + 序号
    manifest.json              # batch 元数据 + items（状态、原始路径、隔离路径、身份字段）
    journal.ndjson             # 追加写日志；关键批次 fsync
    data/<session>/<category>/<rel>   # 保留相对路径，还原时一一对应
```

- `manifest.json`：`{version, batchID, createdAt, appVersion, items:[{id, session, category, rel, size, mtime, ino, dev, nlink, state}]}`，状态：`pending / moved / restored / purged / failed / conflict`。每次状态变化写临时文件 + `os.Rename` 原子替换。
- `journal.ndjson`：`intent`（批量写：整批 items 的 src/dst/身份，一次 fsync）→ 逐个 `rename` → 每 64 个或结束时写 `done` 并 fsync → 最后 `sealed`。崩溃恢复不依赖每文件 fsync。

### 5.2 清理前预检（原子化：有问题整批不执行）

按顺序，任何一步失败都在移动任何文件之前中止并展示原因：

1. 隔离区与源文件同卷（微信是否运行不强制阻断；运行中在确认弹窗提示风险，由用户选择继续或退出）。
2. 路径围栏：每个 `File.Rel` 做 `filepath.Clean` + `filepath.Rel(MessageTemp/<session>/<category>, target)` 不得以 `..` 开头；逐级 `Lstat` 确认从 MessageTemp 到目标父目录无 symlink；目标是常规文件（非目录、非设备、非 FIFO）。
3. 白名单：只允许 `MessageTemp/<session>/<category>/...` 下的常规文件，数据库目录（`Message/*.db*`、`Contact/`、`Session/`、`Group/`、`Account/`）、配置、Authorization/密钥目录永不进入候选（扫描阶段就不产生其 File 记录；执行前再校验一次相对路径）。
4. 身份复检：对每个选中文件重新 `Lstat`，比对 `ino/dev/size/mtime` 与扫描快照；不一致（文件被微信改写/替换/删除）→ 列出变化项，中止整批，提示重新扫描（不静默跳过，不删变化过的文件）。
5. 选择集去重与排序（父目录先建好）。

### 5.3 移入隔离区（move）

- 创建 batch 目录与 `data/` 子树（`MkdirAll`），写 manifest（`preparing`）与 journal `intent`（fsync）。
- 逐文件 `os.Rename(src, dst)`；成功记 `done`；`ENOENT`/`EACCES` 等记 `failed` 并继续（该文件留在原处，结果面板逐条列出原因）。
- 收尾：manifest 写 `sealed`，fsync 目录；发出结果事件。成功的文件从会话索引移除，选择清空（或保留失败项勾选便于重试，推荐清空成功项、保留失败项并提示）。
- 还原语义保证：rename 不改内容、mtime、inode；验收的内容哈希一致性由“零拷贝 + 还原后复验 ino/size/mtime”保证（生产环境不额外哈希 12G；测试 fixture 用 SHA-256 验证）。

### 5.4 崩溃恢复

启动时扫描所有 batch：

- 读 manifest + journal，对每个 `intent` 无 `done` 的项检查磁盘：`dst 存在 && src 不存在` → `moved`；`src 存在 && dst 不存在` → `pending/未移动`；两者都存在或都不存在 → `conflict` 并在隔离区页面列出，不自动动它。
- 重写 manifest 与 journal 一致；空 batch / 无法修复的 batch 原样保留并展示原因，不自动删除。

### 5.5 还原（restore）

- 还原写回微信目录；微信运行中不强制阻断，页面提示可能与微信写入冲突的风险，由用户选择是否继续（原路径被占用时仍按冲突保留，不覆盖）。
- 对每个 `moved` 项：校验隔离文件存在且 ino/size/mtime 与 manifest 一致；确认原父目录（必要时 `MkdirAll` 白名单内目录）；原路径必须不存在，否则标 `conflict`（微信已重新生成同名文件）并保留在隔离区，不覆盖。
- `os.Rename(dst, src)`，journal `restored`，manifest 更新；全部成功且无剩余项 → 删除空 batch（manifest 可留到 `history/`，P0 直接清掉空目录）。
- 还原后索引：把 manifest 中文件记录合并回内存快照（无需全盘重扫）；若会话目录已被完全删除，则重新创建统计。
- 结果面板汇总成功/冲突数量（F9）。

### 5.6 永久删除（purge，只在隔离区）

- 入口：隔离区页「永久删除…」；弹窗二次确认，默认焦点「取消」，明确写「永久删除后无法恢复，将释放 X」，按钮需显示数量与大小。
- 执行：再次校验路径在 quarantine 根内且无 symlink；逐文件 `os.Remove`；写 journal `purged`；更新/清理 batch。失败逐条报告。释放空间在这一步才发生，UI 提示「已释放 X」。

### 5.7 清理确认弹窗内容（F6/F7）

- 数量、已选逻辑大小、**预计可释放**（含硬链接未全选提示与「选中全部共享链接」快捷操作）。
- 按会话分组的前 N 项摘要。
- 固定提示：「移入隔离区可随时还原；清空隔离区后才真正释放磁盘空间」。
- 微信运行中：清理确认弹窗显示提示（继续可能导致文件被占用或重新下载），确认按钮改为「仍要移入隔离区」，不禁用，由用户决定是否继续。
- 默认焦点在「取消」。

---

## 6. UI 设计（MyGo 原生 `ui`）

原型见 `designs/liaoqing-ui/index.html`（1100×720，浅/深色，可交互：选择会话、勾选/跨会话勾选、硬链接提示、清理确认、隔离区还原/永久删除、扫描/无权限/不支持/空数据/微信运行中等状态）。

### 6.1 布局

```
┌───────────────────────────────────────────────────────────────────────────┐
│ 聊轻   账号 e1eaa5f5 ▾                        隔离区 2 批 · 1.2G   重扫 ⟳  │  44
├───────────────────────────────┬───────────────────────────────────────────┤
│ 总占用 12.6G · 去重 12.0G      │ [头像] a3f9c2e1  共 3,214 项 · 1.7G        │
│ [🔍 搜索会话标识…            ] │ ████████████ 视频 85%  图片 11%  其他 4%   │
│ ▸ 会话列表（虚拟 ui.List）     │ 排序 [大小▼][时间][名称]                   │
│   头像 标识 大小 文件数 类型条 │ ┌──┬──────────────────────┬──────┬──────┐ │
│   …                           │ │☐ │ 文件名 / 相对路径     │ 大小 │ 时间 │ │
│ 提示：未识别会话 0.3% · 2 错误 │ │☐ │ 347_…_raw.mp4  原始视频│799MB │…    │ │
│                               │ │… （虚拟 ui.Table）                      │
├───────────────────────────────┴───────────────────────────────────────────┤
│ 已选 2 项 · 逻辑 917MB · 预计可释放 917MB（清空隔离区后）      [ 清理… ]  │  48
└───────────────────────────────────────────────────────────────────────────┘
```

- 窗口：默认 1100×720，最小 860×560；`ui.Split` + `SplitReset(300)` 可拖拽左栏；深浅色跟随系统（全部用 `c.Theme()` token，不写死颜色）。
- 顶栏：应用名、账号下拉（`ui.Select`，多账号/切换数据根）、隔离区入口（`ui.Button` + `ui.Badge` 显示待处理批次数与大小）、重扫按钮。
- 左栏：汇总行；`ui.SearchField`（按哈希短标识即时过滤）；`ui.List`（`ListState` 虚拟化 + `Selection`，每行：`ui.Avatar` 32、短标识、大小、文件数、8px 类型堆叠条）。搜索无结果/无会话给出空态文案。底部一行 F9 入口（未识别/错误/权限提示）。
- 右栏 · 会话详情：
  - 头部：40px 头像 + 短标识 + 文件数/总大小 + 类型堆叠条（自定义 `ui.Painter` 绘制，带百分比图例）。
  - 工具栏：`ui.Segmented` 排序（大小/时间/名称）。
  - 文件表：`ui.Table`（虚拟化，14k 行只建可见行），列：复选框（`ui.Checkbox`，行点击也切换勾选）、文件名（`SingleLine` + 相对路径次行或 tooltip）、标签（原始视频/缩略图/共享 ×N/外部硬链接/未识别类型）、大小（右对齐等宽数字）、修改时间。默认大小降序。硬链接徽标 tooltip 说明；行右键菜单含「选中全部共享链接」。
  - 底部全局操作栏（跨窗口底宽）：已选数量 · 逻辑大小 · 预计可释放 + 清空隔离区说明 + 「清理…」按钮；未选中时禁用。微信运行中时禁用并显示原因徽标。
- 隔离区视图（右栏切换，顶栏按钮进入；点会话返回）：
  - 顶部说明「隔离区内的文件尚未释放磁盘空间，永久删除后才会释放」+ 汇总。
  - 批次列表（`ui.List`）：批次时间/数量/大小/状态，展开看条目（原会话、类型、文件名），操作「还原此批」「永久删除…」；冲突/失败条目单独标红显示原因。
- 弹窗/反馈：清理确认用 `ui.Dialog`/`AlertDialog` 结构（标题、摘要、硬链接提示、不可恢复说明在永久删除时出现，取消/确认）；操作结果用 `ui.Toast`（「已移入隔离区 · N 项 · 可还原」），错误展开在结果面板。
- 状态页：扫描中（进度 + 已扫会话/文件数 + 取消）、无数据（引导选择目录）、版本不支持（检测到 4.x 的结构）、无权限（打开系统设置按钮）、空目录、出错重试。全部有明确文案，不出现空白窗口。

### 6.2 设计 token（原型与实现共用）

| 项 | 浅色 | 深色 |
|---|---|---|
| 窗口/内容底 | `#ffffff` / 侧栏 `#f4f4f5` | `#1e1f22` / 侧栏 `#25262a` |
| 主文字 / 次文字 / 弱文字 | `#1c1c1e` / `#636366` / `#8e8e93` | `#f2f2f7` / `#a1a1a6` / `#7c7c82` |
| 分割线 / 边框 | `#e3e3e6` | `#3a3b40` |
| 强调（选择/主按钮） | `#007aff` | `#0a84ff` |
| 危险（永久删除） | `#d92c20` | `#ff5b52` |
| 类型色：视频 / 图片 / 文件 / OpenData / 音频 / 其他 | `#5b8def` / `#3fbf8f` / `#e0a13c` / `#9b7fe8` / `#ec7a8a` / `#a0a4ab`（深色各提亮） | 同左提亮 |
| 圆角 / 间距 | 卡片 10，控件 6；4 基准间距 | 同 |

字体：`-apple-system, "SF Pro Text", "PingFang SC", sans-serif`（CJK 正文行高 1.6–1.7）；数字用 `font-variant-numeric: tabular-nums`。

### 6.3 与 MyGo `ui` 的映射要点

- 虚拟列表：`ui.List(c, &app.sessionList, n, row)`、`ui.Table(c, &app.fileList, cols, n, cell)`；`ListState.Key` 绑定 `FileID`、`KeepOffset` 用于排序后保持位置；`ListState.Selection` 承接多选（自管 checkbox 状态亦可，选择以 `Selection map[FileID]bool` 为准）。
- 进度与刷新：worker 通过通道发事件，view 在扫描中用 `c.After(100*time.Millisecond)` 触发重绘并 drain 通道；完成后停止 ticker；不轮询磁盘。
- 自定义绘制：类型堆叠条用 `ui.Painter`（`docs/ui/drawing.md`）；对话框用 `ui.Dialog`/`AlertDialog` 或 `DialogBase`；`ui.Avatar` + `ui.Bitmap` 头像；`ui.SearchField`、`ui.Segmented`、`ui.Toast` 均有原生控件。
- 测试：`ui.NewTester(view, 1100, 720)` 无窗口渲染，按文本/Label 点击、键盘操作、`SetDark`、`Find` 检查布局；14k 文件表用 Tester 验证只构建可见行（计数回调次数，不做墙钟断言）。

---

## 7. 测试与验收

### 7.1 单元测试（`go test ./...`，全部用 `t.TempDir()` fixture）

- `wx`：根发现/结构校验（3.8 样本、4.x → Unsupported、缺目录 → NoData）、分类、`_raw.mp4`/缩略图规则、路径围栏（`..`、绝对路径、symlink 父目录/文件、symlink 逃出 MessageTemp 均拒绝）。
- `index`：fixture 目录树 + `os.Link` 造同会话/跨会话/外部硬链接；扫描总数、逻辑/去重/可释放；跨会话硬链接只选一处 → 可释放 0、全选 → 只计一次；外部链接永远 0；排序/过滤；取消扫描；错误收集（不可读文件/未知类型）；缓存 roundtrip 与损坏/版本失效。
- `quarantine`：move 后源不存在/目标存在/身份字段保持；还原后路径、SHA-256、mtime 与清理前一致（fixture 小文件）；原路径被占 → conflict 保留；崩溃恢复（手工截断 journal 模拟 intent 未 done 的三种磁盘状态）；purge 只删隔离区内且不跟随 symlink；非同一卷（注入 dev 检查）拒绝；微信运行中拒绝。
- `app`：选择增量与可释放增量一致（随机勾选与全量重算对拍）；状态机转移；清理后索引移除/还原后合并。

### 7.2 UI 测试（`ui.Tester`）

1. Ready 状态渲染：会话排行默认大小降序；最大会话 1.7G 与 799MB 文件可见。
2. 点击会话右栏刷新（不触发重扫：fake scanner 调用次数 = 0）；排序切换（大小/时间/名称）顺序正确。
3. 勾选：底栏数量/逻辑/预计释放更新；硬链接文件单选时提示且可释放 0；「选中全部共享链接」后更新；跨会话勾选累计；无选中时「清理…」禁用。
4. 清理弹窗默认焦点「取消」；确认后调用 fake cleaner、出现 Toast、文件从列表消失；微信运行中禁用且显示原因。
5. 隔离区：进入批次列表、还原后文件回到会话；永久删除需二次确认（首次只打开确认框，焦点取消）；冲突项显示原因。
6. 状态页：扫描中/无权限/不支持/空数据各有关键文案与操作；扫描中取消。
7. 大列表：14,000 项 fixture，Tester 渲染与滚动，行构建回调次数远小于总数（不做时间断言）。
8. 深浅色与最小窗口 860×560：无文本截断重叠（`Find` 框不越界）。

### 7.3 验收对照（需求 §8）

| 验收 | 方案落点 |
|---|---|
| 基线误差 ≤1% | 扫描核心输出会话/类型/逻辑/去重/硬链接统计，与本机参考盘点比对（fixture 测试 + 实机核对） |
| 只读 | 扫描阶段只做 open/readdir/lstat，无写操作；测试用目录快照（inode/mtime/内容哈希）+ 代码审查（wx/index 无 os.Write/Remove/Rename/Create） |
| 清理正确 | rename 保持 inode/mtime/内容；测试 SHA-256 复验；数据库路径不在白名单 |
| 硬链接正确 | 可释放公式 + 外部链接处理 + 单元测试与 UI 用例 |
| 安全边界 | 运行检测、路径围栏、白名单、预检、二次确认 |
| 名称降级 | P0 无密钥即可完整使用（仅头像+哈希） |
| UI 测试 | §7.2 全清单 |
| 不做项 | 无导出/正文/自动清理入口；零网络依赖（不引入 net/http 客户端，可在测试中检查二进制无网络调用路径） |

---

## 8. 里程碑与任务拆分

| 阶段 | 任务 | 完成定义（DoD） |
|---|---|---|
| **M0** 扫描核心 | 数据发现/分类/路径围栏 → 扫描器 + 硬链接/口径 → 缓存 → fixture 单测 | 本机实机跑出 491 会话、逻辑 ≈12.6G、去重 ≈12.0G、硬链接组与参考盘点误差 ≤1%；扫描 ≤10s；纯读无写入（测试证明） |
| **M1** 只读 UI | `internal/app` 状态层 + view：顶栏/左栏排行/搜索/右栏详情/类型条/文件虚拟表/排序/头像/状态页/错误查看；Tester 用例（只读部分） | 原型视觉落地；点击会话 ≤200ms；14k 文件流畅；深浅色与最小窗口通过 Tester |
| **M2** 清理闭环 | quarantine 包（move/restore/purge/journal/恢复）+ 预检与围栏 + 选择/可释放增量 + 底栏 + 清理确认 + 隔离区页 + 冲突/失败展示 + 全部 Tester 用例 | 验收 §8.4–8.6、8.8 全过；隔离/还原 fixture SHA-256 一致；崩溃恢复用例过 |
| **M3** P1 | 授权取钥解析名称（显式入口、失败降级）、4.x（参考 wxkit storage 归因）、快照差分、重复文件、筛选与文件搜索、多账号、Windows | 按 P1 优先级迭代；不影响 P0 安全边界 |

**M0 数据口径不过，不进入 M1。** 建议开工顺序：`internal/wx` → `internal/index` → `cmd scan` 与 fixture 测试 → 实机核对。

---

## 9. 风险与待确认（附推荐默认）

| 项 | 推荐默认 |
|---|---|
| 首发平台 | macOS 优先（Intel + Apple Silicon），Windows 放 P1 |
| 名称解析 | P1；P0 只显示头像 + 哈希短标识（需求原文 wxid 说法需修正） |
| 永久删除位置 | 只在隔离区页，二次确认；清理动作永远只是移入隔离区 |
| 隔离区默认路径 | `~/Library/Application Support/LiaoQing/quarantine`；同卷校验失败时阻止并要求选择同卷目录 |
| 多账号 | 自动发现多个时默认取最近活跃并在顶栏可切换；P0 单账号也满足 |
| TCC 无权限 | 专门状态页 + 打开系统设置指引；不尝试绕过 |
| 名称为空/未知类型/字节口径 | 一律显式展示原因；逻辑/去重/可释放三个口径在 UI 上分别标注 |
| 清理时微信在运行 | 不强制拒绝：确认弹窗/隔离区页提示风险，由用户选择继续；扫描与查看不受限；隔离区删除允许 |
| 性能优化 | 先测量；顺序扫描不达标（>8s）再做按会话分片并发，不预先复杂化 |

---

## 10. 关键接口草案（Go）

```go
// internal/wx
func Discover() (Root, error)              // ErrUnsupportedVersion / ErrNoData / ErrNoPermission
func Classify(sessionDirName string) (Category, string)
func Fence(root string, rel string) (abs string, err error) // 白名单 + 无 symlink + 无 ..

// internal/index
type Scanner interface {
    Scan(ctx context.Context, root wx.Root, prog func(Progress)) (*Snapshot, error)
    LoadCache(root wx.Root) (*Snapshot, bool)
    Revalidate(ctx context.Context, root wx.Root, snap *Snapshot, prog func(Progress)) (*Snapshot, error)
}
type Snapshot struct {
    Root wx.Root
    Sessions []Session
    Files []File
    Groups []LinkGroup
    Issues []ScanIssue
    DedupBytes int64
}
func (s *Snapshot) ComputeSelection(sel map[FileID]bool) SelectionSummary

// internal/quarantine
type Manager interface {
    Preflight(root wx.Root, files []index.File) (Plan, error)     // 含微信运行/同卷/围栏/身份复检
    Move(ctx context.Context, root wx.Root, files []index.File) (Batch, Result, error)
    Restore(ctx context.Context, root wx.Root, batchID string, ids []string) Result
    Purge(ctx context.Context, batchID string, ids []string) Result
    List() ([]Batch, error)
    Recover() []RecoveryIssue
}

// internal/app
type ProcessChecker interface{ WeChatRunning() bool }
func (a *App) View(c *ui.Context)  // 主线程渲染入口
```

---

*详细视觉与交互以 `designs/liaoqing-ui/index.html` 原型为准；本方案与需求冲突处以第 1 节判断为准并需产品确认。*

---

## 11. 实现进展（MyGo 官方版 v1.0.0-beta.13）

> MyGo 1.0 的 `ui` 已从「每帧重建视图」改为 **视图只跑一次 + Signal 绑定 / Dynamic / List / Table 虚拟化**；实际代码按 1.0 API 实现（`ui.NewSignal`、`ui.DynamicOn`、`ui.List`、`ui.Dialog`、`ui.AlertDialog`、`ui.Context.Post`）。

已实现：

- `internal/wx`：3.8.x 数据发现/结构校验、4.x 识别、分类/标记、路径围栏、符号链接检查、进程检测。
- `internal/index`：只读扫描、硬链接分组（含 `nlink` 外部链接判定）、逻辑/去重/可释放口径、增量 `RemoveFiles/AddFiles` 用于清理/还原后的快照更新。
- `internal/quarantine`：同卷 rename 移入隔离区、manifest + journal、清理前预检（身份复检/围栏/白名单/微信运行检测）、还原冲突处理、永久删除、启动恢复。
- `internal/app`：MyGo 原生 UI（会话排行、搜索、类型占比、文件虚拟列表、排序、跨会话勾选、硬链接提示与「选择全部链接」、清理确认弹窗默认焦点取消、隔离区页、还原/永久删除二次确认、操作结果与扫描问题弹窗、各状态页）；后台扫描用 `Context.Post` 回主线程；`SyncOps` 供 `ui.Tester` 确定性测试。
- 多账号：`wx.DiscoverAccounts` 发现全部 3.8.x 账号；顶栏账号下拉（当前项/占用/扫描中状态）；每个账号独立扫描快照、选区、会话、搜索、排序；隔离区批次记录归属账号，支持按账号筛选，还原到批次所属账号（当前账号不同也不受影响）；测试覆盖切换账号、选区隔离与跨账号还原。
- 启动行为：打开应用只做目录发现与隔离区记录核对，不自动扫描；需用户点击「开始扫描」（切换未扫描账号也需手动点击），避免占用资源。
- 文件预览：文件行末提供「预览」按钮，校验路径围栏与符号链接后调用系统默认应用打开（macOS `open` / Linux `xdg-open` / Windows `start`），不改选择状态；文件缺失或异常显示原因弹窗。
- 矩形树图（方块视图）：`internal/treemap` 实现 squarified treemap；主区域顶栏「列表 / 方块」切换；会话级方块面积∝会话占用，点击下钻到文件级方块面积∝文件大小；超过 120 个条目时只绘制最大的 120 个方块（不再把剩余项合并成面积巨大的「其余」方块），底部提示条说明其余 N 项与合计大小并提供「列表查看全部」；文件方块支持勾选与预览，硬链接/原始视频/缩略图等标记在元信息行显示。
- 会话别名：详情页「重命名会话」弹窗，本地保存到 `~/Library/Application Support/LiaoQing/aliases.json`（不写微信数据）；列表/详情/方块视图与搜索均使用别名，留空保存或「清除别名」可还原为哈希标识。
- 文件筛选与批量选择：按类型、大小、时间、文件名、只看原始视频/缩略图筛选（列表与方块文件级共用）；「全选筛选结果」一键批量勾选、「清空已选」。
- 扫描缓存：`internal/index/cache.go` 以 gob 原子写入 `cache/scan-*.gob`（0600，仅元数据）；启动时命中缓存直接显示上次结果、不自动重扫，扫描/清理/还原后更新缓存。
- 布局优化：`TitleBarHiddenInset` 统一窗口标题栏（内容顶栏可拖拽、为红绿灯留白）；右栏收敛为会话头 + 单行工具栏（排序/文件名搜索/筛选弹出层/全选/视图切换）+ 紧凑单行类型图例（小类归入「其他 N 类」）；筛选收起为 `ui.Popover`，激活时显示可移除条件芯片；会话标题默认短标识/别名，完整 hash 入 tooltip；统一大小单位与路径显示；底栏增加「清空已选」。
- 目录选择与缓存提示：账号菜单与无数据/无权限页提供「选择其他微信目录…」（系统目录选择器 + 结构校验，手动账号不自动扫描）；侧栏汇总显示「上次扫描 MM-DD HH:mm」；详情页头像使用真实 `Avatar/<hash>.jpg`（缺失时占位）。
- 全局大文件页：顶栏「大文件」入口，跨会话按大小列出全部文件，可按「全部 / 原始视频 / 缩略图」切换，支持勾选、预览、右键操作；页面内同样支持「列表 / 方块」切换，方块按文件大小跨会话绘制并在元信息中显示所属会话。
- 文件右键菜单：用默认应用预览、在访达中显示、复制文件路径、复制会话标识、选中/取消选中。
- 方块图片缩略图：文件级方块中图片足够大时懒加载真实缩略图（最大边 160px，`golang.org/x/image/draw` 缩放；视频/文档保留类型色块与标记）。
- 微信 4.x 无密钥文件分析：`wx.Layout` 区分 3.8/4.x；发现 `xwechat_files/<账号>/db_storage`；4.x 仅扫描文件系统，`msg/attach/<md5>` 图片/转发归为会话，`msg/video`、`msg/file`、`cache/temp/business/migrate` 归为「未归属视频」「未归属文件」「缓存与临时」伪会话；`db_storage/config/resource/apm_record` 及未知目录只统计受保护大小、不进入候选；白名单（`msg/attach/`、`msg/video/`、`msg/file/`、`msg/migrate/`、`cache/`、`temp/`、`business/`）与隔离区 manifest `layout` 字段支持 4.x 移入/还原；不读数据库、不取钥；`.dat` 加密图片禁用系统预览并提示；UI 显示「微信 4.x · 无密钥文件分析模式」与受保护目录统计。
- 根目录 `main.go` + `mygo.json` + `resources/icon.png`：MyGo 原生 GUI 入口与打包配置（`go tool mygo dev` / `go tool mygo build` 已验证）。
- 门标：扫描核心实机核对得到 491 会话 / 约 65k 文件 / 逻辑 12.63 GiB / 去重 12.03 GiB / 2,062 个硬链接组，与需求基线一致；全量测试通过。

尚未实现（后续迭代）：

- 扫描缓存与重开增量校验（重开 ≤1s）。
- 会话详情页头像使用真实 `Avatar/<hash>.jpg`（当前列表行懒加载，详情页为占位头像）。
- Windows / 4.x / 名称解析（授权取钥）等 P1。
- 清理操作目前为 `SyncOps=false` 时后台 goroutine + Post，尚未加进度条（大批量移动时按钮禁用）。
