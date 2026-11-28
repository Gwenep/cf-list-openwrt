# cf-list for OpenWrt 25.12+（标准 OpenWrt 包结构 + LuCI 网页界面）

把路由器当前的公网 **IPv4** 和 **IPv6 /64 前缀** 自动同步到 Cloudflare 自定义 IP 列表。
内置**定时循环**（默认每 15 分钟）和 procd 守护，IP 变化后自动替换列表里旧的
`home` / `home-v6` 项；附带一个 LuCI 网页界面（「服务 → Cloudflare IP 列表」），
可以改配置、启停服务、看状态和日志。

这是一个标准 OpenWrt 本地 feed，包含两个包源码：

| 目录 | 说明 |
| --- | --- |
| `cf-list/` | 主程序：Go 源码 + UCI 配置 + init.d + ubus 后端 |
| `luci-app-cf-list/` | LuCI 网页界面（可选，依赖 `luci-base`） |

| 项目 | 值 |
| --- | --- |
| 架构 | 由 OpenWrt SDK 按目标架构交叉编译（arm64 / armv7 / x86 等均可），包内只有当前架构的二进制 |
| 包名 / 版本 | `cf-list` + `luci-app-cf-list` / `1.0.1-r4` |
| 依赖 | `ca-bundle`；LuCI 包另依赖 `cf-list`、`luci-base` |

> 只想要命令行版：不装 `luci-app-cf-list` 即可，主包本身完整可用。

---

## 一、安装

先按第七节构建，或使用已有的 apk（文件名相同）：

```sh
# 1. 把两个 apk 上传到路由器
scp cf-list-1.0.1-r4.apk luci-app-cf-list-1.0.1-r4.apk root@192.168.1.1:/tmp/

# 2. 安装（两个一起装，apk 自动处理依赖）
apk add --allow-untrusted --no-network /tmp/cf-list-1.0.1-r4.apk /tmp/luci-app-cf-list-1.0.1-r4.apk
```

安装脚本会自动 `enable` 并启动服务，同时 `rpcd reload` 让 LuCI 找到后端。

> **必须带 `--allow-untrusted`**：包没有用 OpenWrt 官方私钥签名。
> 想省掉这个参数，可以自己生成 apk 密钥并用 `apk adbsign` 签名，再把公钥放进 `/etc/apk/keys/`。

---

## 二、首次配置

包内**账号信息**必须填写：

```sh
uci set cf_list.settings.account_id='你的 Account ID'
uci set cf_list.settings.list_id='你的 List ID'
uci set cf_list.settings.api_token='你的 API Token'
uci commit cf_list
service cf_list restart
```

也可以直接在 LuCI 的「基本设置」里填，然后点「保存并应用」。

API Token 需要 **Account → Account Filter Lists → Edit** 权限。

三项没填全时服务不会启动，日志会提示"未填写，跳过启动"。

---

## 三、LuCI 界面

菜单：**服务 → Cloudflare IP 列表**。

| 标签页 | 内容 |
| --- | --- |
| **状态** | 运行状态与 PID、是否开机启动、程序版本、更新间隔、手动任务状态、最近一条日志；「立即检测」「立即更新」「重启服务」按钮 |
| **基本设置** | Account ID / List ID / API Token、备注前缀、更新间隔、自动清空日志间隔、启用开关 |
| **高级设置** | 查询超时、IPv4 / IPv6 开关、IPv6 前缀长度、IP 查询源、API 地址 |
| **日志** | 最近 120 行日志（保存在 `/var/log/cf-list.log`），带「清空日志」按钮 |

* **立即检测**：等价于 `cf-list check`，只打印"将要做什么"，**不写 Cloudflare**；
* **立即更新**：等价于 `cf-list run`，真正增删列表项；
* 手动任务在后台执行（网页不会卡住），输出显示在状态页下方，原始输出保存在
  `/tmp/cf-list-task.log`。

界面用的是随包安装的 ubus 后端 `/usr/libexec/rpcd/cf-list`，也可以命令行直接调：

```sh
ubus call cf-list status
ubus call cf-list log '{"lines": 100}'
ubus call cf-list task '{"mode": "check"}'     # 后台跑一次检测
ubus call cf-list task_status
ubus call cf-list service '{"action": "restart"}'
```

---

## 四、命令

```sh
cf-list check     # 只检测 + 打印将要做的变更，不写 Cloudflare（排查问题时用）
cf-list ip        # 只打印当前会写入列表的 IPv4 / IPv6 前缀，不访问 Cloudflare（不需要凭据）
cf-list run       # 立即执行一次更新
cf-list daemon    # 常驻定时循环（init.d 用的就是它）
cf-list version
```

`cf-list ip` 输出示例：

```
IPv4 203.0.113.7
IPv6 2001:db8:1234:5678::/64
```

它走的是和正式更新完全相同的探测逻辑，所以拿它和电脑上查到的 IP 对比，
就能判断"地址不对"是程序问题还是出口不同。

常用选项：

