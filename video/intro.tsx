import {
  Audio,
  Box,
  Column,
  Row,
  Sequence,
  Spacer,
  Stack,
  SVG,
  Text,
  defineVideo,
  ease,
  interpolate,
  linearGradient,
  loadSVG,
  radialGradient,
  spring,
  synthSound,
} from "motionscript"

const FONT = "PingFang SC"
const MONO = "Menlo"

const logo = loadSVG("../assets/logo/liaoqing-mark.svg")
const appIcon = loadSVG("../assets/logo/liaoqing-app-icon.svg")

const BG = "#08111F"
const TEXT = "#F5F7FB"
const MUTED = "#95A4BA"
const BLUE = "#4C8DFF"
const TEAL = "#22BFA0"
const ACCENT = linearGradient({ from: BLUE, to: TEAL, angle: 135, oklab: true })
const GLOW = radialGradient({
  stops: [
    ["rgba(76, 141, 255, 0.28)", 0],
    ["rgba(34, 191, 160, 0.10)", 0.45],
    ["rgba(8, 17, 31, 0)", 1],
  ],
  center: [0.5, 0.45],
})
const CHIME = synthSound(0.9, (t) => {
  const env = Math.exp(-4.6 * t) * Math.min(t / 0.006, 1)
  return 0.18 * env * (Math.sin(2 * Math.PI * 523.25 * t) + 0.45 * Math.sin(2 * Math.PI * 784 * t))
})
const TICK = synthSound(0.12, (t) => {
  const env = Math.exp(-32 * t) * Math.min(t / 0.002, 1)
  return 0.16 * env * Math.sin(2 * Math.PI * 880 * t)
})

const clamp01 = (v: number) => Math.max(0, Math.min(1, v))
const sceneFade = (s: any, dur: number, fadeIn = 10, fadeOut = 12) => {
  const a = interpolate(s.exact, [0, fadeIn], [0, 1], { easing: ease.out })
  const b = interpolate(s.exact, [dur - fadeOut, dur - 1], [1, 0], { easing: ease.inOut })
  return a * b
}

function trafficDots() {
  return (
    <Row gap={6} align="center">
      <Box width={11} height={11} radius={6} background="#FF5F57" />
      <Box width={11} height={11} radius={6} background="#FEBC2E" />
      <Box width={11} height={11} radius={6} background="#28C840" />
    </Row>
  )
}

function appChrome(body: any, width = 844, height = 400) {
  return (
    <Column
      width={width}
      height={height}
      background="#FFFFFF"
      radius={14}
      overflow="clip"
      border="1px solid rgba(15, 23, 42, 0.08)"
      shadow={{ y: 22, blur: 50, color: "rgba(0, 0, 0, 0.45)" }}
    >
      <Row
        width="fill"
        height={34}
        padding={[0, 12]}
        align="center"
        gap={10}
        background="#EEF1F5"
        border="1px solid #E2E6EC"
        borderWidth={[0, 0, 1, 0]}
      >
        {trafficDots()}
        <Text fontFamily={FONT} fontSize={12} fontWeight="bold" color="#1C1C1E">
          聊轻
        </Text>
        <Box width={1} height={14} background="#D4D9E1" />
        <Text fontFamily={MONO} fontSize={10} color="#6B7280">
          e1eaa5f5 ▾
        </Text>
        <Spacer />
        <Text fontFamily={FONT} fontSize={10} color="#4B5563">
          大文件
        </Text>
        <Text fontFamily={FONT} fontSize={10} color="#4B5563">
          隔离区
        </Text>
        <Box padding={[3, 9]} radius={5} border="1px solid #D5DBE3" background="#FFFFFF">
          <Text fontFamily={FONT} fontSize={10} color="#374151">
            重扫
          </Text>
        </Box>
      </Row>
      <Row width="fill" height="fill" direction="row">
        {body}
      </Row>
    </Column>
  )
}

const SESSIONS = [
  { id: "18bd3151", size: "1.8 GB", count: "406 项", pct: "86%", color: "#5B8DEF", cat: "视频" },
  { id: "9e00952e", size: "1.1 GB", count: "937 项", pct: "51%", color: "#27B37F", cat: "OpenData" },
  { id: "1834b43b", size: "1.0 GB", count: "531 项", pct: "74%", color: "#5B8DEF", cat: "视频" },
  { id: "d033072c", size: "775 MB", count: "11,699 项", pct: "94%", color: "#27B37F", cat: "图片" },
  { id: "232ded65", size: "773 MB", count: "3,550 项", pct: "75%", color: "#9070E0", cat: "OpenData" },
  { id: "b1cc2b52", size: "682 MB", count: "14,896 项", pct: "98%", color: "#27B37F", cat: "图片" },
  { id: "3dbead6e", size: "483 MB", count: "832 项", pct: "81%", color: "#5B8DEF", cat: "视频" },
]

