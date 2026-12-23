package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Chmod 为指定服务 command 字段对应的可执行文件补上执行权限（names 为空则全部）。
// 部署产物（scp/解压出来的二进制）常缺执行位，systemd 启动时报 203/EXEC，
// 本命令一键补齐：只叠加执行位（mode|0o111，如 644 → 755），读写位保持不变，幂等可重复执行。
//
// 路径口径：
//   - 裸命令名（不含 /，如 python3/bash）由系统 PATH 解析，本就有执行权限，跳过不动系统文件；
//   - 绝对路径直接处理；
//   - 相对路径按 working_dir 解析（与 systemd 运行口径一致）；working_dir 缺失时报错，
//     不按执行时当前目录解释——同 std_output 拒绝相对路径的理由，避免 CWD 漂移改错文件。
//
// 纯文件系统操作，不经 systemctl、无需 root（改自己的文件即可；属主不符时报错提示 sudo）。
// 单个服务失败不中断其余服务，错误汇总返回（同 clean 的哲学）。
func (e *Engine) Chmod(names ...string) error {
	targets, err := e.resolve(names...)
	if err != nil {
		return err
	}
	var errs []error
	for _, n := range targets {
		if err := e.chmodService(n); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// chmodService 处理单个服务：解析 command 首 token → 定位文件 → 叠加执行位。
func (e *Engine) chmodService(name string) error {
	svc := e.cfg.Services[name]
	exe := commandExecutable(svc.Command)
	if exe == "" { // Load 已校验 command 非空，此处防御直接构造的 Config
		return fmt.Errorf("服务 %s 的 command 为空", name)
	}
	if !strings.Contains(exe, "/") {
		fmt.Fprintf(stdout, "服务 %s 的 command %q 是裸命令名，由系统 PATH 解析，无需提权，跳过\n", name, exe)
		return nil
	}
	path := exe
	if !filepath.IsAbs(path) {
		if svc.WorkingDir == "" {
			return fmt.Errorf("服务 %s 的 command %q 是相对路径且未配置 working_dir，无法定位文件（请补 working_dir 或改用绝对路径）", name, exe)
		}
		path = filepath.Join(svc.WorkingDir, path)
	}
	fi, err := os.Stat(path)
	if os.IsNotExist(err) {
		return fmt.Errorf("服务 %s 的可执行文件 %s 不存在", name, path)
	}
	if err != nil {
		return fmt.Errorf("读取 %s 的可执行文件 %s: %w", name, path, err)
	}
	if fi.IsDir() {
		return fmt.Errorf("服务 %s 的 command 指向目录而非可执行文件: %s", name, path)
	}
	old := fi.Mode().Perm()
	newMode := old | 0o111
	if newMode == old {
		fmt.Fprintf(stdout, "服务 %s 的 %s 已有执行权限（%04o），跳过\n", name, path, old)
		return nil
	}
	if err := os.Chmod(path, newMode); err != nil {
		return fmt.Errorf("为 %s 的可执行文件 %s 加执行权限: %w（文件属主非当前用户时可用 sudo 重试）", name, path, err)
	}
	fmt.Fprintf(stdout, "已为 %s 的 %s 加执行权限（%04o → %04o）\n", name, path, old, newMode)
	return nil
}

// commandExecutable 提取 command 的首 token（可执行文件部分）。
// 首字符为引号时取到配对引号（覆盖带空格路径的 ExecStart 写法，如 `"/opt/my app/bin" --flag`）；
// 否则取第一个空白分隔 token。引号未配对时返回引号后全部内容（宁可定位失败报错，不静默截断）。
func commandExecutable(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	if q := command[0]; q == '"' || q == '\'' {
		rest := command[1:]
		if i := strings.IndexByte(rest, q); i >= 0 {
			return rest[:i]
		}
		return rest
	}
	if i := strings.IndexAny(command, " \t"); i >= 0 {
		return command[:i]
	}
	return command
}