```sh
cf-list -c /etc/config/cf_list -v check   # -v 详细日志（显示每个查询源的结果）
cf-list -c /tmp/test.conf run             # 用另一个配置文件
```

日志同时写到 `/var/log/cf-list.log`（`/var` 是内存盘，不磨损闪存）和 syslog：

```sh
tail -50 /var/log/cf-list.log
logread -e cf-list | tail -50
```

日志默认每 24 小时自动清空一次（`option log_clear_interval`），
LuCI 日志页也有「清空日志」按钮。

一次正常更新的日志长这样：

```
2026-11-16 14:31:10 [INFO] === 开始检查（account ceb3f3d8... / list e42f6307...）===
2026-11-16 14:31:11 [INFO] 公网 IPv4: 203.0.113.7（来源 https://ipinfo.io/ip）
2026-11-16 14:31:11 [INFO] 公网 IPv6 前缀: 2001:db8:1234:5678::/64（本机接口 br-lan）
2026-11-16 14:31:11 [INFO] 配置: 备注前缀 "home"，IPv4=true，IPv6=true，查询超时 10s
2026-11-16 14:31:11 [INFO] 列表里现有 2 项
2026-11-16 14:31:11 [INFO]   保持 203.0.113.7（home ...）：与检测结果一致
2026-11-16 14:31:11 [INFO] IPv4 / IPv6 都没有变化，无需更新（耗时 718ms）
```

---

## 五、配置项（/etc/config/cf_list）

| 选项 | 默认值 | 说明 |
| --- | --- | --- |
| `enabled` | `1` | 是否开机启动/运行 |
| `account_id` | 空 | Cloudflare Account ID（32 位十六进制） |
| `list_id` | 空 | 自定义 IP 列表 ID |
| `api_token` | 空 | API Token，需要 Account Filter Lists 编辑权限 |
| `comment` | `home` | 备注前缀，只增删备注以此开头的项 |
| `interval` | `900` | 定时更新间隔（秒） |
| `log_clear_interval` | `24` | 自动清空日志的间隔（小时），`0` = 不自动清空 |
| `timeout` | `10` | 单个 IP 查询源的整体超时（秒） |
| `ipv4` | `1` | 是否更新 IPv4 |
| `ipv6` | `1` | 是否更新 IPv6 |
| `ipv6_prefix` | `64` | IPv6 记录成多少位前缀 |
| `ipv6_local` | `1` | 从本机接口读取 IPv6 前缀；`0` 则改用外部查询源 |
| `ipv6_interface` | `br-lan` | 读取前缀的接口名，仅 `ipv6_local=1` 时有效 |
| `ipv4_providers` | 4 个 | 公网 IPv4 查询源（并发请求，谁先返回用谁） |
| `ipv6_providers` | 3 个 | 公网 IPv6 查询源 |
| `api_base` | `https://api.cloudflare.com/client/v4` | 一般不用改 |

默认查询源：

```
list ipv4_providers 'https://api.ip.sb/ip'
list ipv4_providers 'https://ipinfo.io/ip'
list ipv4_providers 'https://icanhazip.com'
list ipv4_providers 'https://checkip.amazonaws.com'

list ipv6_providers 'https://api6.ip.sb/ip'
list ipv6_providers 'https://ipv6.icanhazip.com'
list ipv6_providers 'https://ifconfig.co/ip'
```

---

## 六、工作原理

1. IPv4 并发请求多个查询源，取最先返回的合法结果；
   IPv6 默认直接读本机 `ipv6_interface`（`br-lan`）上的公网地址，按 `ipv6_prefix` 掩码成前缀；
   `ipv6_local=0` 时改回并发请求外部查询源；
2. 分页拉取 Cloudflare 列表里所有项；
3. 只处理备注以 `option comment` 开头的项：
   * IP 与检测结果相同 → 保持；
   * 前缀匹配但 IP 不同 → 删除旧项；
   * 本轮没检测到该协议 → 保留，不删除；
4. 新 IP 不在列表里时添加，备注写成 `home 2026-11-16 14:31` / `home-v6 ...`；
5. 值没变就什么都不做，可以安全地频繁运行。

IPv6 默认从 `br-lan` 读取前缀，而不是问外部网站"我是谁"：PPPoE 拨号 + 前缀下发（PD）时，
WAN 地址和下发到内网的 `/64` 是两个不同前缀，而内网设备访问外网时用的是后者。
接口上读不到公网 IPv6 时，这一轮跳过 IPv6、保留列表里的旧项，不会用错误的前缀替换。
`ipv6_local=0` 则退回原来的外部查询方式（适合服务挂在路由器本身、从 WAN 直连的场景）。

---

## 七、构建（OpenWrt SDK / buildroot）

仓库根目录就是一个本地 feed，用 OpenWrt 官方构建系统交叉编译：