const FILES = [
  { name: "347_1792048926_raw.mp4", dir: "Video/", badge: "原始视频", size: "799 MB", time: "2026-10-15 15:22" },
  { name: "360_1796995896_raw.mp4", dir: "Video/", badge: "原始视频", size: "118 MB", time: "2026-12-11 21:31" },
  { name: "348_1795351319_raw.mp4", dir: "Video/", badge: "原始视频", size: "92.3 MB", time: "2026-12-01 20:41" },
  { name: "季度复盘-final.pdf", dir: "File/", badge: "", size: "23.4 MB", time: "2026-11-20 16:08" },
  { name: "报价单-终版.xlsx", dir: "File/", badge: "", size: "12.6 MB", time: "2026-11-18 10:22" },
]

function hero(s: any) {
  const dur = 96
  const logoIn = spring(s, { duration: 0.8, bounce: 0.25 })
  const titleIn = spring(s.shift(8), { duration: 0.7, bounce: 0.18 })
  const subIn = spring(s.shift(16), { duration: 0.7, bounce: 0.14 })
  const fade = sceneFade(s, dur, 8, 14)
  return (
    <Column
      width="100%"
      height="100%"
      align="center"
      justify="center"
      gap={10}
      opacity={fade}
    >
      <Audio src={CHIME} volume={0.45} />
      <Stack width="100%" height="100%" position="absolute" top={0} left={0}>
        <Box width="100%" height="100%" background={GLOW} />
      </Stack>
      <SVG
        src={logo}
        width={104}
        height={98}
        opacity={Math.min(logoIn * 1.8, 1)}
        y={18 * (1 - logoIn)}
      />
      <Box overflow="clip" height={104} margin={[6, 0, 0, 0]}>
        <Text
          fontFamily={FONT}
          fontSize={82}
          fontWeight="bold"
          color={TEXT}
          letterSpacing={6}
          y={92 * (1 - titleIn)}
          opacity={Math.min(titleIn * 1.6, 1)}
        >
          聊轻
        </Text>
      </Box>
      <Text
        fontFamily={FONT}
        fontSize={22}
        fontWeight="medium"
        color="#7FD9C8"
        letterSpacing={3}
        opacity={subIn}
        y={14 * (1 - subIn)}
      >
        让聊天变轻
      </Text>
      <Row gap={10} margin={[14, 0, 0, 0]}>
        {["只读分析", "隔离可逆", "原生 MyGo"].map((label, i) => {
          const p = spring(s.shift(22 + i * 5), { duration: 0.55, bounce: 0.16 })
          return (
            <Box
              padding={[7, 15]}
              radius={999}
              background="rgba(17, 28, 46, 0.85)"
              border="1px solid rgba(255,255,255,0.12)"
              opacity={Math.min(p * 1.8, 1)}
              y={14 * (1 - p)}
            >
              <Text fontFamily={FONT} fontSize={13} color="#C7D2E5">
                {label}
              </Text>
            </Box>
          )
        })}
      </Row>
    </Column>
  )
}

const BARS = [
  { label: "视频", size: "3.83 GB", pct: 0.31, color: "#5B8DEF" },
  { label: "图片", size: "3.63 GB", pct: 0.29, color: "#27B37F" },
  { label: "OpenData", size: "3.03 GB", pct: 0.24, color: "#9070E0" },
  { label: "文件", size: "2.13 GB", pct: 0.16, color: "#D99A2B" },
]

