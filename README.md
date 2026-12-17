# fnOS 家联 HomeLink 0.7.19 摄像机 HomeKit 接入修复

适用于 **飞牛 fnOS** 上的 **家联 HomeLink（mijialink）0.7.19**。验证机型：
**创米小白云台摄像机 `chuangmi.camera.ipc016`**（H.265）。修好后可以完成画面测试并用 iPhone「家庭」扫码添加。

> 公开版已脱敏：文档中的 `<NAS_IP>`、`<USER>` 等是占位符，不包含真实 IP、设备 ID、配对码、密钥或个人配对信息。

本仓库修复两个相互独立的问题：

| 现象 | 根因 | 修复 |
|---|---|---|
| 测试画面报 `视频非 H.264，请改用 H.264 子码流或在 NAS 安装 FFmpeg`（即使 NAS 已有 FFmpeg） | `trim_app_center` 启动 `lanlink` 时 **PATH 为空**，H.265 流以 exit 11 返回后 `exec.LookPath("ffmpeg")` 失败 | 在 `/var/apps/mijialink/cmd/main` 中 `export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin` |
| 画面测试通过、出二维码，但 iPhone 报 `无法添加配件` / `此配件不能配合 HomeKit 使用` | 家联每次测试生成的 `device_private` 是 128 位 hex，但**不是合法的 Ed25519 私钥**：后 32 字节 ≠ 由前 32 字节 seed 推出的公钥；HomeKit Pair-Setup M6 签名验不过 | `hlvideo` wrapper 在启动前跑 `hlkeyfix`，把 `device_private` 改成 `seed || pub(seed)` |

完整的操作步骤、验证方法、排错说明见：

**👉 [小白创米云台摄像机-家联HomeLink-手动修复指南.md](小白创米云台摄像机-家联HomeLink-手动修复指南.md)**

## 目录里的文件

| 文件 | 说明 |
|---|---|
| `小白创米云台摄像机-家联HomeLink-手动修复指南.md` | **主文档**：从准备、手动修改、验证到排错的完整指南（中文） |
| `hlkeyfix.go` | 修复 `device_private` 的 Go 源码（仅标准库） |
| `hlkeyfix` | 已经编译好的 Linux x86-64 静态二进制（GitHub Release 附件也有） |
| `hlvideo.wrapper` | 安装为 `/vol2/@appcenter/mijialink/server/hlvideo` 的包装脚本 |
| `cmd-main.fixed` | 已加入 PATH 的 `/var/apps/mijialink/cmd/main` 完整内容 |
| `SHA256SUMS` | 二进制/脚本/文档的 SHA-256 校验值 |
| `LICENSE` | MIT License |

## 最简步骤

```bash
# 1) 修 PATH：覆盖 /var/apps/mijialink/cmd/main（建议先备份原文件）
install -m 755 -o root -g root cmd-main.fixed /var/apps/mijialink/cmd/main

# 2) 安装 hlkeyfix 和 wrapper（保留原 hlvideo 为 hlvideo.orig）
APP=/vol2/@appcenter/mijialink
install -m 755 -o mijialink -g mijialink hlkeyfix "$APP/server/hlkeyfix"
cd "$APP/server"
[ -e hlvideo.orig ] || mv hlvideo hlvideo.orig
install -m 755 -o mijialink -g mijialink /path/to/hlvideo.wrapper hlvideo

# 3) 让 hlkeyfix 的日志可写
touch /vol2/@appdata/mijialink/hlkeyfix.log
chown mijialink:mijialink /vol2/@appdata/mijialink/hlkeyfix.log

# 4) 重启家联（应用中心 → 家联 HomeLink → 停用 → 启用）
```

然后在家联里点「开始测试画面」，约 20 秒后会显示二维码，用 iPhone「家庭」扫码添加即可。
以后每次重新测试（会生成新的密钥）时，`hlvideo` wrapper 都会先自动修复新密钥。

## 注意

- 配对成功后**不要随便点「重新测试画面」或「移除视频接入」**：每次都会生成新的 video id/PIN/设备密钥，旧配对作废。
- 应用升级会覆盖 `/var/apps/mijialink/cmd/main` 和 `server/*`，需要按指南 5.4 节重新应用补丁。
- `hlkeyfix` 只处理家联 0.7.19 的配置格式；如果 macOS/iPhone 侧仍有别的报错，先看指南的排错章节。
- 家联 0.7.19 的 HomeKit 接入是纯视频，**声音、双向通话、安防录像** 暂不支持（应用界面「支持哪些视频功能？」也有注明）。

## 从源码构建 hlkeyfix

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' -o hlkeyfix hlkeyfix.go
```

## 许可

MIT License（见 [LICENSE](LICENSE)）。本项目和补丁与飞牛 fnOS、小米/米家、家联 HomeLink、Apple 均无官方关联，按现状提供，使用风险自负。
