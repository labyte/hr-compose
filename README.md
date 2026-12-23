# hr-compose

> 当前版本：**v1.0.0-beta1**

> 对标 docker-compose 的本地服务编排工具（CLI）：读一份 `hr-compose.yml`，基于 systemd 在 Linux 裸机上管理多个业务服务的启停与编排。

```bash
hr-compose up / down / restart / ps / logs / config
```

- **复用 systemd**：进程监控、自启、重启、日志全部交给 systemd，工具本身是单一二进制、无外部依赖
- **裸机优先**：生成 systemd unit 文件，无容器
- **yml 即事实来源**：只管理所读取 `hr-compose.yml` 中定义的服务（当前目录优先，缺失时回退用户主目录，同一份配置在任意目录可用）

---

## 安装

### 在线安装（推荐）

需要 `curl`，默认安装到 `/usr/local/bin`：

```bash
curl -fsSL https://github.com/labyte/hr-compose/releases/latest/download/install.sh | sh
```

常用变体：

```bash
# 安装指定版本
HR_COMPOSE_VERSION=v1.0.0 curl -fsSL https://github.com/labyte/hr-compose/releases/latest/download/install.sh | sh

# 安装到其他目录（无需 root）
HR_COMPOSE_INSTALL_DIR=$HOME/.local/bin curl -fsSL https://github.com/labyte/hr-compose/releases/latest/download/install.sh | sh
```

> 脚本会从 GitHub Releases 下载对应平台（linux / darwin × amd64 / arm64）的发行包，并用官方 `checksums.txt` 校验 SHA256 后再安装。

### 从源码构建

```bash
make build        # 产物在 bin/hr-compose
sudo make install # 装到 /usr/local/bin（默认 PREFIX=/usr/local），装完打印版本号
make cross        # 交叉编译 linux/amd64 + linux/arm64 + darwin/arm64
```

> 顺序固定为**先 `make build`、再 `sudo make install`**：`install` 只拷贝不重新编译，因为 sudo 会按 `secure_path` 重置 PATH（通常找不到 `go`），而以 root 编译还会往你的 module cache 里写 root 属主文件，害后续非 root 构建报权限错。未先构建时 `make install` 会直接报"未找到 bin/hr-compose"。

> 想被 `sudo hr-compose up` 找到，就**必须装在 `/usr/local/bin` 这类系统目录**：sudo 的 `secure_path` 不含 `$GOPATH/bin` 和 `$HOME/.local/bin`，装在那里只有普通 shell 能用。装到用户目录（免 sudo，代价是 sudo 下不可用）：`make install PREFIX=$HOME/.local`；打包用的暂存目录可叠加 `DESTDIR`。

### 离线安装（下载发行包）

无法用在线脚本（无外网 / 受限环境）时，把发行包直接拷到目标服务器安装。

先在任意有网的机器上下载对应平台的压缩包与校验文件（版本号换成实际 tag，如 `v1.0.0`）：

```bash
# x86_64 服务器选 amd64，ARM64 服务器选 arm64
ASSET=hr-compose_1.0.0_linux_amd64.tar.gz
curl -fsSLO https://github.com/labyte/hr-compose/releases/download/v1.0.0/$ASSET
curl -fsSLO https://github.com/labyte/hr-compose/releases/download/v1.0.0/checksums.txt
```

把这两个文件拷到目标服务器（U 盘 / `scp` / 内网盘），在服务器上校验并安装：

```bash
cd /tmp
grep "$ASSET" checksums.txt | sha256sum -c -   # 校验 SHA256，输出 OK 即通过
tar -xzf "$ASSET"
sudo install -m 0755 hr-compose /usr/local/bin/
hr-compose --help
```