function problem(s: any) {
  const dur = 126
  const fade = sceneFade(s, dur, 10, 12)
  const big = spring(s.shift(4), { duration: 0.7, bounce: 0.16 })
  const q = spring(s.shift(42), { duration: 0.7, bounce: 0.14 })
  return (
    <Column width="100%" height="100%" padding={[56, 72]} opacity={fade} justify="center">
      <Audio src={CHIME} volume={0.4} />
      <Text fontFamily={FONT} fontSize={15} color={BLUE} letterSpacing={2} fontWeight="semibold">
        微信占了多少？
      </Text>
      <Row align="end" gap={14} margin={[10, 0, 0, 0]}>
        <Text
          fontFamily={FONT}
          fontSize={110}
          fontWeight="black"
          color={TEXT}
          letterSpacing={-2}
          fontFeatures="tnum"
          opacity={Math.min(big * 1.5, 1)}
          y={26 * (1 - big)}
        >
          12.6 GB
        </Text>
        <Column gap={4} margin={[0, 0, 16, 0]}>
          <Text fontFamily={FONT} fontSize={18} color={MUTED}>
            聊天附件逻辑占用
          </Text>
          <Text fontFamily={FONT} fontSize={14} color="#64748B">
            491 个会话 · 约 6.5 万个文件
          </Text>
        </Column>
      </Row>
      <Column gap={11} margin={[26, 0, 0, 0]} width={780}>
        {BARS.map((b, i) => {
          const p = spring(s.shift(15 + i * 5), { duration: 0.7, bounce: 0.12 })
          const w = 620 * b.pct * clamp01(p)
          return (
            <Row gap={14} align="center">
              <Text fontFamily={FONT} fontSize={14} color="#CBD5E1" width={74}>
                {b.label}
              </Text>
              <Box width={620} height={14} radius={7} background="rgba(255,255,255,0.07)">
                <Box width={Math.max(8, w)} height={14} radius={7} background={b.color} />
              </Box>
              <Text fontFamily={MONO} fontSize={13} color={MUTED} width={88} fontFeatures="tnum">
                {b.size}
              </Text>
            </Row>
          )
        })}
      </Column>
      <Row margin={[28, 0, 0, 0]} gap={8} opacity={Math.min(q * 1.6, 1)} y={14 * (1 - q)}>
        <Text fontFamily={FONT} fontSize={26} fontWeight="bold" color={TEXT}>
          但
        </Text>
        <Text fontFamily={FONT} fontSize={26} fontWeight="bold" color="#7FD9C8">
          哪个会话、哪个文件最占？
        </Text>
      </Row>
    </Column>
  )
}