```sh
# 1. 把本仓库加入 feed（$PWD 换成本仓库的绝对路径）
echo "src-link cf_list $PWD" >> feeds.conf.default
./scripts/feeds update -a
./scripts/feeds install -a -p cf_list

# 2. 在 menuconfig 里选中：
#    Network                  -> cf-list
#    LuCI -> 3. Applications  -> luci-app-cf-list
make menuconfig

# 3. 编译（也可以直接 make world）
make package/cf-list/compile V=s
make package/luci-app-cf-list/compile V=s

# 4. 产物
ls bin/packages/*/cf_list/
```

只想要命令行版：不选 `luci-app-cf-list` 即可，`cf-list` 主包本身完整可用。

版本号在各自的 `Makefile` 里：`PKG_VERSION` / `PKG_RELEASE`，发版时递增
`PKG_RELEASE`。二进制里的版本由 `GO_PKG_LDFLAGS_X` 自动注入，显示为
`cf-list 1.0.1-r4`。

---

## 八、自动构建与发布（GitHub Actions）

`.github/workflows/build.yml` 用官方 SDK 交叉编译，不需要本地环境：

| 触发 | 行为 |
| --- | --- |
| 推送标签 `v*` | 编译并创建 GitHub Release，附上 apk 和 `sha256sums.txt` |
| PR、手动运行（Actions → Build OpenWrt packages → Run workflow） | 只编译并上传 artifact，不发版 |

推送到 `main` 不会触发构建，同一份代码只会因为发版编译一次。

一次构建大约 10–14 分钟，大头是 OpenWrt 先编译 `golang1.26/host`（整个 Go 工具链），
不是本项目的代码。GitHub 的缓存按 ref 隔离、标签之间不共享，所以想复用缓存要先在
`main` 上手动跑一次 workflow 预热：它会缓存 SDK 和 Go 工具链，之后每个架构约 4 分钟。

默认目标：`x86/64`、`armsr/armv8`、`armsr/armv7`、`mediatek/filogic`；
SDK 版本由 workflow 顶部的 `OPENWRT_VERSION` 控制（默认 `25.12.6`）。
Release 里的文件名带架构后缀，例如 `cf-list-1.0.1-r4-armsr-armv8.apk`；
`luci-app-cf-list` 是 `all` 架构，只有一个文件。

发版时标签要和 Makefile 里的版本一致，否则 CI 会直接报错：

```sh
# 1. 改两个 Makefile 里的 PKG_VERSION / PKG_RELEASE
git commit -am "cf-list: 1.0.2"
# 2. 打标签并推送
git tag v1.0.2-r1
git push origin main --tags
```

---

## 九、目录结构

```
openwrt/                          ← 本地 feed 根目录
├─ cf-list/                       主程序包
│  ├─ Makefile                    OpenWrt 包定义（golang-package.mk）
│  ├─ src/                        Go 源码
│  │  ├─ go.mod
│  │  ├─ main.go                  命令分发 / 日志 / daemon
│  │  ├─ config.go                UCI 解析
│  │  ├─ ip.go                    IP / IPv6 前缀检测
│  │  ├─ cloudflare.go            Lists API（分页/增删）
│  │  └─ update.go                对比与增删逻辑
│  └─ files/                      打进 rootfs 的文件
│     ├─ etc/config/cf_list       UCI 配置（conffile）
│     ├─ etc/init.d/cf_list       procd 服务
│     └─ usr/libexec/rpcd/cf-list LuCI 用的 ubus 后端
├─ luci-app-cf-list/              LuCI 界面包
│  ├─ Makefile                    OpenWrt 包定义（luci.mk）
│  ├─ htdocs/luci-static/resources/view/cf-list/overview.js
│  └─ root/usr/share/luci/menu.d/、root/usr/share/rpcd/acl.d/
├─ .github/workflows/build.yml     SDK 交叉编译 / 自动发版
└─ README.md
```

---

## 十、常见问题

* **`x509: certificate signed by unknown authority`**：安装 `ca-bundle`。
* **时间不对导致 TLS 失败**：确保路由器时间已同步（`ntpd`/`sysntpd`）。
* **IPv6 没生效**：先 `cf-list -v check`。日志里出现「接口 br-lan 上没有可用的公网 IPv6 地址」
  时，说明 `ipv6_interface` 填错了（有的固件叫 `lan`），或路由器本身没拿到 IPv6 前缀；
  列表项存的是 `ipv6_prefix`（默认 `/64`）前缀，不是单个地址。
* **LuCI 看不到菜单 / 提示无法调用 ubus 后端**：确认 `luci-app-cf-list` 已安装，
  执行 `/etc/init.d/rpcd reload`，`ubus list cf-list` 能看到对象后刷新浏览器。
* **只想管理自己的记录**：只增删备注以 `option comment`（默认 `home`）开头的项，
  列表里其它项不会被改动。
* **路由器与电脑显示的公网 IP 不同**：通常是两边出口不同（代理/分流）。
  在路由器上执行 `cf-list ip` 对照；需要时让 IP 查询源走直连。
* **API Token 泄露**：在 Cloudflare 面板吊销重发，修改配置后重启服务。