> 平台对应：`uname -m` 输出 `x86_64` → `amd64`，`aarch64` / `arm64` → `arm64`；macOS 本地用 `hr-compose_1.0.0_darwin_arm64.tar.gz`。也可在 [Releases 页面](https://github.com/labyte/hr-compose/releases) 直接下载对应平台压缩包。

> 完整离线流程（含校验、安装、使用、更新卸载）见 [offline-install.md](offline-install.md)。

### 更新

重新执行在线安装命令即可升级到最新版（脚本会下载最新发行包并覆盖旧二进制）：

```bash
curl -fsSL https://github.com/labyte/hr-compose/releases/latest/download/install.sh | sh
```

- **指定版本更新**：`HR_COMPOSE_VERSION=v1.0.0 curl -fsSL ... | sh`
- **离线更新**：按上面离线安装的方式，重新下载新版本 tarball 覆盖旧二进制即可
- 更新工具**不会**改动已有的 systemd unit 和运行中的服务；若新版生成的 unit 内容有变，重新执行一次 `sudo hr-compose up`（幂等）即可让配置生效

### 卸载

```bash
sudo hr-compose down          # 1. 停止并清理所有托管服务（只删带托管标记的 unit）
sudo rm /usr/local/bin/hr-compose   # 2. 删除二进制（若装了自定义目录，删对应文件）
```

> `hr-compose down` 只删除由 hr-compose 生成（带 `# MANAGED BY hr-compose` 标记）的 unit 文件，不会误删同名系统服务。若服务名与系统已有 unit 重名，`down` 会拒绝删除并报错。

---

## 快速开始

在项目目录写一份 `hr-compose.yml`（也可以先 `hr-compose init` 生成模板再编辑）：

```yaml
name: myapp                     # 项目名（必填）：unit 文件名前缀 <name>-<service>.service，需全局唯一
services:
  redis:
    command: /opt/redis/redis-server /opt/redis/redis.conf
    user: appuser
    restart: always
    std_output: null                   # 丢弃 stdout/stderr（裸写 null 即可），redis 自己写日志
    log_file: /var/log/redis/redis.log
  api:
    command: /opt/myapp/api            # 必须前台运行，不要 daemon
    working_dir: /opt/myapp
    user: appuser
    environment:
      - "DB_ADDR=127.0.0.1:3306"
    # std_output 未配置，默认 null（丢弃输出，日志由业务程序自管）；要 journald 需显式 std_output: journal
    depends_on:                        # 启动顺序：先 redis 后 api
      - redis
```

然后（操作 `/etc/systemd/system`，`up`/`down` 需要 root）：

```bash
sudo hr-compose up          # 生成 unit、enable + start；依赖者先启动，无依赖关系按 yml 声明顺序
hr-compose ps               # 查看服务状态
hr-compose logs api         # 查看日志（api 未配 std_output，默认 null → 提示 tail 业务日志）
hr-compose logs redis       # 提示 tail 查看 redis 自己的日志文件
sudo hr-compose restart api # 重启某个服务
sudo hr-compose down        # 停止并清理（删除 unit 文件）
```

> **想在任意目录直接执行命令**：把配置放在登录目录——`cd ~ && hr-compose init` 生成 `~/hr-compose.yml`（`init` 不需要 sudo）。之后当前目录没有 `hr-compose.yml` 且未用 `--file` 指定时，各命令自动回退读主目录这一份；当前目录有则以当前目录的优先。详见[编排文件参考](#编排文件参考)。

---

## 命令参考

| 命令 | 说明 | 示例 |
| --- | --- | --- |
| `init [services-dir]` | 生成默认 `hr-compose.yml` 模板（已存在则不覆盖）；只写在当前目录或 `--file` 指定的路径，不会自动写主目录。指定目录时扫描其直接子文件夹，每个子文件夹生成一个服务的初始配置（`command` + `working_dir`，不含依赖）；同名文件 / `bin/<同名>` 不要求执行位即探测为启动命令（刚部署的 644 产物也认，缺执行位时加提示注释，先 `chmod` 再 `up`），推荐流程 `hr-compose init services && hr-compose chmod && sudo hr-compose up` | `hr-compose init` / `cd ~ && hr-compose init` / `hr-compose init services` |
| `up [name...]` | 生成 unit 并启动服务：指定名字时自动带上其 `depends_on` 依赖（递归），不指定则全部；依赖者先启动，无依赖关系按 yml 声明顺序；重复执行幂等，unit 内容变化且服务在运行中时自动改为 restart；完成后复核启动结果并展示各服务状态，没起来的服务逐条报原因并以非 0 退出 | `sudo hr-compose up web` |
| `start [name...]` | 启动已安装的服务（不重生成 unit），不指定则全部；需先 `up` 过。systemctl 返回 0 只代表任务受理，故收尾会复核进程是否真的起来了：复核通过才打印 OK，未起来的逐条报原因并以非 0 退出 | `sudo hr-compose start api web` |
| `stop [name...]` | 停止服务（保留 unit 与 enable，不删除），不指定则全部 | `sudo hr-compose stop api` |
| `down [name...]` | 停止并清理指定服务，删除 unit 文件；只清理指定的、不连带其依赖，目标含 journal 日志服务时清空系统 journal | `sudo hr-compose down web` |
| `clean [name...]` | 清除服务日志（journal 清空 / file 截断），不指定则全部；清 journal 清的是**整个系统 journal**，交互环境提示确认、非交互（脚本/CI）须 `--yes`/`-y` 否则跳过；运行中服务的 `file:` 日志截断后警告重启一次（fd 偏移不随截断归零会留空孔） | `sudo hr-compose clean api` |
| `restart [name...]` | 重启指定服务，不指定则全部；与 `start` 同样在收尾复核进程是否真的起来了，未起来的逐条报原因并以非 0 退出 | `sudo hr-compose restart api web` |
| `enable [name...]` | 设置服务开机启动（仅 enable，不启停），不指定则全部 | `sudo hr-compose enable api` |
| `disable [name...]` | 取消服务开机启动（仅 disable，不删 unit），不指定则全部 | `sudo hr-compose disable api` |
| `ps [-w]` | 带边框列出服务状态表（STATUS 合并状态 / ENABLED 开机启动 / PID / MEMORY 用量与上限 / UPTIME 运行时长），内存按匿名内存（与系统监视器口径一致，不含可回收页缓存）计算并转友好单位，终端下状态彩色显示、边框着暗灰（线条视觉上更细更暗，突出数据）；`-w`/`--watch` 实时刷新（默认每 2 秒在原表位置覆盖重绘，Ctrl+C 退出，`-i`/`--interval` 自定义刷新间隔） | `hr-compose ps -w` |
| `logs [name...] [-f]` | 查看日志；`-f` 实时跟踪，按 `std_output` 分发（多个服务逐个查看）；`std_output=null` 且配了 `log_file` 时直接 tail 业务日志（`log_file` 支持 glob，解析到 mtime 最新的文件，适配 NLog 一类按日期切文件的业务库） | `hr-compose logs api -f` |
| `config [name...] [--real]` | 校验 yml 并打印 service 内容：默认打印生成的 unit 预览（段头标注"预览"与完整 unit 文件路径）；`--real` 读取磁盘上实际的 unit 文件（段头标注"实际文件"，文件不存在时给出提示，可用于对比预览与实际差异） | `hr-compose config api --real` |
| `yml` | 显示当前生效编排文件的路径与原文：先输出实际读取的文件路径（`--file` → 当前目录 → 主目录回退），再原样显示内容；不做校验（yml 写坏了也能查看，便于排查），无需 sudo | `hr-compose yml` |
| `chmod [name...]` | 为服务 `command` 对应的可执行文件补执行权限（只叠加执行位，如 644 → 755，读写位不变），不指定则全部；部署产物缺执行位导致启动报 203/EXEC 时一键修复，幂等可重复执行。裸命令名（如 `python3`/`bash`）由系统 PATH 解析、跳过不动系统文件；相对路径按 `working_dir` 解析，缺 `working_dir` 时报错。纯文件系统操作，改自己的文件无需 sudo | `hr-compose chmod api web` |

> 所有接受服务名的命令（`up`/`down`/`start`/`stop`/`restart`/`enable`/`disable`/`clean`/`logs`/`config`）都支持一次指定多个服务，如 `hr-compose restart api web`；不指定则作用于全部。`up` 指定服务会**自动带上其 `depends_on` 依赖**（docker-compose 风格，首次 `up web` 会连 `api` 一起安装启动）；`down` 指定服务**只清理指定的**，不连带依赖，需连带清理时显式列出。

全局参数：`--file <path>` 指定编排文件。未指定时先找当前目录的 `hr-compose.yml`，当前目录没有则回退到执行用户主目录下的 `hr-compose.yml`（`sudo` 下取 `SUDO_USER` 的家目录），因此同一份配置在不同目录都能直接用；两处都没有时报错并列出查找过的位置。`--file` 显式指定后不再回退。主目录那份需要自己放：`cd ~ && hr-compose init`（见[编排文件参考](#编排文件参考)）。注意 `-f` 是 `logs` 的 `--follow` 简写。

### ps 状态列说明

`hr-compose ps` 的状态列来自 systemd：

| 列 | 对应 systemd | 含义 |
| --- | --- | --- |
| **STATUS** | `ActiveState` + `SubState` + `LoadState` | 合并为单列人话状态：`not-found` 未安装（unit 文件不存在，含 `down` 后）/ `running` 运行中 / `exited` 已完成（oneshot 退出后保持）/ `waiting` 等待中（notify 未就绪）/ `stopped` 已停止（已安装但停止）/ `starting` 启动中 / `restarting` 自动重启中 / `stopping` 停止中 / `reloading` 重载中 / `failed` 失败；罕见组合回退为 `主/子` 两级展示 |
| **ENABLED** | `UnitFileState` | 是否开机启动：`enabled` 已启用 / `disabled` 未启用 / `static` 等 |
| **PID** | `MainPID` | 主进程 PID；未运行（systemd 报 0）时显示 `-` |
| **MEMORY** | cgroup `memory.stat` 的 `anon` | 展示服务的匿名内存（堆/栈/私有数据），与系统监视器对单个进程显示的"内存"口径一致——不含可回收的文件页缓存（程序代码、共享库、读过的数据文件），也不含共享内存/内核 slab/页表等开销；所以服务读写大文件、加载大量 DLL/共享库都不会把数值撑大。读不到 cgroup（v1/混合层级/无权限）时回退 `memory.current`。配了 `memory_max` 时再追加 ` / 上限`，占用比按同一 `anon` 口径算——匿名内存逼近上限才会真的 OOM，页缓存逼近上限可被内核回收、不触发 OOM，用含缓存的 current 算反而会虚报警告；达 80% 标 `! 用量偏高`、90% 标 `!! 接近上限` 并着色 |
| **UPTIME** | `ExecMainStartTimestampMonotonic` | 主进程已运行时长（`45s` / `5m` / `2h` / `3d`）；服务重启后从头累计，可据此判断是否重启过；停止/失败/未启动的服务显示 `-` |

MEMORY 读不到 cgroup 原生接口时（cgroup v1、混合层级或无权限）自动回退 systemd 的 `MemoryCurrent`；unit 未安装、未启用内存统计（systemd 报 `[not set]` 或 2^64 哨兵值）时统一显示 `-`，不会把 systemd 的内部字面量透出来。

unit 实际文件路径不在此展示，用 `hr-compose config` 预览时会在段头标注完整路径（如 `/etc/systemd/system/<name>-<service>.service`）；`config --real` 直接展示磁盘上已安装的 unit 文件内容，可与预览对比差异。

开机启动状态用 `enable` / `disable` 命令修改（`up` 会自动 enable，`down` 会 disable）。

---

## 编排文件参考

默认读取当前目录的 `hr-compose.yml`；当前目录没有时回退到执行用户主目录下的 `hr-compose.yml`（`~`，`sudo` 下为 `SUDO_USER` 的家目录）。`--file` 可显式指定路径，指定后不再回退。

主目录那份文件由你自己放置——工具不会自动往 `~` 写任何东西。两种等价写法：

```bash
cd ~ && hr-compose init                    # 在登录目录生成 ~/hr-compose.yml
hr-compose init --file ~/hr-compose.yml    # 人在别的目录，直接写到主目录
```

放好之后，在任意目录执行 `hr-compose ps`、`sudo hr-compose up` 都读到同一份配置（当前目录若也有 `hr-compose.yml`，以当前目录的优先）。几点注意：

- `init` 不需要 root，别用 `sudo hr-compose init`——文件属主会变成 root，之后普通用户改不动。
- 主目录生成的默认项目名取主目录名（如 `/home/app` → `name: app`），它会成为 unit 文件名前缀，建议改成自己的项目名。
- 回退只换配置来源，不改字段语义：`command` / `working_dir` 仍按原样交给 systemd，跨目录共用一份配置时请写绝对路径。

### 最小配置示例

必填 `name`（项目名）+ `command`，其余走代码默认值：

```yaml
name: myapp
services:
  app:
    description: 应用服务              # Description，服务描述
    command: /opt/myapp/app          # ExecStart，启动命令（必填，必须前台运行）
    working_dir: /opt/myapp          # WorkingDirectory，工作目录
```

未配置字段的默认行为：

| 未配置字段 | 默认行为 |
| --- | --- |
| `user` | 以执行 `up` 的真实用户运行（sudo 下取 `SUDO_USER`） |
| `restart` | `always`，进程退出自动重启 |
| `restart_sec` | `5`，重启间隔 5 秒 |
| `std_output` | `null`，丢弃 stdout/stderr，日志由业务程序自行管理 |
| `depends_on_required` | `false`，软依赖（`Wants=`），依赖失败不阻塞本服务 |
| `start_delay` | `0`，不延时启动 |
| `start_timeout` | `90`，启动超时 90 秒（systemd 默认值；未配置也写入 `TimeoutStartSec=90`） |

需要指定用户、调整重启策略或让日志进 journald 时，再显式配置对应字段（完整字段见下）。

### 完整示例

```yaml
version: "1.0"
name: myapp
services:
  api:
    description: 主业务 API 服务          # Description，服务描述
    command: /opt/myapp/api            # ExecStart，必须前台运行，不要 daemon
    working_dir: /opt/myapp            # WorkingDirectory
    user: appuser                      # User
    group: appuser                     # Group
    environment:                       # Environment=，每行一条
      - "DB_ADDR=127.0.0.1:3306"
      - "LOG_LEVEL=info"
    restart: on-failure                # Restart，取值：no / on-success / on-failure / on-abnormal / on-abort / on-watchdog / always
    restart_sec: 5                     # RestartSec，重启间隔（秒）
    stop_signal: SIGTERM               # KillSignal，取值：SIGTERM（默认）/ SIGKILL / SIGINT / SIGHUP 等
    stop_timeout: 30                   # TimeoutStopSec，优雅停止宽限期（秒）
    memory_max: 2G                     # MemoryMax，大小带单位：2G / 500M / 1024K
    cpu_quota: 200%                    # CPUQuota，百分比：100% = 1 核，200% = 2 核
    std_output: journal                # StandardOutput/StandardError，取值：null（默认，裸写即可）/ none（兼容旧写法）/ journal / file:<path> / append:<path>（file:/append: 必须绝对路径）
    depends_on:                        # 软依赖默认：After= + Wants=（仅控制顺序，依赖失败不阻塞）；要强依赖加 depends_on_required
      - redis
  redis:
    command: /opt/redis/redis-server /opt/redis/redis.conf
    working_dir: /opt/redis
    user: appuser
    restart: always
    std_output: null                   # 丢弃 stdout/stderr（裸写 null 即可）
    log_file: /var/log/redis/redis.log # std_output=null 时 logs 直接 tail 该文件（可 glob，取 mtime 最新者）
```

需要"强依赖 + 启动延迟"时，在对应服务上加两个字段（以 `web` 强依赖 `api` 为例）：

```yaml
services:
  web:
    command: /opt/myapp/web
    depends_on:
      - api
    depends_on_required: true   # 强依赖（Requires=）：api 启动失败则 web 不启动；api 被 stop/失败会联动停 web
    start_delay: 5              # 启动前延时：等 api 启动完成后才开始计时 5s，再启动 web
```

### 字段说明

> 所有字段值直接透传给对应 systemd 指令，**不做 compose 语义翻译**，取值以 systemd 为准。`restart` / `restart_sec` / `start_timeout` / `std_output` 未配置时使用代码默认值（`always` / `5` / `90` / `null`），未配置也写入对应指令。

| 字段 | 说明 | 写入的 systemd 指令 |
| --- | --- | --- |
| `name` | 项目名（**必填**）：unit 文件名前缀 `<name>-<service>.service`，需全局唯一；显式写死于此，重命名/移动目录不影响 | —（不参与 systemd 配置，决定 unit 文件名） |
| `description` | 服务描述（默认 `hr-compose service <name>`） | `Description` |
| `command` | 启动命令（**必须前台运行，不要 daemon**，必填） | `ExecStart` |
| `working_dir` | 工作目录 | `WorkingDirectory` |
| `user` / `group` | 运行身份 / 运行组（`user` 未配置默认注入执行 up 的真实用户） | `User` / `Group` |
| `environment` | 环境变量，每行一条 | `Environment=` |
| `restart` | 重启策略，取值：no / on-success / on-failure / on-abnormal / on-abort / on-watchdog / always（未配置默认 always） | `Restart` |
| `restart_sec` | 重启间隔秒数（默认 5） | `RestartSec` |
| `stop_signal` | 停止信号，取值：SIGTERM（默认）/ SIGKILL / SIGINT / SIGHUP / SIGQUIT / SIGUSR1 / SIGUSR2 等 | `KillSignal` |
| `stop_timeout` | 停止宽限期秒数（默认 90） | `TimeoutStopSec` |
| `memory_max` | 内存上限，大小带单位（2G / 500M / 1024K） | `MemoryMax` |
| `cpu_quota` | CPU 配额，百分比（100% = 1 核，200% = 2 核） | `CPUQuota` |
| `std_output` | 日志目标（null 默认 / none 兼容 / journal / file:`<path>` / append:`<path>`，file:/append: 的路径必须绝对路径） | `StandardOutput=`、`StandardError=` |
| `log_file` | `std_output` 为 null 时的业务日志路径：`logs` 直接 tail 该文件（支持 glob，如 `/var/log/app/*.log`，查看时取 mtime 最新者，即当天在写的文件）；须绝对路径 | —（不参与 systemd 配置） |
| `depends_on` | 依赖的服务（仅 project 内引用）：默认软依赖，仅控制启动顺序、依赖失败不阻塞 | `After=` + `Wants=` |
| `depends_on_required` | 把本服务 `depends_on` 改为强依赖：被依赖启动失败则本服务不启动，被依赖被停止/失败会联动停掉本服务（需配 `depends_on`，默认 false） | `After=` + `Requires=`（替代 `Wants=`） |
| `start_delay` | 启动前延时秒数（默认 0 不延时）：先满足依赖启动顺序，依赖启动完成后再开始计时 | `ExecStartPre=/bin/sleep <n>` |
| `start_timeout` | 启动超时秒数（默认 90，未配置也写入）：`start_delay` 计入该超时，配大延时需同步放宽 | `TimeoutStartSec` |

### 日志目标（std_output）

| 取值 | 含义 | `hr-compose logs` 行为 |
| --- | --- | --- |
| `null`（默认） | 丢弃 stdout/stderr，日志由业务程序自行写入外部文件 | 提示用 `tail -f` 查看外部日志文件（配合 `log_file`） |
| `none` | `null` 的兼容写法（旧版本推荐，语义相同） | 同上 |
| `journal` | 写入 journald（非默认，需显式配置） | 执行 `journalctl -u <name>-<svcname>.service [-f]` |
| `file:<path>` | 覆盖写入（截断原文件） | 提示用 `tail -f <path>` 查看 |
| `append:<path>` | 追加写入 | 提示用 `tail -f <path>` 查看 |

> `file:` / `append:` 的文件由 systemd 以 `User=` 身份打开，需保证目录对该用户可写；`file:` 会截断已有文件。
>
> **日志清理**：`down` 只对本次清理的目标服务判断 journal——目标含 journal 服务时才清空系统 journal（指定子集时不会因其他服务的 journal 而误清）；`clean [name...]` 可手动清除日志（journal 清空 / file 截断 / null 提示）。注意 journald 不支持按 unit 删除，清空的是**整个系统 journal**——因此 `clean` 清 journal 前交互环境会提示确认（仅 `y`/`yes` 放行），非交互环境必须显式 `--yes`/`-y` 才执行、否则跳过并提示。`file:`/`append:` 后的路径必须绝对路径（相对路径由 clean/logs 按当前目录解释、与 systemd 不一致，校验直接报错）；截断运行中服务的 `file:` 日志会警告重启一次（systemd 的 `file:` 不开 O_APPEND，fd 写偏移不随截断归零，后续写入留 NUL 空孔），`append:` 无此问题。

---

## 注意事项

- **需要 root**：`up` / `down` / `start` / `stop` / `restart` / `clean` 操作 systemd（`/etc/systemd/system`）或日志，需 `sudo`。`ps` / `logs` / `config` / `yml` 为只读，普通用户即可。`chmod` 只改业务文件的执行位，文件属主是自己时无需 sudo（属主不符时用 `sudo` 重试）。
- **`stop` 与 `down` 的区别**：`stop` 只停进程，保留 unit 文件与 enable 状态（可随时 `start` 恢复）；`down` 会删除 unit 并 disable（下次要 `up` 重建）。临时停服用 `stop`。
- **unit 文件名带 project 前缀**：服务名只用小写字母、数字、`-`、`_`，unit 文件名 = `<name>-<service>.service`（`name` 同样限字符集）。不同目录配同名服务会落成不同 unit 文件，互不覆盖；同一 `name:` 下服务才互相编排（`depends_on` 仅 project 内生效）。
- **强依赖与启动延迟语义**：`depends_on_required: true` 走 systemd `Requires=`——依赖被 `stop`/`down` 或启动失败时，systemd 会**联动停掉依赖方**（即便命令只指定了依赖）；因此 `down <dep>` 停掉某依赖时，强依赖它的服务也会被一并停（其 unit 仍安装着，可再 `start`）。`start_delay` 用 `ExecStartPre=/bin/sleep` 实现：先满足依赖启动顺序、依赖起来后再开始计时，但 `Restart=always` 的**每次自动重启都会再延时一次**，且延时计入启动超时——未配置 `start_timeout` 时恒写 `TimeoutStartSec=90`（同 systemd 默认），延时超过 90s 需显式配 `start_timeout` 放宽，否则启动会被判定超时失败。
- **删除/覆盖保护**：unit 文件头部有 `# MANAGED BY hr-compose` 标记；`down` 只删除带该标记的文件，`up` 也不会覆盖非该标记的同名 unit——防止误删/误覆盖同名系统服务。如确需让 hr-compose 托管某个同名 unit，先删除原文件再 `up`。
- **`std_output` 默认丢弃输出**：未配置时生成 `StandardOutput=null`，日志由业务程序自行管理；要进 journald 需显式 `std_output: journal`。丢弃输出直接裸写 `std_output: null` 即可（无需加引号）；`none` 为兼容旧写法。
- **`command` 必须前台运行**：值直接作为 `ExecStart`，业务程序不能 daemonize，否则 systemd 会认为服务未启动。
- **改完配置要重新 `up`**：`systemctl start` 对已 active 的 unit 是 no-op，只 `daemon-reload` 不重启的话新配置对运行中的进程不生效。`up` 在 unit 内容变化且服务正在运行时自动改用 `restart`；内容没变时幂等跳过，不会白重启。查不到运行状态时（systemctl 不可用、连不上总线等）也按 `restart` 处理并打印一行警告——退回 `start` 会让改动静默失效却仍报"已启动"。
- **`up`/`start`/`restart` 会复核启动结果**：`systemctl start` 返回 0 只代表 systemd 受理了任务，`command` 路径不存在时它照样返回 0（`Restart=always` 使服务进入 auto-restart 循环）。三个命令收尾都读 systemd 状态复核：复核通过才打印 OK，进程没活着的服务逐条报出原因（转述 systemd 自己的口径，如 `退出码 203/EXEC：command 指定的可执行文件不存在或不可执行`、`Result=start-limit-hit`、`oom-kill` 指向 `memory_max`）并让命令以非 0 退出。`up` 单个服务失败不中断其余服务；`start`/`restart` 遇到 systemctl 直接报错（如 unit 不存在、权限不足）则不再提交后续服务。仍在启动过程中（如 `start_delay` 计时中）不算失败。
- **project 由 `name` 界定**：工具只管理所读取 `hr-compose.yml`（当前目录优先，缺失时回退用户主目录）中定义的服务，不扫描系统上其他 unit；同一 `name:` 下的 unit 归属该 project，不同 project 互不影响。
- **配置文件回退不放宽路径解析**：回退只换配置来源，字段语义不变——`command` / `working_dir` 仍原样透传给 systemd，不会按 yml 所在目录解释，跨目录共用同一份配置时建议写绝对路径；`std_output: file:` 与 `log_file` 本就要求绝对路径。另外，已有 `~/hr-compose.yml` 时在某目录执行 `init` 会生成一份优先于主目录的本地配置。
- **从旧版升级（破坏性）**：`name` 为必填，旧 yml 需补 `name:` 才能继续使用；且 unit 文件名由 `<service>.service` 变为 `<name>-<service>.service`，旧 unit 不会被新版 `down` 清理——升级前先 `down` 旧服务（或手动 `systemctl stop/disable <svc>.service` 并删除对应文件），再用新版 `up`。
- **ps 彩色输出**：终端下状态自动着色，管道/重定向自动无色；设 `NO_COLOR=1` 可强制关闭。

---

## 问题排查

```bash
hr-compose config            # 校验 yml、预览生成的 unit 内容
hr-compose config --real     # 查看磁盘上实际的 unit 文件内容，对比是否与预览一致
# 注意：unit 文件名带 project 前缀，是 <name>-<服务名>.service（name 为 yml 顶层的项目名），
# 直接写 <服务名>.service 会得到 "Unit xxx.service could not be found."
systemctl status <name>-<svc>.service   # 查看 systemd 层面的真实状态
journalctl -u <name>-<svc>.service      # 查看 journal 日志
```

- **报 `未找到编排文件`**：错误信息会列出查找过的两个路径（当前目录与用户主目录）。三种解法任选：在当前位置 `hr-compose init` 一份项目配置；`cd ~ && hr-compose init` 放一份全局配置（此后任意目录都能直接执行）；或用 `--file <path>` 指定——注意显式指定后不再回退，路径写错就直接报文件不存在。
- **改了 `~/hr-compose.yml` 却不生效**：当前目录若也有一份 `hr-compose.yml`，它会遮住主目录那份（当前目录优先）。用 `ls -l ./hr-compose.yml` 确认当前目录有没有，再决定改哪一份——或者把 `--file ~/hr-compose.yml` 显式写上，绕过回退规则。

---

## License

[MIT](LICENSE) © 2026 labyte
