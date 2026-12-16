package index

import (
	"crypto/md5"
	"encoding/gob"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/pingfury108/liaoqing/internal/wx"
)

const cacheVersion = 1

type cacheEnvelope struct {
	Version  int
	Root     wx.Root
	Scanned  time.Time
	Snapshot *Snapshot
}

// CachePath 返回某个账号对应的缓存文件路径。
func CachePath(cacheDir string, root wx.Root) string {
	sum := md5.Sum([]byte(string(root.Layout) + "|" + filepath.Clean(root.BaseDir()) + "|" + filepath.Clean(root.AccountDir)))
	key := shortHash(root.AccountHash) + "-" + hex.EncodeToString(sum[:6])
	return filepath.Join(cacheDir, "scan-"+key+".gob")
}

func shortHash(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	if s == "" {
		return "acct"
	}
	return s
}

// SaveCache 原子写入扫描结果缓存（0600，只含元数据，不含消息内容）。
func SaveCache(cacheDir string, snap *Snapshot) error {
	if snap == nil || snap.Root.MessageTemp == "" {
		return nil
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return err
	}
	env := cacheEnvelope{
		Version:  cacheVersion,
		Root:     snap.Root,
		Scanned:  snap.ScannedAt,
		Snapshot: snap,
	}
	tmp, err := os.CreateTemp(cacheDir, ".scan-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	enc := gob.NewEncoder(tmp)
	if err := enc.Encode(&env); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	path := CachePath(cacheDir, snap.Root)
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// LoadCache 读取缓存；文件不存在、损坏、版本不符或账号目录不符时返回 false。
func LoadCache(cacheDir string, root wx.Root) (*Snapshot, bool) {
	path := CachePath(cacheDir, root)
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	var env cacheEnvelope
	if err := gob.NewDecoder(f).Decode(&env); err != nil {
		return nil, false
	}
	if env.Version != cacheVersion || env.Snapshot == nil {
		return nil, false
	}
	snap := env.Snapshot
	if filepath.Clean(snap.Root.AccountDir) != filepath.Clean(root.AccountDir) ||
		filepath.Clean(snap.Root.MessageTemp) != filepath.Clean(root.MessageTemp) {
		return nil, false
	}
	if snap.ScannedAt.IsZero() {
		snap.ScannedAt = env.Scanned
	}
	snap.ensureIndex()
	return snap, true
}

func (s *Snapshot) ensureIndex() {
	s.index = make(map[string]int32, len(s.Files))
	for i := range s.Files {
		s.index[s.Files[i].ID] = int32(i)
	}
}

// CacheKey 便于测试/日志：说明缓存的账号与路径。
func CacheKey(root wx.Root) string {
	return fmt.Sprintf("%s@%s", shortHash(root.AccountHash), filepath.Clean(root.MessageTemp))
}
