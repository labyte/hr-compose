package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runYml 以 --file 指定路径真实执行 yml 子命令，返回捕获的输出。
func runYml(t *testing.T, path string) (string, error) {
	t.Helper()
	buf := &bytes.Buffer{}
	rootCmd.SetOut(buf)
	t.Cleanup(func() { rootCmd.SetOut(nil) })
	oldArgs := os.Args
	t.Cleanup(func() { os.Args = oldArgs })
	os.Args = []string{"hr-compose", "yml", "--file", path}
	err := Execute("test")
	return buf.String(), err
}

// 先输出路径标注行，再原样显示文件内容。
func TestYmlShowsPathThenContent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "hr-compose.yml")
	content := "name: demo\nservices:\n  api:\n    command: /x/api\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runYml(t, p)
	if err != nil {
		t.Fatalf("Execute(yml): %v", err)
	}
	header := "# ===== 编排文件: " + p + " ====="
	if !strings.Contains(out, header) {
		t.Errorf("输出应含路径标注行 %q\n%s", header, out)
	}
	if !strings.Contains(out, content) {
		t.Errorf("输出应含文件原文\n%s", out)
	}
	if strings.Index(out, header) > strings.Index(out, "name: demo") {
		t.Errorf("路径行应在内容之前\n%s", out)
	}
}

// 不做 Load 校验：非法 yml（未知字段）同样原样显示，不报错——查看原文正是排查手段。
func TestYmlShowsInvalidFileWithoutValidation(t *testing.T) {
	p := filepath.Join(t.TempDir(), "hr-compose.yml")
	content := "name: demo\nbogus_field: 1\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runYml(t, p)
	if err != nil {
		t.Fatalf("非法 yml 也应能显示原文，Execute(yml): %v", err)
	}
	if !strings.Contains(out, "bogus_field: 1") {
		t.Errorf("输出应含原文\n%s", out)
	}
}

// --file 指向不存在的文件时报错并带路径（显式指定不回退）。
func TestYmlMissingFileErrors(t *testing.T) {
	p := filepath.Join(t.TempDir(), "absent.yml")
	_, err := runYml(t, p)
	if err == nil || !strings.Contains(err.Error(), p) {
		t.Fatalf("应报带路径的读取错误，got %v", err)
	}
}
