# 小白创米云台摄像机接入家联 HomeLink 手动修复指南

> 适用环境：飞牛 fnOS · 家联 HomeLink **0.7.19**（mijialink）· 创米小白云台摄像机 `chuangmi.camera.ipc016`（H.265）
> 修复日期：2026-12-17。此指南记录的是已经实际验证成功的做法，不是理论方案。
> 文中 `<NAS_IP>`、`<USER>` 等为脱敏占位符，请按自己的 NAS 环境替换。

## 一、先说结论：其实是两个独立的小问题

| 遇到的提示 | 真正原因 | 修复位置 |
|---|---|---|
| `视频非 H.264，请改用 H.264 子码流或在 NAS 安装 FFmpeg`（但 NAS 明明有 FFmpeg） | 应用启动时环境变量 **PATH 为空**，家联找不到 `/usr/bin/ffmpeg`，误报成“没装 FFmpeg” | `/var/apps/mijialink/cmd/main` 里补一行 `export PATH=...` |
| 画面测试通过、出二维码，但 iPhone 报 `无法添加配件` / `此配件不能配合 HomeKit 使用` | 家联每次测试新生成的 `device_private` **不是合法的 Ed25519 私钥**（后 32 字节与由前 32 字节 seed 推出的公钥不一致），导致配对签名永远验不过 | 让 `hlvideo` 启动前跑 `hlkeyfix`，把 `device_private` 改成 `seed || pub(seed)` |

修完效果：画面测试通过并显示二维码；iPhone「家庭」扫码成功添加；家联「刷新状态」显示 **已配对**。

> ⚠️ 配对成功后**不要随便点「重新测试画面」或「移除视频接入」**：每测试一次都会生成新的 video id、PIN 和密钥，需要在 iPhone 家庭里重新添加。日常只用「刷新状态」即可。

---

## 二、准备

用有管理员权限的 SSH 登录 NAS（需要 `sudo`）：

```bash
ssh <USER>@<NAS_IP>
sudo -i
```

定义几个下面会用到的路径：

```bash
APP=/vol2/@appcenter/mijialink
DATA=/vol2/@appdata/mijialink
SERVER=$APP/server
```

确认现场：

```bash
tr '\0' ' ' < /var/apps/mijialink/manifest | head -5      # 应看到 version = 0.7.19
pgrep -a lanlink                                        # 应有 /vol2/@appcenter/mijialink/server/lanlink
/usr/bin/ffmpeg -hide_banner -encoders 2>/dev/null | grep libx264   # 应有 libx264
```

做初始备份：

```bash
mkdir -p /vol2/1000/mijialink-keyfix/backup
cp -a /var/apps/mijialink/cmd/main /vol2/1000/mijialink-keyfix/backup/cmd-main.bak-$(date +%Y%m%d-%H%M%S)
```

本机在 `/vol2/1000/mijialink-keyfix/` 里已经留下了可重复使用的文件：

```
README.md           英文＋中文的简要技术记录
MANUAL-FIX-GUIDE.md 本指南
hlkeyfix.go         key 修复程序源码（Go，只用标准库）
hlkeyfix            已编译的 Linux x86-64 程序
hlvideo.wrapper     包装脚本（要装成 server/hlvideo）
cmd-main.fixed      已带 PATH 的 cmd/main 完整内容
```

---

## 三、第一步：修 `视频非 H.264 ... 安装 FFmpeg`

### 3.1 为什么

家联的 `lanlink` 由飞牛 `trim_app_center` 启动，启动环境里**没有 PATH 变量**：

```bash
tr '\0' '\n' < /proc/$(cat $DATA/app.pid)/environ | grep '^PATH='
# 修复前：什么都不输出（或为空）
```