function sessionUI(s: any) {
  const dur = 186
  const fade = sceneFade(s, dur, 10, 12)
  const winIn = spring(s, { duration: 0.8, bounce: 0.12 })
  const sidebar = (
    <Column
      width={238}
      height="fill"
      background="#F3F5F8"
      border="1px solid #E4E8EE"
      borderWidth={[0, 1, 0, 0]}
      padding={[10, 8]}
      gap={4}
    >
      <Row align="end" gap={5} padding={[2, 6]}>
        <Text fontFamily={FONT} fontSize={10} color="#8B93A1">
          总占用
        </Text>
        <Text fontFamily={FONT} fontSize={16} fontWeight="bold" color="#1F2937">
          12.6 GB
        </Text>
      </Row>
      <Box height={24} radius={6} background="#FFFFFF" border="1px solid #E1E6ED" padding={[3, 8]}>
        <Text fontFamily={FONT} fontSize={9} color="#9AA3B2">
          搜索会话名称或标识…
        </Text>
      </Box>
      {SESSIONS.map((it, i) => {
        const p = spring(s.shift(8 + i * 3), { duration: 0.45, bounce: 0.1 })
        const active = i === 0
        return (
          <Row
            height={36}
            padding={[0, 6]}
            radius={7}
            gap={8}
            align="center"
            background={active ? "#DCE9FF" : "transparent"}
            opacity={Math.min(p * 1.4, 1)}
            y={8 * (1 - p)}
          >
            <Box width={22} height={22} radius={11} background={it.color} />
            <Column gap={1} grow={1}>
              <Row justify="between" align="center">
                <Text fontFamily={MONO} fontSize={10} fontWeight="bold" color="#1F2937">
                  {it.id}
                </Text>
                <Text fontFamily={FONT} fontSize={10} fontWeight="bold" color="#1F2937" fontFeatures="tnum">
                  {it.size}
                </Text>
              </Row>
              <Text fontFamily={FONT} fontSize={8} color="#7B8494">
                {it.count} · {it.cat} {it.pct}
              </Text>
            </Column>
          </Row>
        )
      })}
    </Column>
  )

  const main = (
    <Column width="fill" height="fill" background="#FFFFFF" padding={[12, 16]} gap={8}>
      <Row align="center" gap={10}>
        <Box width={30} height={30} radius={15} background="#F0C76A" />
        <Column gap={2} grow={1}>
          <Text fontFamily={MONO} fontSize={15} fontWeight="bold" color="#111827">
            18bd3151
          </Text>
          <Text fontFamily={FONT} fontSize={9} color="#6B7280">
            406 项 · 逻辑 1.8 GB
          </Text>
        </Column>
        <Box padding={[4, 9]} radius={6} background="#F1F3F6">
          <Text fontFamily={FONT} fontSize={9} color="#4B5563">
            重命名
          </Text>
        </Box>
      </Row>
      <Row height={6} radius={3} overflow="clip" gap={1} width="fill">
        <Box width={390} height={6} background="#5B8DEF" />
        <Box width={48} height={6} background="#27B37F" />
        <Box width={14} height={6} background="#9070E0" />
        <Box width={10} height={6} background="#D99A2B" />
      </Row>
      <Row gap={10} align="center">
        <Text fontFamily={FONT} fontSize={8} color="#6B7280">
          视频 86%
        </Text>
        <Text fontFamily={FONT} fontSize={8} color="#6B7280">
          图片 10%
        </Text>
        <Text fontFamily={FONT} fontSize={8} color="#6B7280">
          OpenData 3%
        </Text>
        <Text fontFamily={FONT} fontSize={8} color="#6B7280">
          其他 1 类 1%
        </Text>
      </Row>
      <Row gap={8} align="center" margin={[4, 0, 0, 0]}>
        <Box padding={[3, 8]} radius={5} background="#F1F3F6">
          <Text fontFamily={FONT} fontSize={9} fontWeight="semibold" color="#1F2937">
            排序 大小
          </Text>
        </Box>
        <Box height={22} width={150} radius={6} border="1px solid #E1E6ED" padding={[3, 8]}>
          <Text fontFamily={FONT} fontSize={9} color="#9AA3B2">
            筛选文件名…
          </Text>
        </Box>
        <Box padding={[3, 8]} radius={5} border="1px solid #DDE3EB">
          <Text fontFamily={FONT} fontSize={9} color="#374151">
            筛选
          </Text>
        </Box>
        <Spacer />
        <Box padding={[3, 8]} radius={5} background="#1F2937">
          <Text fontFamily={FONT} fontSize={9} color="#FFFFFF">
            列表 | 方块
          </Text>
        </Box>
      </Row>
      <Row gap={8} padding={[4, 4, 4, 4]} borderWidth={[1, 0, 1, 0]} border="1px solid #EEF1F5">
        <Text fontFamily={FONT} fontSize={8} color="#8B93A1" width={18}>
          ☐
        </Text>
        <Text fontFamily={FONT} fontSize={8} color="#8B93A1" width={210}>
          文件名
        </Text>
        <Text fontFamily={FONT} fontSize={8} color="#8B93A1" width={64}>
          标签
        </Text>
        <Spacer />
        <Text fontFamily={FONT} fontSize={8} color="#8B93A1" width={58}>
          大小
        </Text>
        <Text fontFamily={FONT} fontSize={8} color="#8B93A1" width={84}>
          修改时间
        </Text>
      </Row>
      <Column gap={3}>
        {FILES.map((f, i) => {
          const p = spring(s.shift(14 + i * 4), { duration: 0.42, bounce: 0.1 })
          return (
            <Row
              height={32}
              align="center"
              gap={8}
              padding={[0, 4]}
              opacity={Math.min(p * 1.4, 1)}
              y={10 * (1 - p)}
            >
              <Box width={13} height={13} radius={3} border="1px solid #C4CBD6" />
              <Column gap={1} width={210}>
                <Text fontFamily={MONO} fontSize={10} fontWeight="medium" color="#111827">
                  {f.name}
                </Text>
                <Text fontFamily={MONO} fontSize={8} color="#8B93A1">
                  18bd3151/{f.dir}
                </Text>
              </Column>
              <Row width={64}>
                {f.badge ? (
                  <Box padding={[1, 5]} radius={4} background="#E8F0FF">
                    <Text fontFamily={FONT} fontSize={7} fontWeight="semibold" color="#2563EB">
                      {f.badge}
                    </Text>
                  </Box>
                ) : (
                  <Box />
                )}
              </Row>
              <Spacer />
              <Text fontFamily={FONT} fontSize={10} fontWeight="bold" color="#111827" width={58} textAlign="end" fontFeatures="tnum">
                {f.size}
              </Text>
              <Text fontFamily={MONO} fontSize={8} color="#6B7280" width={84} textAlign="end">
                {f.time}
              </Text>
              <Box padding={[2, 6]} radius={4} border="1px solid #DDE3EB">
                <Text fontFamily={FONT} fontSize={8} color="#374151">
                  预览
                </Text>
              </Box>
            </Row>
          )
        })}
      </Column>
    </Column>
  )

  return (
    <Column width="100%" height="100%" align="center" justify="center" gap={12} opacity={fade}>
      <Audio src={CHIME} volume={0.4} />
      <Row gap={10} align="center" opacity={Math.min(winIn * 1.8, 1)}>
        <Text fontFamily={MONO} fontSize={13} fontWeight="bold" color={BLUE} letterSpacing={1.5}>
          01
        </Text>
        <Text fontFamily={FONT} fontSize={17} fontWeight="semibold" color={TEXT}>
          只读盘点 · 会话、类型、文件一目了然
        </Text>
      </Row>
      <Box opacity={Math.min(winIn * 1.6, 1)} y={26 * (1 - winIn)} scale={0.96 + 0.04 * winIn}>
        {appChrome(
          <Row width="fill" height="fill" direction="row">
            {sidebar}
            {main}
          </Row>,
        )}
      </Box>
      <Text fontFamily={FONT} fontSize={12} color={MUTED}>
        不读取消息正文 · 不写微信目录 · 按会话与文件大小排序
      </Text>
    </Column>
  )
}

