package wx

import (
	"path"
	"strings"
)

// 4.x 无密钥模式下的伪会话：视频/文件全局存放，无法归属到具体会话。
const (
	SessionUnassignedVideo = "__unassigned_video__"
	SessionUnassignedFile  = "__unassigned_file__"
	SessionUnassignedCache = "__unassigned_cache__"
)

// PseudoSessionLabel 返回伪会话的展示名。
func PseudoSessionLabel(session string) (string, bool) {
	switch session {
	case SessionUnassignedVideo:
		return "未归属视频", true
	case SessionUnassignedFile:
		return "未归属文件", true
	case SessionUnassignedCache:
		return "缓存与临时", true
	default:
		return "", false
	}
}

// Cleanable4xRel 判定 4.x 相对账号目录的路径是否在可清理白名单内。
func Cleanable4xRel(rel string) bool {
	rel = strings.TrimPrefix(strings.ReplaceAll(rel, "\\", "/"), "./")
	if rel == "" || strings.HasPrefix(rel, "/") || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}
	clean := path.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return false
	}
	lower := strings.ToLower(clean) + "/"
	for _, prefix := range []string{
		"msg/attach/",
		"msg/video/",
		"msg/file/",
		"msg/migrate/",
		"cache/",
		"temp/",
		"business/",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// Class4x 是 4.x 文件的归类结果。
type Class4x struct {
	Session  string
	Category Category
	Dir      string
	Flags    uint16
}

// Classify4x 对 4.x 可清理白名单路径做归类；不在白名单内（包括数据库、
// 配置、未知目录）返回 cleanable=false，调用方只统计其占用，不进入候选。
func Classify4x(rel string) (c Class4x, cleanable bool) {
	rel = strings.ReplaceAll(rel, "\\", "/")
	if !Cleanable4xRel(rel) {
		return Class4x{}, false
	}
	segs := strings.Split(rel, "/")
	name := segs[len(segs)-1]
	lower := strings.ToLower(name)
	c.Dir = path.Dir(rel)
	if c.Dir == "." {
		c.Dir = ""
	}
	rawNameFlags := func() uint16 {
		var flags uint16
		if strings.HasSuffix(lower, "_raw.mp4") {
			flags |= FlagRawVideo
		}
		if isThumbName(lower) || isThumbDat(lower) {
			flags |= FlagThumbnail
		}
		return flags
	}
	c.Flags = rawNameFlags()
	top := strings.ToLower(segs[0])
	if top != "msg" {
		// cache / temp / business
		c.Session = SessionUnassignedCache
		c.Category = CatOther
		c.Flags &^= FlagRawVideo
		return c, true
	}
	if len(segs) < 2 {
		return Class4x{}, false
	}
	sub := strings.ToLower(segs[1])
	switch sub {
	case "cache", "temp":
		c.Session = SessionUnassignedCache
		c.Category = CatOther
		return c, true
	case "migrate":
		c.Session = SessionUnassignedCache
		c.Category = CatOther
		return c, true
	case "video":
		c.Session = SessionUnassignedVideo
		if strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg") || strings.HasSuffix(lower, ".png") || strings.Contains(lower, "_thumb") {
			c.Category = CatImage
			c.Flags |= FlagThumbnail
			c.Flags &^= FlagRawVideo
		} else {
			c.Category = CatVideo
		}
		return c, true
	case "file":
		c.Session = SessionUnassignedFile
		c.Category = CatFile
		c.Flags &^= FlagRawVideo
		return c, true
	case "attach":
		// msg/attach/<chatMd5>/<YYYY-MM>/Img|Rec/...
		session := SessionUnassignedFile
		if len(segs) >= 3 && segs[2] != "" && segs[2] != "." && segs[2] != ".." {
			session = segs[2]
		}
		c.Session = session
		kind := ""
		for _, seg := range segs[3:] {
			if strings.EqualFold(seg, "Img") {
				kind = "img"
				break
			}
			if strings.EqualFold(seg, "Rec") {
				kind = "rec"
				break
			}
		}
		switch kind {
		case "img":
			c.Category = CatImage
		case "rec":
			c.Category = categoryByExt(lower)
		default:
			c.Category = CatOther
		}
		// .dat 图片的缩略图变体不标 RawVideo
		c.Flags &^= FlagRawVideo
		return c, true
	}
	// msg 下的其他目录不在白名单；Cleanable4xRel 已拦截，这里兜底。
	return Class4x{}, false
}

func categoryByExt(lower string) Category {
	switch {
	case strings.HasSuffix(lower, ".mp4"), strings.HasSuffix(lower, ".mov"),
		strings.HasSuffix(lower, ".m4v"), strings.HasSuffix(lower, ".avi"),
		strings.HasSuffix(lower, ".mkv"):
		return CatVideo
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"),
		strings.HasSuffix(lower, ".png"), strings.HasSuffix(lower, ".gif"),
		strings.HasSuffix(lower, ".webp"), strings.HasSuffix(lower, ".bmp"),
		strings.HasSuffix(lower, ".heic"), strings.HasSuffix(lower, ".dat"):
		return CatImage
	case strings.HasSuffix(lower, ".amr"), strings.HasSuffix(lower, ".silk"),
		strings.HasSuffix(lower, ".mp3"), strings.HasSuffix(lower, ".m4a"),
		strings.HasSuffix(lower, ".wav"), strings.HasSuffix(lower, ".ogg"),
		strings.HasSuffix(lower, ".opus"):
		return CatAudio
	default:
		return CatFile
	}
}

func isThumbDat(lower string) bool {
	return strings.HasSuffix(lower, "_t.dat") ||
		strings.HasSuffix(lower, "_t_m.dat") ||
		strings.HasSuffix(lower, "_thumb.dat")
}