摄像机原流是 H.265。`hlvideo` 探测到“非 H.264”会以退出码 **11** 返回；`lanlink` 随后调用
`exec.LookPath("ffmpeg")` 想转码，但 PATH 为空所以找不到，就返回了那条“在 NAS 安装 FFmpeg”的提示。
其实 `/usr/bin/ffmpeg -> /usr/trim/lib/mediasrv/ffmpeg`（8.1.1）本来就带 libx264。

### 3.2 手动修改

编辑 `/var/apps/mijialink/cmd/main`，在第二行 `umask 077` 之后加一行：

```bash
umask 077
# PATH fix (2026-12-17): trim app launcher starts us with empty PATH
export PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
```

改完后文件开头应是（其余不动）：

```bash
#!/bin/bash
umask 077
# PATH fix (2026-12-17): trim app launcher starts us with empty PATH
export PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
cd "${TRIM_PKGVAR:?}" || exit 1
bin="${TRIM_APPDEST:?}/server/lanlink"
...
```

偷懒也可直接把已经改好的文件覆盖回去：

```bash
install -m 755 -o root -g root /vol2/1000/mijialink-keyfix/cmd-main.fixed /var/apps/mijialink/cmd/main
```

> 不要用 Windows 记事本 / PowerShell `Set-Content` 改 Linux 脚本；直接用 NAS 上的 `vi`、`python3`、`sed` 或覆盖文件。
> 改完必须让家联重启：**应用中心 → 家联 HomeLink → 停用 → 启用**（或重启 NAS）。

### 3.3 验证

```bash
pid=$(cat $DATA/app.pid)
tr '\0' '\n' < /proc/$pid/environ | grep '^PATH='
# 应输出 PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
```

然后在家联里点「开始测试画面」。通过时开另一个终端能短暂看到：

```
ffmpeg -hide_banner -v error -f nut -i pipe:0 -c:v libx264 -g 50 -profile:v high -level:v 4.1 ...
```

UI 约 20 秒后显示“画面测试通过”并出现二维码，不再是“视频非 H.264…”。

---

## 四、第二步：修“此配件不能配合 HomeKit 使用”

### 4.1 为什么

每次「开始测试画面」成功，家联都会新建 `/vol2/@appdata/mijialink/video-<32位ID>.yaml`。里面

```yaml
device_private: '<128 个十六进制字符，也就是 64 字节>'
```

看起来像 Ed25519 私钥，但**它并不自洽**。Ed25519 的 Go 表示法是 `seed(32字节) || public(32字节)`；
这份数据的后 32 字节 ≠ 用前 32 字节 seed 算出来的公钥。

结果：`hlvideo` 的 go2rtc HAP 服务用这个私钥给 Pair-Setup 的 M6 签名时，签出来的东西对任何公钥都验不过。
iPhone 的表现是：SRP 的 M1–M5 都能走通，服务器也把 pairing 写进了 yaml；但收到 M6 后马上关 TCP 连接
（**不会**再发 pair-verify，也不会 GET `/accessories`），Family App 就显示“此配件不能配合 HomeKit 使用”。
抓包和自写 HAP client 的结果都指向这个签名校验失败。

### 4.2 手动验证这个结论（可选）

把当前 yaml 的 `device_private` 取出来，用 Python（已装 `cryptography`）看是不是不自洽：

```bash
python3 - <<'PY'
import re
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
s=open('/vol2/@appdata/mijialink/video-<32位ID>.yaml').read()
h=re.search(r"device_private: '([0-9a-f]+)'", s).group(1)
b=bytes.fromhex(h); seed=b[:32]; suffix=b[32:]
calc=Ed25519PrivateKey.from_private_bytes(seed).public_key().public_bytes_raw()
print('len:',len(b),'valid:',calc==suffix)
print('derived:',calc.hex()); print('suffix :',suffix.hex())
PY
```

修复前应输出 `valid: False`，修复后输出 `valid: True`。

### 4.3 怎么修

**原理**：保留原来 32 字节的 seed，不动前 32 字节；只是把后 32 字节换成正确的公钥。