const BLOCKS = [
  { x: 4, y: 4, w: 420, h: 252, label: "347_1792048926_raw.mp4", size: "799 MB", color: "#E4ECFF", fg: "#1E3A8A", big: true },
  { x: 428, y: 4, w: 230, h: 160, label: "360_..._raw.mp4", size: "412 MB", color: "#E4F6EE", fg: "#166534" },
  { x: 662, y: 4, w: 138, h: 160, label: "358_..._raw.mp4", size: "247 MB", color: "#FDF3DF", fg: "#92400E" },
  { x: 428, y: 174, w: 232, h: 82, label: "季度复盘.pdf", size: "23.4 MB", color: "#F3EDFF", fg: "#5B21B6" },
  { x: 664, y: 174, w: 78, h: 82, label: "报价单", size: "12.6 MB", color: "#FDF3DF", fg: "#92400E" },
  { x: 746, y: 174, w: 54, h: 82, label: "图片", size: "1.8 MB", color: "#E4F6EE", fg: "#166534" },
]

function treemap(s: any) {
  const dur = 192
  const fade = sceneFade(s, dur, 10, 12)
  const winIn = spring(s, { duration: 0.75, bounce: 0.12 })
  const main = (
    <Column width="fill" height="fill" background="#FFFFFF" padding={[12, 16]} gap={8}>
      <Row align="center" gap={10}>
        <Text fontFamily={FONT} fontSize={11} fontWeight="semibold" color="#111827">
          全部会话 · 按占用大小
        </Text>
        <Spacer />
        <Box padding={[3, 8]} radius={5} background="#1F2937">
          <Text fontFamily={FONT} fontSize={9} color="#FFFFFF">
            列表 | 方块
          </Text>
        </Box>
      </Row>
      <Box width="fill" height={260} background="#FFFFFF" position="relative" overflow="clip">
        {BLOCKS.map((b, i) => {
          const p = spring(s.shift(10 + i * 5), { duration: 0.62, bounce: 0.14 })
          const sc = 0.86 + 0.14 * clamp01(p)
          const highlight = b.big ? interpolate(s.exact, [78, 100], [0, 1], { easing: ease.out }) : 0
          return (
            <Box
              position="absolute"
              left={b.x}
              top={b.y}
              width={b.w}
              height={b.h}
              radius={8}
              background={b.color}
              border={b.big ? `${1 + 2.2 * highlight}px solid ${highlight > 0.1 ? BLUE : "rgba(37,99,235,0.22)"}` : "1px solid rgba(15,23,42,0.07)"}
              padding={8}
              gap={2}
              opacity={Math.min(p * 1.5, 1)}
              scale={sc}
              origin={[0, 0]}
              shadow={b.big && highlight > 0.5 ? { y: 6, blur: 18, color: "rgba(37, 99, 235, 0.25)" } : undefined}
            >
              <Text fontFamily={MONO} fontSize={b.big ? 12 : 10} fontWeight="bold" color={b.fg} maxLines={1}>
                {b.label}
              </Text>
              <Text fontFamily={MONO} fontSize={b.big ? 13 : 9} fontWeight="bold" color={b.fg} fontFeatures="tnum">
                {b.size}
              </Text>
              {b.big ? (
                <Box
                  position="absolute"
                  right={8}
                  bottom={8}
                  padding={[3, 8]}
                  radius={999}
                  background="#2563EB"
                  opacity={highlight}
                >
                  <Text fontFamily={FONT} fontSize={9} fontWeight="semibold" color="#FFFFFF">
                    最大的文件
                  </Text>
                </Box>
              ) : null}
            </Box>
          )
        })}
      </Box>
      <Row align="center" gap={8}>
        <Text fontFamily={FONT} fontSize={9} color="#6B7280">
          仅显示最大的 120 个文件 · 其余 64,863 个文件 · 6.3 GB
        </Text>
        <Spacer />
        <Box padding={[3, 8]} radius={5} border="1px solid #DDE3EB">
          <Text fontFamily={FONT} fontSize={9} color="#374151">
            列表查看全部
          </Text>
        </Box>
      </Row>
    </Column>
  )
  return (
    <Column width="100%" height="100%" align="center" justify="center" gap={12} opacity={fade}>
      <Audio src={CHIME} volume={0.4} />
      <Row gap={10} align="center" opacity={Math.min(winIn * 1.8, 1)}>
        <Text fontFamily={MONO} fontSize={13} fontWeight="bold" color={TEAL} letterSpacing={1.5}>
          02
        </Text>
        <Text fontFamily={FONT} fontSize={17} fontWeight="semibold" color={TEXT}>
          矩形树图 · 方块面积就是占用大小
        </Text>
      </Row>
      <Box opacity={Math.min(winIn * 1.6, 1)} y={26 * (1 - winIn)} scale={0.96 + 0.04 * winIn}>
        {appChrome(main)}
      </Box>
      <Text fontFamily={FONT} fontSize={12} color={MUTED}>
        会话级 → 文件级下钻，一眼看到 799 MB 的原始视频
      </Text>
    </Column>
  )
}

