package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitWritesTemplate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "hr-compose.yml")
	if err := Init(p); err != nil {
		t.Fatalf("Init: %v", err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	content := string(b)
	for _, want := range []string{
		"version:", "name:", "services:", "api:", "web:", "command", "depends_on:", "示例",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("模板缺少 %q\n%s", want, content)
		}
	}
	// 生成的模板必须能通过 Load 校验：api / web 两个服务，web 依赖 api
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("生成的模板应能通过 Load 校验: %v", err)
	}
	if len(cfg.Services) != 2 {
		t.Errorf("模板应有 2 个服务，实际 %d", len(cfg.Services))
	}
	if _, ok := cfg.Services["api"]; !ok {
		t.Error("模板缺少 api 服务")
	}
	web := cfg.Services["web"]
	if web == nil || len(web.DependsOn) != 1 || web.DependsOn[0] != "api" {
		t.Errorf("web 服务应依赖 api，实际 DependsOn=%v", web.DependsOn)
	}
}

func TestInitRefusesOverwrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "hr-compose.yml")
	if err := os.WriteFile(p, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Init(p); err == nil {
		t.Fatal("文件已存在时应拒绝覆盖")
	}
	if b, _ := os.ReadFile(p); string(b) != "existing" {
		t.Error("已存在的文件不应被改写")
	}
}