一次性手修（当前这份 yaml）：

```bash
cd $DATA
ID=$(python3 -c "import json;print(json.load(open('videos.json'))[0]['ID'])")
CFG=$DATA/video-$ID.yaml
$SERVER/hlkeyfix "$CFG"        # 需要先装了 hlkeyfix，见下面 4.4
# 输出：... fixed device_private; new public: ...
kill $(pgrep -u mijialink -f "hlvideo -c video-$ID.yaml")   # lanlink 几秒内会自动重新拉起 hlvideo
# 然后在 HomeLink 里点「刷新状态」（或重新打开摄像机弹窗）拿最新二维码
```

但这样只修当前这一份。**为了以后每次「重新测试画面」自动修好**，把 `hlvideo` 换成一个包装脚本：

### 4.4 安装持久修复（推荐）

所需文件已在 `/vol2/1000/mijialink-keyfix/`。执行：

```bash
APP=/vol2/@appcenter/mijialink
DATA=/vol2/@appdata/mijialink

# 1) 安装 helper（如果之前没装过）
install -m 755 -o mijialink -g mijialink /vol2/1000/mijialink-keyfix/hlkeyfix $APP/server/hlkeyfix

# 2) 保存原始 hlvideo 二进制（只在第一次做；如已经存在 hlvideo.orig 就不要再覆盖）
cd $APP/server
[ -e hlvideo.orig ] || mv hlvideo hlvideo.orig

# 3) 把包装脚本装成 hlvideo
install -m 755 -o mijialink -g mijialink /vol2/1000/mijialink-keyfix/hlvideo.wrapper hlvideo

# 4) 日志文件归属（重要）
#    hlkeyfix 输出写到 /vol2/@appdata/mijialink/hlkeyfix.log，必须让 mijialink 可写
touch $DATA/hlkeyfix.log
chown mijialink:mijialink $DATA/hlkeyfix.log
chmod 644 $DATA/hlkeyfix.log
```

`hlvideo.wrapper` 内容（即装好后的 `/vol2/@appcenter/mijialink/server/hlvideo`）：

```bash
#!/bin/bash
# HomeLink hlvideo launcher with Ed25519 device_private repair (2026-12-17).
set -u
dir="$(cd "$(dirname "$0")" && pwd)"
cfg=""
args=("$@")
i=0
while [ $i -lt $# ]; do
  if [ "${args[$i]}" = "-c" ]; then
    j=$((i+1))
    if [ $j -lt $# ]; then cfg="${args[$j]}"; fi
  fi
  i=$((i+1))
done
if [ -n "$cfg" ] && [ -f "$cfg" ]; then
  result="$("$dir/hlkeyfix" "$cfg" 2>&1)" || true
  { printf '%s\n' "$result" >> "$(dirname "$cfg")/hlkeyfix.log"; } 2>/dev/null || true
fi
exec -a "$0" "$dir/hlvideo.orig" "$@"
```

`hlkeyfix` 做的事（源码见 `hlkeyfix.go`，只用 Go 标准库，静态编译、无依赖）：

1. 读 `-c` 传入的 yaml；
2. 找 `device_private:` 的 128 hex；
3. 用 `ed25519.NewKeyFromSeed(old[:32])` 推公钥；
4. 若后 32 字节不对，就把后 32 字节改成推导出的公钥；写回文件（`0600`）；
5. 打印结果到日志（`fixed device_private; new public: ...` 或 `key already valid`）。幂等，可反复执行。

> ⚠️ 日志 `hlkeyfix.log` 一定要是 mijialink 可写。最开始我用 root 跑测试把日志变成了 `root:root 644`，
> 导致 wrapper 的 `>> log` 重定向失败并跳过了 helper。现在的 wrapper 已改成先用命令替换执行 helper、
> 再尝试写日志，就算日志不可写也不会妨碍修复；但最好还是执行上面的 `chown`。

