package wx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func mk4xAccount(t *testing.T, base, account string) string {
	t.Helper()
	dir := filepath.Join(base, "xwechat_files", account)
	if err := os.MkdirAll(filepath.Join(dir, "db_storage", "message"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestExtractConfigPathsAll(t *testing.T) {
	plain := "MyDocument:\r\nD:\\WeChatData\r\nF:\\Program Files\\Tencent\\Weixin\r\n"
	got := extractConfigPaths(plain)
	want := []string{`D:\WeChatData`, `F:\Program Files\Tencent\Weixin`}
	if len(got) != len(want) {
		t.Fatalf("plain paths = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("plain paths = %#v, want %#v", got, want)
		}
	}

	jsonCfg := `{"dataDir":"E:\\Data\\xwechat_files","nested":{"fileSavePath":"F:\\Other Data"}}`
	got = extractConfigPaths(jsonCfg)
	want = []string{`E:\Data\xwechat_files`, `F:\Other Data`}
	if len(got) != len(want) {
		t.Fatalf("json paths = %#v, want %#v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("json paths = %#v, want %#v", got, want)
		}
	}

	// 环境变量形式的路径
	if got := extractConfigPaths("%USERPROFILE%\\xwechat_files"); len(got) != 1 || got[0] != `%USERPROFILE%\xwechat_files` {
		t.Fatalf("env path = %#v", got)
	}

	// BOM + UTF-16LE 配置
	utf16Content := []byte{0xFF, 0xFE}
	for _, r := range "D:\\UnicodeData" {
		utf16Content = append(utf16Content, byte(r), byte(r>>8))
	}
	if text := decodeConfigText(utf16Content); !strings.Contains(text, `D:\UnicodeData`) {
		t.Fatalf("utf16 decode = %q", text)
	}
}

func TestExpandPercentEnv(t *testing.T) {
	env := map[string]string{"USERPROFILE": `C:\Users\tester`, "APPDATA": `C:\Users\tester\AppData\Roaming`}
	getenv := func(k string) string { return env[k] }
	if got := expandPercentEnv(`%USERPROFILE%\xwechat_files`, getenv); got != `C:\Users\tester\xwechat_files` {
		t.Fatalf("expand = %q", got)
	}
	if got := expandPercentEnv(`%MISSING%\data`, getenv); got != `%MISSING%\data` {
		t.Fatalf("missing expand = %q", got)
	}
}

func TestCandidate4xParents(t *testing.T) {
	root := t.TempDir()
	x := filepath.Join(root, "xwechat_files")
	parents := candidate4xParents([]string{root, x}, func(string) string { return "" })
	set := map[string]bool{}
	for _, p := range parents {
		set[p] = true
	}
	if !set[filepath.Join(root, "xwechat_files")] || !set[root] {
		t.Fatalf("parents missing root/xwechat_files: %#v", parents)
	}
	if set[filepath.Join(x, "xwechat_files")] {
		t.Fatalf("duplicated xwechat_files suffix in %#v", parents)
	}
}

func TestCollectAll4xScansEverySource(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	documents := filepath.Join(root, "onedrive", "Documents")
	customBase1 := filepath.Join(root, "custom1")
	customBase2 := filepath.Join(root, "custom2")
	regBase := filepath.Join(root, "regbase")

	wantDirs := []string{
		mk4xAccount(t, home, "wxid_home"),
		mk4xAccount(t, filepath.Join(home, "Documents"), "wxid_doc"),
		mk4xAccount(t, documents, "wxid_known_docs"),
		mk4xAccount(t, customBase1, "wxid_custom1"),
		mk4xAccount(t, customBase2, "wxid_custom2"),
		mk4xAccount(t, regBase, "wxid_registry"),
	}

	// 配置文件目录中放多个文件，每个文件各自指向不同的自定义目录；不能只读第一个或找到就停。
	cfgDir := filepath.Join(root, "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "a.ini"), []byte("MyDocument:\n"+customBase1+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	jsonVal, err := json.Marshal(customBase2)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "b.json"), []byte(`{"dataDir":`+string(jsonVal)+`}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cfgDir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	roots, err := collectAll4x(discoverySpec{
		home:       home,
		documents:  documents,
		configDirs: []string{cfgDir, filepath.Join(root, "missing-config-dir")},
		extraBases: []string{regBase, customBase1, filepath.Join(root, "missing-data-dir")},
		getenv:     func(string) string { return "" },
	})
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]bool{}
	for _, r := range roots {
		if r.Layout != Layout4x {
			t.Fatalf("layout = %v, want 4x", r.Layout)
		}
		got[filepath.Clean(r.AccountDir)] = true
	}
	for _, want := range wantDirs {
		if !got[filepath.Clean(want)] {
			t.Errorf("missing account %q; got %#v", want, got)
		}
	}
	if len(roots) != len(wantDirs) {
		t.Fatalf("accounts = %d (%#v), want %d unique", len(roots), got, len(wantDirs))
	}
}

func TestCollectAll4xDirectAccountParent(t *testing.T) {
	root := t.TempDir()
	// 兼容配置直接指向账号父目录，而不是 xwechat_files。
	direct := filepath.Join(root, "direct")
	acct := filepath.Join(direct, "wxid_direct")
	if err := os.MkdirAll(filepath.Join(acct, "db_storage"), 0o755); err != nil {
		t.Fatal(err)
	}
	roots, err := collectAll4x(discoverySpec{extraBases: []string{direct}, getenv: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != 1 || roots[0].AccountDir != acct {
		t.Fatalf("roots = %+v, want %q", roots, acct)
	}
}

func TestUTF16DecodeHelper(t *testing.T) {
	u := utf16.Encode([]rune("hello 微信"))
	raw := make([]byte, 0, len(u)*2)
	for _, v := range u {
		raw = append(raw, byte(v), byte(v>>8))
	}
	if got := decodeUTF16(raw, true); got != "hello 微信" {
		t.Fatalf("decodeUTF16 = %q", got)
	}
}
