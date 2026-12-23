package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hr.compose/internal/config"
)

// chmodBuf 把 stdout 换成缓冲区并在测试结束时还原，返回缓冲区供断言输出。
func chmodBuf(t *testing.T) *bytes.Buffer {
	t.Helper()
	oldOut := stdout
	buf := &bytes.Buffer{}
	stdout = buf
	t.Cleanup(func() { stdout = oldOut })
	return buf
}

// writeExec 在 dir 下造一个指定权限的文件，返回完整路径。
func writeExec(t *testing.T, dir, name string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\ntrue\n"), mode); err != nil {
		t.Fatal(err)
	}
	// WriteFile 受 umask 影响，显式 chmod 保证起点权限确定
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func fileMode(t *testing.T, path string) os.FileMode {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode().Perm()
}

// 0644 的文件加执行位后变 0755，读写位保持不变。
func TestChmodAddsExecuteBits(t *testing.T) {
	buf := chmodBuf(t)
	p := writeExec(t, t.TempDir(), "api", 0o644)
	cfg := &config.Config{Services: map[string]*config.Service{
		"api": {Command: p + " --port 8080"},
	}}
	if err := New(cfg, &fakeSys{}).Chmod(); err != nil {
		t.Fatal(err)
	}
	if got := fileMode(t, p); got != 0o755 {
		t.Errorf("权限应为 0755，got %04o", got)
	}
	if !strings.Contains(buf.String(), "0644 → 0755") {
		t.Errorf("输出应含旧新权限，got %q", buf.String())
	}
}

// 已有全部执行位时幂等跳过，不再 chmod。
func TestChmodIdempotentWhenAlreadyExecutable(t *testing.T) {
	buf := chmodBuf(t)
	p := writeExec(t, t.TempDir(), "api", 0o755)
	cfg := &config.Config{Services: map[string]*config.Service{
		"api": {Command: p},
	}}
	if err := New(cfg, &fakeSys{}).Chmod(); err != nil {
		t.Fatal(err)
	}
	if got := fileMode(t, p); got != 0o755 {
		t.Errorf("权限不应变化，got %04o", got)
	}
	if !strings.Contains(buf.String(), "已有执行权限") {
		t.Errorf("输出应含跳过提示，got %q", buf.String())
	}
}

// 只叠加执行位：0600 → 0711，不给组/其他用户加读写。
func TestChmodPreservesReadWriteBits(t *testing.T) {
	chmodBuf(t)
	p := writeExec(t, t.TempDir(), "api", 0o600)
	cfg := &config.Config{Services: map[string]*config.Service{
		"api": {Command: p},
	}}
	if err := New(cfg, &fakeSys{}).Chmod(); err != nil {
		t.Fatal(err)
	}
	if got := fileMode(t, p); got != 0o711 {
		t.Errorf("权限应为 0711，got %04o", got)
	}
}

// 相对路径按 working_dir 解析（与 systemd 运行口径一致）。
func TestChmodRelativeResolvesAgainstWorkingDir(t *testing.T) {
	chmodBuf(t)
	dir := t.TempDir()
	p := writeExec(t, dir, "api", 0o644)
	cfg := &config.Config{Services: map[string]*config.Service{
		"api": {Command: "./api", WorkingDir: dir},
	}}
	if err := New(cfg, &fakeSys{}).Chmod(); err != nil {
		t.Fatal(err)
	}
	if got := fileMode(t, p); got != 0o755 {
		t.Errorf("权限应为 0755，got %04o", got)
	}
}

// 相对路径且缺 working_dir 时报错，不按执行时当前目录解释（避免 CWD 漂移改错文件）。
func TestChmodRelativeWithoutWorkingDirErrors(t *testing.T) {
	chmodBuf(t)
	cfg := &config.Config{Services: map[string]*config.Service{
		"api": {Command: "./api"},
	}}
	err := New(cfg, &fakeSys{}).Chmod()
	if err == nil || !strings.Contains(err.Error(), "working_dir") {
		t.Fatalf("应报缺 working_dir 的错误，got %v", err)
	}
}

// 裸命令名（python3/bash 等）由系统 PATH 解析，跳过不报错、不动系统文件。
func TestChmodBareCommandSkipped(t *testing.T) {
	buf := chmodBuf(t)
	cfg := &config.Config{Services: map[string]*config.Service{
		"api": {Command: "python3 app.py"},
	}}
	fake := &fakeSys{}
	if err := New(cfg, fake).Chmod(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "裸命令名") {
		t.Errorf("输出应含跳过提示，got %q", buf.String())
	}
	if len(fake.actions) != 0 {
		t.Errorf("不应有任何 systemctl 调用，got %v", fake.actions)
	}
}