> 原始 `hlvideo` 被保留为 `server/hlvideo.orig`。如果以后要完全回滚：
> `cd $APP/server && mv hlvideo.orig hlvideo`（同时可把 cmd/main 的 PATH 那行删掉）。

### 4.5 重启并验证 wrapper

```bash
kill $(pgrep -u mijialink -f 'hlvideo -c')     # lanlink 会自动重新拉起：新进程跑的是 wrapper → hlvideo.orig
sleep 2
ps -eo pid,args | grep hlvideo | grep -v grep
# 应仍能看到：/vol2/@appcenter/mijialink/server/hlvideo -c video-....yaml
# 但 /proc/<pid>/exe 指向 .../hlvideo.orig（ss -ltnp 里名字可能是 hlvideo.orig）

tail -5 /vol2/@appdata/mijialink/hlkeyfix.log
# 修复后第一次：... fixed device_private; new public: <64位hex>
# 后面每次：    ... key already valid

ss -ltnp | grep ':53200'                         # 应能看到 hlvideo.orig ... :53200
```

用 Python zeroconf（本机 PC 上跑的，不在 NAS）确认 mDNS：

- 未配对：`_hap._tcp.local.` 里能找到 `HomeLink-<设备ID>`，`port=53200`，TXT `sf=1`
- 配对成功：`sf=0`

或在家联 UI：点「刷新状态」，应从“画面测试通过 / 二维码”变成 **已配对**。

### 4.6 重新扫码

- 如果这是第一次修好，或者刚才已经点过「重新测试画面」，界面会显示新的二维码和 **新的 8 位配对码**（格式 `xxx-xx-xxx`）。
- iPhone「家庭」→ 右上角 `+` → 添加配件 → 扫屏幕上的二维码。
- 如果之前失败过，**先彻底清掉旧的失败痕迹**再扫（见下一节）。旧二维码/旧配对码不能再用。

---

## 五、常见排错

### 5.1 扫码后还是“此配件不能配合 HomeKit 使用”

1. 看日志：

   ```bash
   tail -20 /vol2/@appdata/mijialink/hlkeyfix.log
   ```

   - 没有新行 → wrapper 没被执行，或 `hlkeyfix` 不可执行，或 log 权限问题；
   - 有 `fixed device_private ...` → 看上面的 `new public` 是否和 yaml 中最后 32 字节一致；
   - 有 `key already valid` 但你仍在用**修复前生成、且已经 Load 进旧 hlvideo 进程**的配置 → 要重启 hlvideo 才会重新读配置。

2. 确认你扫的是**当前**二维码，不是截图里的旧码（每次重测 ID、PIN、密钥、mDNS 名字都会变）。
3. 确认手机和 NAS 在同一局域网。HAP 的 mDNS 是 `HomeLink-<...>._hap._tcp.local`，端口 53200；VLAN/访客 Wi-Fi 的 mDNS 隔离会导致扫不到。
4. 若以前失败后 yaml 里残留了 `pairings:`，服务器会拒绝新的 pair-setup（客户端会看到 EOF/一直转）。清掉（见 5.2）。

### 5.2 清掉失败残留的配对（重新开始）

yaml 的 `pairings:` 非空时，HAP 服务不会再接受新的 Pair-Setup。要重置：

```bash
DATA=/vol2/@appdata/mijialink
ID=$(python3 -c "import json;print(json.load(open('$DATA/videos.json'))[0]['ID'])")
CFG=$DATA/video-$ID.yaml
cp -a "$CFG" "$CFG.bak-$(date +%Y%m%d-%H%M%S)"
python3 - "$CFG" <<'PY'
import sys
p=sys.argv[1]
s=open(p,'rb').read()
out=s.split(b'\n    pairings:')[0].rstrip(b'\n')+b'\n'
open(p,'wb').write(out)
print(out.decode())
PY
kill $(pgrep -u mijialink -f "hlvideo -c video-$ID.yaml")
sleep 2
# 等 lanlink 拉起新 hlvideo（它只会重启进程，不会自己删 pairing，所以必须手动清）
```

