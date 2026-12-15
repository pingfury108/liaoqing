package wx

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func mkAccount(t *testing.T, accountDir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(accountDir, "Message", "MessageTemp", "sess1", "Video"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(accountDir, "Avatar"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accountDir, "Message", "MessageTemp", "sess1", "Video", "a.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accountDir, "Avatar", "sess1.jpg"), []byte("jpg"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestValidateAccountAndMessageTemp(t *testing.T) {
	acct := filepath.Join(t.TempDir(), "2.0b4.0.9", "abcdef0123456789")
	mkAccount(t, acct)

	r, err := Validate(acct)
	if err != nil {
		t.Fatal(err)
	}
	if r.MessageTemp != filepath.Join(acct, "Message", "MessageTemp") || r.AccountHash != "abcdef0123456789" {
		t.Fatalf("unexpected root: %+v", r)
	}
	if r.SessionAvatar("sess1") != filepath.Join(acct, "Avatar", "sess1.jpg") {
		t.Fatalf("avatar: %q", r.SessionAvatar("sess1"))
	}

	r2, err := Validate(filepath.Join(acct, "Message", "MessageTemp"))
	if err != nil {
		t.Fatal(err)
	}
	if r2.AccountDir != acct {
		t.Fatalf("account dir %q, want %q", r2.AccountDir, acct)
	}

	if _, err := Validate(filepath.Join(t.TempDir(), "nope")); !errors.Is(err, ErrInvalidRoot) {
		t.Fatalf("err = %v, want ErrInvalidRoot", err)
	}
}

func TestValidateUnsupported4x(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "xwechat_files", "wxid_abc")
	if err := os.MkdirAll(filepath.Join(dir, "db_storage"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Validate(dir); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
}

func TestDiscoverIn(t *testing.T) {
	home := t.TempDir()
	base := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat",
		"Data", "Library", "Application Support", "com.tencent.xinWeChat")
	acct := filepath.Join(base, "2.0b4.0.9", "aaaaaaaaaaaaaaaa")
	mkAccount(t, acct)
	acct2 := filepath.Join(base, "2.0b4.0.9", "bbbbbbbbbbbbbbbb")
	mkAccount(t, acct2)
	// acct2 更近修改，应排在前面
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(acct, old, old); err != nil {
		t.Fatal(err)
	}

	rs, err := discoverIn(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 {
		t.Fatalf("accounts = %d, want 2", len(rs))
	}
	if rs[0].AccountDir != acct2 || rs[1].AccountDir != acct {
		t.Fatalf("order = %q, %q; want acct2, acct", rs[0].AccountDir, rs[1].AccountDir)
	}

	// 只有 4.x 结构
	home2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home2, "Documents", "xwechat_files"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := discoverIn(home2); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}

	// 没有任何数据
	if _, err := discoverIn(t.TempDir()); !errors.Is(err, ErrNoData) {
		t.Fatalf("err = %v, want ErrNoData", err)
	}
}

func TestClassifyFile(t *testing.T) {
	cases := []struct {
		dir, name string
		cat       Category
		flags     uint16
	}{
		{"Video", "347_1796819165_raw.mp4", CatVideo, FlagRawVideo},
		{"Video", "normal.mp4", CatVideo, 0},
		{"Image", "421740325949_.pic.jpg", CatImage, 0},
		{"Image", "421740325949_.pic_thumb.jpg", CatImage, FlagThumbnail},
		{"File", "report.pdf", CatFile, 0},
		{"OpenData", "17_1796230000.dat", CatOpenData, 0},
		{"Audio", "a.amr", CatAudio, 0},
		{"History", "h.dat", CatHistory, 0},
		{"GroupNotice", "n.xml", CatGroupNotice, 0},
		{"Attach", "migrate.bin", CatOther, FlagUnknownCategory},
	}
	for _, c := range cases {
		cat, flags := ClassifyFile(c.dir, c.name)
		if cat != c.cat || flags != c.flags {
			t.Errorf("%s/%s -> (%v, %d), want (%v, %d)", c.dir, c.name, cat, flags, c.cat, c.flags)
		}
	}
}

func TestFence(t *testing.T) {
	base := filepath.Join(t.TempDir(), "MessageTemp")
	if err := os.MkdirAll(filepath.Join(base, "sess", "Video"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "sess", "Video", "a.mp4"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := Fence(base, "sess/Video/a.mp4"); err != nil || !IsWithin(base, got) {
		t.Fatalf("Fence valid: %q, %v", got, err)
	}
	for _, bad := range []string{"../x", "sess/../../x", "/etc/passwd", "", "."} {
		if _, err := Fence(base, bad); err == nil {
			t.Errorf("Fence(%q) accepted, want error", bad)
		}
	}

	// 符号链接：目录逃逸与文件链接都拒绝
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "x.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(base, "sess", "LinkedDir")); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckNoSymlink(base, "sess/LinkedDir/x.mp4"); err == nil {
		t.Error("symlink dir accepted")
	}
	if err := os.Symlink(filepath.Join(outside, "x.mp4"), filepath.Join(base, "sess", "Video", "link.mp4")); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckNoSymlink(base, "sess/Video/link.mp4"); err == nil {
		t.Error("symlink file accepted")
	}
	if _, err := CheckNoSymlink(base, "sess/Video/a.mp4"); err != nil {
		t.Fatalf("regular file rejected: %v", err)
	}
}