// 文件不存在时报错定位到服务与路径，且不中断其余服务（错误汇总，同 clean）。
func TestChmodMissingFileAggregatesAndContinues(t *testing.T) {
	buf := chmodBuf(t)
	dir := t.TempDir()
	good := writeExec(t, dir, "web", 0o644)
	cfg := &config.Config{Services: map[string]*config.Service{
		"api": {Command: filepath.Join(dir, "missing")},
		"web": {Command: good},
	}}
	err := New(cfg, &fakeSys{}).Chmod()
	if err == nil || !strings.Contains(err.Error(), "不存在") || !strings.Contains(err.Error(), "api") {
		t.Fatalf("应报 api 文件不存在，got %v", err)
	}
	if got := fileMode(t, good); got != 0o755 {
		t.Errorf("其余服务应照常处理，web 权限应为 0755，got %04o", got)
	}
	if !strings.Contains(buf.String(), "web") {
		t.Errorf("输出应含 web 的成功信息，got %q", buf.String())
	}
}

// command 指向目录时报错而非给目录加执行位。
func TestChmodDirectoryErrors(t *testing.T) {
	chmodBuf(t)
	dir := t.TempDir()
	cfg := &config.Config{Services: map[string]*config.Service{
		"api": {Command: dir},
	}}
	err := New(cfg, &fakeSys{}).Chmod()
	if err == nil || !strings.Contains(err.Error(), "目录") {
		t.Fatalf("应报指向目录的错误，got %v", err)
	}
}

// 指定子集只处理指定服务；未定义的名字报错（复用 resolve 的既有语义）。
func TestChmodSubsetAndUnknownName(t *testing.T) {
	chmodBuf(t)
	dir := t.TempDir()
	api := writeExec(t, dir, "api", 0o644)
	web := writeExec(t, dir, "web", 0o644)
	cfg := &config.Config{Services: map[string]*config.Service{
		"api": {Command: api},
		"web": {Command: web},
	}}
	e := New(cfg, &fakeSys{})
	if err := e.Chmod("api"); err != nil {
		t.Fatal(err)
	}
	if got := fileMode(t, api); got != 0o755 {
		t.Errorf("api 应为 0755，got %04o", got)
	}
	if got := fileMode(t, web); got != 0o644 {
		t.Errorf("子集外的 web 不应被动到，got %04o", got)
	}
	if err := e.Chmod("nope"); err == nil || !strings.Contains(err.Error(), "未在编排文件中定义") {
		t.Fatalf("未定义名字应报错，got %v", err)
	}
}

// 首 token 提取：普通命令行、带引号的空格路径（单双引号）、纯路径、空串。
func TestCommandExecutable(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"/opt/app/bin/api --port 8080", "/opt/app/bin/api"},
		{"./api\t-c conf.yml", "./api"},
		{"python3 app.py", "python3"},
		{`"/opt/my app/bin/api" --flag`, "/opt/my app/bin/api"},
		{`'/opt/my app/bin/api' --flag`, "/opt/my app/bin/api"},
		{"/opt/app/bin/api", "/opt/app/bin/api"},
		{"  /opt/app/bin/api --x ", "/opt/app/bin/api"},
		{"", ""},
	}
	for _, c := range cases {
		if got := commandExecutable(c.in); got != c.want {
			t.Errorf("commandExecutable(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// 带引号的空格路径端到端：提取 → 定位 → 加执行位。
func TestChmodQuotedPathWithSpace(t *testing.T) {
	chmodBuf(t)
	dir := filepath.Join(t.TempDir(), "my app")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := writeExec(t, dir, "api", 0o644)
	cfg := &config.Config{Services: map[string]*config.Service{
		"api": {Command: `"` + p + `" --flag`},
	}}
	if err := New(cfg, &fakeSys{}).Chmod(); err != nil {
		t.Fatal(err)
	}
	if got := fileMode(t, p); got != 0o755 {
		t.Errorf("权限应为 0755，got %04o", got)
	}
}

// 端到端链路：init 扫描 644 部署产物生成 yml（同名与 bin/<同名> 均不要求执行位）→
// Load → Chmod 补执行位，init → chmod → up 流程对刚部署的文件走得通。
func TestChmodInitFromDirPipeline(t *testing.T) {
	chmodBuf(t)
	base := t.TempDir()
	services := filepath.Join(base, "services")
	apiBin := filepath.Join(services, "api", "api")
	webBin := filepath.Join(services, "web", "bin", "web")
	for _, p := range []string{apiBin, webBin} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("bin\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	yml := filepath.Join(base, "hr-compose.yml")
	if err := config.InitFromDir(services, yml); err != nil {
		t.Fatalf("InitFromDir: %v", err)
	}
	cfg, err := config.Load(yml)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := New(cfg, &fakeSys{}).Chmod(); err != nil {
		t.Fatalf("Chmod: %v", err)
	}
	for _, p := range []string{apiBin, webBin} {
		if got := fileMode(t, p); got != 0o755 {
			t.Errorf("%s 权限应为 0755，got %04o", p, got)
		}
	}
}