清完 mDNS 的 `sf` 会从 0 变 1。然后在家联 UI 里点「刷新状态」应当重新显示二维码/配对码（无需重测）。
如果 UI 仍显示“已配对”或报错，关掉摄像机弹窗再重新点「摄像头与门铃 → 你的摄像机」即可重新取状态。

> 也可以直接在 HomeLink 里点「移除视频接入」→「重新测试画面」。代价是**会生成新的 video id/PIN/密钥**，要重新在 iPhone 上添加；旧的配对卡片在 iPhone「家庭」里删掉。

### 5.3 又出现“视频非 H.264…”

```bash
tr '\0' '\n' < /proc/$(cat /vol2/@appdata/mijialink/app.pid)/environ | grep '^PATH='
```

没有 PATH 输出 → `cmd/main` 的 PATH 被应用更新覆盖了，回到第三节重做。改完要重启家联。

### 5.4 应用更新（升级到 0.7.20+）之后

升级会覆盖 `/var/apps/mijialink/cmd/main` 和 `/vol2/@appcenter/mijialink/server/*`，需要重打：

```bash
# 1) PATH
install -m 755 -o root -g root /vol2/1000/mijialink-keyfix/cmd-main.fixed /var/apps/mijialink/cmd/main
# 2) wrapper + helper
install -m 755 -o mijialink -g mijialink /vol2/1000/mijialink-keyfix/hlkeyfix /vol2/@appcenter/mijialink/server/hlkeyfix
cd /vol2/@appcenter/mijialink/server
[ -e hlvideo.orig ] || mv hlvideo hlvideo.orig
install -m 755 -o mijialink -g mijialink /vol2/1000/mijialink-keyfix/hlvideo.wrapper hlvideo
# 3) 重启应用（应用中心停用再启用，或重启 NAS）
```

若官方以后版本已经自己修掉这两个 bug，就不必再打；先升级测试：如果画面测试和扫码都正常，就保持官方版本即可。

---

## 六、这次在 NAS 上实际改了哪些东西

| 路径 | 作用 |
|---|---|
| `/var/apps/mijialink/cmd/main` | 增加 `export PATH=...`，解决找不到 ffmpeg |
| `/vol2/@appdata/mijialink/cmd-main.orig-20261217` | 原始 `cmd/main` 备份 |
| `/vol2/@appcenter/mijialink/server/hlvideo` | 现在是 wrapper 脚本 |
| `/vol2/@appcenter/mijialink/server/hlvideo.orig` | 原始 hlvideo 二进制备份 |
| `/vol2/@appcenter/mijialink/server/hlkeyfix` | 修复 `device_private` 的 Go 静态程序 |
| `/vol2/@appdata/mijialink/hlkeyfix.log` | 每次 hlvideo 启动时 wrapper 写的修复日志（mijialink 所有） |
| `/vol2/@appdata/mijialink/video-<ID>.yaml` | 当前摄像机的 HomeKit 配置（`device_private` 已修正为合法 Ed25519 私钥） |
| `/vol2/1000/mijialink-keyfix/` | 说明文档 + 源码 + 可重复使用的 helper / wrapper / cmd-main.fixed |
| `/vol2/@appdata/mijialink/video-yaml-before-keyfix.bak` 等 | 修复前备份（含原始损坏 key，仅作证据保留，不要拿来配对） |

验证结果：视频测试通过、iPhone 成功添加、UI 显示“已配对”；mDNS 的 `sf=0`，HAP 监听 `:53200`。
具体设备 ID、mDNS 名字、配对码和密钥均不在公开版中列出（以自家屏幕当前显示为准）。

诊断时临时装过 `strace`、`tcpdump`，用完已经 purge；抓到的 pcap 和 `/tmp` 测试文件也已清理，不影响系统。