function cleanupScene(s: any) {
  const dur = 132
  const fade = sceneFade(s, dur, 10, 12)
  const head = spring(s, { duration: 0.65, bounce: 0.12 })
  const cardL = spring(s.shift(4), { duration: 0.65, bounce: 0.12 })
  const cardR = spring(s.shift(16), { duration: 0.7, bounce: 0.12 })
  const arrow = spring(s.shift(22), { duration: 0.55, bounce: 0.12 })
  const moved = spring(s.shift(50), { duration: 0.65, bounce: 0.12 })
  const checks = [16, 26, 999]
  const rows = [
    { name: "347_1792048926_raw.mp4", meta: "原始视频 · 799 MB", size: "799 MB" },
    { name: "360_1796995896_raw.mp4", meta: "原始视频 · 118 MB", size: "118 MB" },
    { name: "季度复盘-final.pdf", meta: "文件 · 23.4 MB", size: "23.4 MB" },
  ]
  return (
    <Column width="100%" height="100%" align="center" justify="center" gap={12} opacity={fade}>
      <Audio src={TICK} volume={0.4} />
      <Row gap={10} align="center" opacity={Math.min(head * 1.8, 1)}>
        <Text fontFamily={MONO} fontSize={13} fontWeight="bold" color={BLUE} letterSpacing={1.5}>
          03
        </Text>
        <Text fontFamily={FONT} fontSize={17} fontWeight="semibold" color={TEXT}>
          可逆清理 · 先移入隔离区，再决定是否删除
        </Text>
      </Row>
      <Row gap={16} align="center" width={880} height={350} justify="center">
        <Column
          width={430}
          height={330}
          background="#101B2E"
          radius={12}
          border="1px solid rgba(255,255,255,0.10)"
          padding={14}
          gap={8}
          opacity={Math.min(cardL * 1.4, 1)}
          y={20 * (1 - cardL)}
        >
          <Text fontFamily={FONT} fontSize={10} color={MUTED}>
            勾选不需要的文件
          </Text>
          <Column gap={4}>
            {rows.map((r, i) => {
              const chk = interpolate(s.exact, [checks[i], checks[i] + 6], [0, 1], { easing: ease.out })
              return (
                <Row
                  height={42}
                  align="center"
                  gap={10}
                  padding={[0, 10]}
                  radius={8}
                  background={chk > 0.5 ? "rgba(76,141,255,0.16)" : "rgba(255,255,255,0.03)"}
                  border={chk > 0.5 ? "1px solid rgba(76,141,255,0.45)" : "1px solid rgba(255,255,255,0.06)"}
                >
                  <Box
                    width={16}
                    height={16}
                    radius={4}
                    background={chk > 0.5 ? BLUE : "transparent"}
                    border="1px solid #64748B"
                    align="center"
                    justify="center"
                  >
                    <Text fontFamily={FONT} fontSize={11} fontWeight="bold" color="#FFFFFF" opacity={chk}>
                      ✓
                    </Text>
                  </Box>
                  <Column gap={1} grow={1}>
                    <Text fontFamily={MONO} fontSize={10} fontWeight="medium" color="#E2E8F0">
                      {r.name}
                    </Text>
                    <Text fontFamily={FONT} fontSize={8} color="#8CA0BA">
                      {r.meta}
                    </Text>
                  </Column>
                  <Text fontFamily={FONT} fontSize={10} fontWeight="bold" color="#E2E8F0" fontFeatures="tnum">
                    {r.size}
                  </Text>
                </Row>
              )
            })}
          </Column>
          <Spacer />
          <Row
            padding={[8, 10]}
            radius={8}
            background="rgba(34,191,160,0.10)"
            border="1px solid rgba(34,191,160,0.28)"
            align="center"
            opacity={interpolate(s.exact, [42, 52], [0, 1], { easing: ease.out })}
          >
            <Text fontFamily={FONT} fontSize={10} color="#CBD5E1">
              已选 2 项 · 逻辑 917 MB
            </Text>
            <Spacer />
            <Text fontFamily={FONT} fontSize={11} fontWeight="bold" color="#7FD9C8">
              预计可释放 917 MB
            </Text>
          </Row>
        </Column>
        <Column align="center" gap={4} opacity={Math.min(arrow * 1.6, 1)} x={10 * (1 - arrow)}>
          <Box width={34} height={2} background="rgba(255,255,255,0.28)" />
          <Text fontFamily={FONT} fontSize={18} color="#7FD9C8">
            →
          </Text>
          <Text fontFamily={FONT} fontSize={9} color={MUTED}>
            同卷移动
          </Text>
        </Column>
        <Column
          width={360}
          height={330}
          background="#101B2E"
          radius={12}
          border="1px solid rgba(255,255,255,0.10)"
          padding={14}
          gap={8}
          opacity={Math.min(cardR * 1.4, 1)}
          x={24 * (1 - cardR)}
        >
          <Row align="center" gap={8}>
            <Text fontFamily={FONT} fontSize={13} fontWeight="bold" color="#F5F7FB">
              隔离区
            </Text>
            <Box padding={[2, 7]} radius={999} background="rgba(76,141,255,0.16)">
              <Text fontFamily={FONT} fontSize={8} color="#93B7FF">
                1 个批次 · 2 项
              </Text>
            </Box>
          </Row>
          <Text fontFamily={FONT} fontSize={9} color={MUTED} lineHeight={1.5}>
            文件尚未释放磁盘空间，清空隔离区或永久删除后才会释放。
          </Text>
          <Box
            padding={[10, 12]}
            radius={9}
            background="rgba(255,255,255,0.03)"
            border="1px solid rgba(255,255,255,0.07)"
            gap={5}
            opacity={Math.min(moved * 1.4, 1)}
            y={16 * (1 - moved)}
          >
            <Text fontFamily={MONO} fontSize={9} color="#CBD5E1">
              B-20261216-1130
            </Text>
            <Text fontFamily={FONT} fontSize={8} color="#8CA0BA">
              账号 e1eaa5f5 · 2 项 · 可还原
            </Text>
            <Row gap={6} margin={[4, 0, 0, 0]}>
              <Box padding={[3, 8]} radius={5} background="#E8F0FF">
                <Text fontFamily={FONT} fontSize={8} fontWeight="semibold" color="#2563EB">
                  还原此批
                </Text>
              </Box>
              <Box padding={[3, 8]} radius={5} background="#FEE9E7">
                <Text fontFamily={FONT} fontSize={8} fontWeight="semibold" color="#DC2626">
                  永久删除…
                </Text>
              </Box>
            </Row>
          </Box>
          <Spacer />
          <Text fontFamily={FONT} fontSize={9} color="#7FD9C8">
            ✓ 还原保持原路径 · 内容与时间不变
          </Text>
          <Text fontFamily={FONT} fontSize={9} color="#94A3B8">
            清理不强制关闭微信，风险提示后由你决定
          </Text>
        </Column>
      </Row>
      <Text fontFamily={FONT} fontSize={12} color={MUTED}>
        移入隔离区可随时还原 · 永久删除前二次确认 · 冲突不覆盖
      </Text>
    </Column>
  )
}