func TestInitFromDirScansServices(t *testing.T) {
	services := filepath.Join(t.TempDir(), "services")
	// api：放一个同名可执行文件，应被探测到
	apiDir := filepath.Join(services, "api")
	if err := os.MkdirAll(apiDir, 0o755); err != nil {
		t.Fatal(err)
	}
	apiBin := filepath.Join(apiDir, "api")
	if err := os.WriteFile(apiBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// web：空目录，应回退占位 ./web
	webDir := filepath.Join(services, "web")
	if err := os.MkdirAll(webDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// 隐藏目录与普通文件都不应成为服务
	if err := os.MkdirAll(filepath.Join(services, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(services, "readme.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "hr-compose.yml")
	if err := InitFromDir(services, out); err != nil {
		t.Fatalf("InitFromDir: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	content := string(b)
	for _, want := range []string{
		"version:", "name:", "services:",
		"api:", "web:",
		"command: " + apiBin, // 探测到同名可执行文件
		"working_dir: " + apiDir,
		"command: ./web", // 空目录回退占位
		"TODO",           // 占位带提示
		"字段说明",           // 保留字段说明注释
	} {
		if !strings.Contains(content, want) {
			t.Errorf("扫描生成应含 %q\n%s", want, content)
		}
	}
	if strings.Contains(content, ".git") || strings.Contains(content, "readme.txt") {
		t.Errorf("隐藏目录/普通文件不应成为服务\n%s", content)
	}
	if strings.Contains(content, "缺执行位") {
		t.Errorf("已带执行位的启动文件不应生成 chmod 提示注释\n%s", content)
	}
	// 生成的 yml 必须能通过 Load 校验
	cfg, err := Load(out)
	if err != nil {
		t.Fatalf("扫描生成应能通过 Load 校验: %v", err)
	}
	if len(cfg.Services) != 2 {
		t.Errorf("应有 2 个服务，实际 %d", len(cfg.Services))
	}
	if _, ok := cfg.Services["api"]; !ok {
		t.Error("缺少 api 服务")
	}
	if got := cfg.Services["web"].Command; got != "./web" {
		t.Errorf("web 的 command 应为占位 ./web，实际 %q", got)
	}
}

func TestInitFromDirRefusesOverwrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "hr-compose.yml")
	if err := os.WriteFile(p, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := InitFromDir(t.TempDir(), p); err == nil {
		t.Fatal("文件已存在时应拒绝覆盖")
	}
}

func TestInitFromDirEmptyDir(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := InitFromDir(empty, filepath.Join(t.TempDir(), "hr-compose.yml")); err == nil {
		t.Fatal("无服务子目录时应报错，避免生成必然不合法的空 services")
	}
}

func TestInitFromDirNameCollision(t *testing.T) {
	services := filepath.Join(t.TempDir(), "services")
	// "my-app" 与 "My App" sanitize 后同名 my-app
	for _, name := range []string{"my-app", "My App"} {
		if err := os.MkdirAll(filepath.Join(services, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := InitFromDir(services, filepath.Join(t.TempDir(), "hr-compose.yml")); err == nil {
		t.Fatal("sanitize 后同名时应报错，不能静默覆盖其中一个")
	}
}

// writeTemplateFile 造一个指定权限的文件（显式 chmod，避开 umask 对 WriteFile 的影响）。
func writeTemplateFile(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("bin\n"), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// 刚部署的 644 同名二进制：不要求执行位也应探测命中（权限缺口交给 chmod），
// 生成绝对路径 command 与缺执行位提示注释，而非误导性的 TODO 占位。
func TestInitFromDirDetectsNonExecutableSameName(t *testing.T) {
	services := filepath.Join(t.TempDir(), "services")
	apiBin := filepath.Join(services, "api", "api")
	writeTemplateFile(t, apiBin, 0o644)

	out := filepath.Join(t.TempDir(), "hr-compose.yml")
	if err := InitFromDir(services, out); err != nil {
		t.Fatalf("InitFromDir: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	content := string(b)
	for _, want := range []string{
		"command: " + apiBin,
		"# 提示：启动文件缺执行位，先执行 hr-compose chmod 再 up",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("扫描生成应含 %q\n%s", want, content)
		}
	}
	if strings.Contains(content, "TODO") || strings.Contains(content, "command: ./api") {
		t.Errorf("644 同名文件不应回退占位\n%s", content)
	}
	if _, err := Load(out); err != nil {
		t.Fatalf("扫描生成应能通过 Load 校验: %v", err)
	}
}

// 644 的 bin/<同名> 同样不要求执行位即命中。
func TestInitFromDirDetectsNonExecutableBinName(t *testing.T) {
	services := filepath.Join(t.TempDir(), "services")
	webBin := filepath.Join(services, "web", "bin", "web")
	writeTemplateFile(t, webBin, 0o644)

	out := filepath.Join(t.TempDir(), "hr-compose.yml")
	if err := InitFromDir(services, out); err != nil {
		t.Fatalf("InitFromDir: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	content := string(b)
	if !strings.Contains(content, "command: "+webBin) {
		t.Errorf("应探测到 bin/<同名> 文件\n%s", content)
	}
	if !strings.Contains(content, "缺执行位") {
		t.Errorf("缺执行位应生成提示注释\n%s", content)
	}
}

// 探测 3 不放宽：目录里只有异名 644 文件（无名字佐证，可能是数据/配置文件）
// 仍回退占位 + TODO，不猜。
func TestInitFromDirUniqueNonExecutableStillPlaceholder(t *testing.T) {
	services := filepath.Join(t.TempDir(), "services")
	writeTemplateFile(t, filepath.Join(services, "api", "server"), 0o644)

	out := filepath.Join(t.TempDir(), "hr-compose.yml")
	if err := InitFromDir(services, out); err != nil {
		t.Fatalf("InitFromDir: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	content := string(b)
	if !strings.Contains(content, "command: ./api") || !strings.Contains(content, "TODO") {
		t.Errorf("异名 644 文件不应被探测，应回退占位 + TODO\n%s", content)
	}
	if strings.Contains(content, "缺执行位") {
		t.Errorf("占位服务不应生成 chmod 提示注释\n%s", content)
	}
}

// 混合大小写目录（.NET 发布常见）：探测须用原始目录名 AppTest 找 AppTest 文件，
// 而不是 sanitize 后的小写服务名 apptest（Linux 大小写敏感，找小写必然落空）。
// 服务名仍为 sanitize 后的 apptest（unit 文件名字符集约束）。
func TestInitFromDirMixedCaseDirDetectsOriginalName(t *testing.T) {
	for _, mode := range []os.FileMode{0o755, 0o644} {
		services := filepath.Join(t.TempDir(), "services")
		bin := filepath.Join(services, "AppTest", "AppTest")
		writeTemplateFile(t, bin, mode)

		out := filepath.Join(t.TempDir(), "hr-compose.yml")
		if err := InitFromDir(services, out); err != nil {
			t.Fatalf("InitFromDir: %v", err)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		content := string(b)
		if !strings.Contains(content, "apptest:") || !strings.Contains(content, "command: "+bin) {
			t.Errorf("mode %04o：服务名应为 apptest 且探测到原始大小写文件\n%s", mode, content)
		}
		if strings.Contains(content, "TODO") {
			t.Errorf("mode %04o：不应回退占位\n%s", mode, content)
		}
		if hasHint := strings.Contains(content, "缺执行位"); hasHint != (mode == 0o644) {
			t.Errorf("mode %04o：缺执行位提示应为 %v\n%s", mode, mode == 0o644, content)
		}
		cfg, err := Load(out)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if _, ok := cfg.Services["apptest"]; !ok {
			t.Errorf("服务名应为 sanitize 后的 apptest，实际 %v", cfg.Services)
		}
	}
}

// 次选探测：目录 MyApp 里程序叫小写 myapp，原始目录名未命中后按 sanitize 服务名命中。
func TestInitFromDirFallsBackToSanitizedName(t *testing.T) {
	services := filepath.Join(t.TempDir(), "services")
	bin := filepath.Join(services, "MyApp", "myapp")
	writeTemplateFile(t, bin, 0o755)

	out := filepath.Join(t.TempDir(), "hr-compose.yml")
	if err := InitFromDir(services, out); err != nil {
		t.Fatalf("InitFromDir: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if content := string(b); !strings.Contains(content, "command: "+bin) {
		t.Errorf("次选探测应命中小写程序名\n%s", content)
	}
}

// 模拟 .NET 自包含发布目录：同名程序 + 多个带执行位的 dll/so。
// 探测 1 按原始目录名命中，不受探测 3"唯一可执行文件不唯一"影响。
func TestInitFromDirDotNetPublishLayout(t *testing.T) {
	services := filepath.Join(t.TempDir(), "services")
	dir := filepath.Join(services, "AppTest")
	bin := filepath.Join(dir, "AppTest")
	writeTemplateFile(t, bin, 0o755)
	for _, lib := range []string{"app3.dll", "libcoreclr.so", "System.Runtime.dll"} {
		writeTemplateFile(t, filepath.Join(dir, lib), 0o755)
	}

	out := filepath.Join(t.TempDir(), "hr-compose.yml")
	if err := InitFromDir(services, out); err != nil {
		t.Fatalf("InitFromDir: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	content := string(b)
	if !strings.Contains(content, "command: "+bin) {
		t.Errorf("应探测到同名程序而非受多执行位文件干扰\n%s", content)
	}
	if strings.Contains(content, "TODO") || strings.Contains(content, "缺执行位") {
		t.Errorf("0755 同名程序不应有占位或缺执行位提示\n%s", content)
	}
}