const FEATURES = [
  { tag: "3.8.x", title: "完整支持", desc: "会话排行 · 类型占比 · 文件列表" },
  { tag: "4.x", title: "无密钥文件分析", desc: "只读文件路径 · 不碰数据库" },
  { tag: "多账号", title: "切换与别名", desc: "独立选区 · 本地别名 · 缓存" },
]

function features(s: any) {
  const dur = 102
  const fade = sceneFade(s, dur, 10, 10)
  const head = spring(s, { duration: 0.65, bounce: 0.12 })
  const privacy = spring(s.shift(34), { duration: 0.65, bounce: 0.14 })
  return (
    <Column width="100%" height="100%" align="center" justify="center" gap={18} opacity={fade}>
      <Audio src={CHIME} volume={0.4} />
      <Column align="center" gap={6} opacity={Math.min(head * 1.6, 1)} y={14 * (1 - head)}>
        <Text fontFamily={FONT} fontSize={34} fontWeight="bold" color={TEXT}>
          只读、可逆、本机运行
        </Text>
        <Text fontFamily={FONT} fontSize={14} color={MUTED}>
          原生界面 · 无 WebView · 零遥测
        </Text>
      </Column>
      <Row gap={14} margin={[6, 0, 0, 0]}>
        {FEATURES.map((f, i) => {
          const p = spring(s.shift(8 + i * 6), { duration: 0.6, bounce: 0.14 })
          return (
            <Column
              width={250}
              height={130}
              padding={[16, 16]}
              gap={6}
              radius={12}
              background="#101B2E"
              border="1px solid rgba(255,255,255,0.10)"
              opacity={Math.min(p * 1.5, 1)}
              y={18 * (1 - p)}
            >
              <Box padding={[2, 8]} radius={999} background="rgba(76,141,255,0.16)" alignSelf="start">
                <Text fontFamily={MONO} fontSize={10} fontWeight="bold" color="#93B7FF">
                  {f.tag}
                </Text>
              </Box>
              <Text fontFamily={FONT} fontSize={17} fontWeight="bold" color={TEXT}>
                {f.title}
              </Text>
              <Text fontFamily={FONT} fontSize={11} color={MUTED}>
                {f.desc}
              </Text>
            </Column>
          )
        })}
      </Row>
      <Row gap={8} opacity={Math.min(privacy * 1.6, 1)} y={12 * (1 - privacy)}>
        {["不读消息正文", "不导出聊天记录", "不上传数据"].map((label) => (
          <Box
            padding={[5, 11]}
            radius={999}
            background="rgba(255,255,255,0.05)"
            border="1px solid rgba(255,255,255,0.08)"
          >
            <Text fontFamily={FONT} fontSize={11} color="#A9B8CD">
              {label}
            </Text>
          </Box>
        ))}
      </Row>
    </Column>
  )
}

function endCard(s: any) {
  const dur = 96
  const fade = sceneFade(s, dur, 10, 8)
  const logoIn = spring(s, { duration: 0.75, bounce: 0.2 })
  const titleIn = spring(s.shift(6), { duration: 0.65, bounce: 0.14 })
  const urlIn = spring(s.shift(14), { duration: 0.65, bounce: 0.12 })
  return (
    <Column width="100%" height="100%" align="center" justify="center" gap={8} opacity={fade}>
      <Audio src={CHIME} volume={0.45} />
      <SVG
        src={appIcon}
        width={94}
        height={94}
        opacity={Math.min(logoIn * 1.6, 1)}
        y={12 * (1 - logoIn)}
      />
      <Row gap={10} align="center" margin={[8, 0, 0, 0]} opacity={Math.min(titleIn * 1.6, 1)} y={12 * (1 - titleIn)}>
        <Text fontFamily={FONT} fontSize={38} fontWeight="bold" color={TEXT} letterSpacing={2}>
          聊轻
        </Text>
        <Text fontFamily={FONT} fontSize={14} color="#7FD9C8" fontWeight="medium" letterSpacing={1}>
          让聊天变轻
        </Text>
      </Row>
      <Box padding={[8, 16]} radius={9} background="rgba(255,255,255,0.05)" border="1px solid rgba(255,255,255,0.10)" opacity={urlIn} y={10 * (1 - urlIn)}>
        <Text fontFamily={MONO} fontSize={13} color="#C7D2E5">
          github.com/pingfury108/liaoqing
        </Text>
      </Box>
      <Text fontFamily={FONT} fontSize={11} color={MUTED} opacity={urlIn}>
        GitHub Releases 下载 macOS / Windows 安装包 · 自动更新
      </Text>
    </Column>
  )
}

export default defineVideo({
  width: 1920,
  height: 1080,
  fps: 30,
  duration: "30s",
  scale: 2,
  background: BG,
  render(frame) {
    return (
      <Stack width="100%" height="100%" background={BG}>
        <Box width="100%" height="100%" background={GLOW} />
        <Sequence from={0} duration={96}>
          {(s) => hero(s)}
        </Sequence>
        <Sequence from={90} duration={126}>
          {(s) => problem(s)}
        </Sequence>
        <Sequence from={210} duration={186}>
          {(s) => sessionUI(s)}
        </Sequence>
        <Sequence from={390} duration={192}>
          {(s) => treemap(s)}
        </Sequence>
        <Sequence from={582} duration={132}>
          {(s) => cleanupScene(s)}
        </Sequence>
        <Sequence from={708} duration={102}>
          {(s) => features(s)}
        </Sequence>
        <Sequence from={804} duration={96}>
          {(s) => endCard(s)}
        </Sequence>
      </Stack>
    )
  },
})
