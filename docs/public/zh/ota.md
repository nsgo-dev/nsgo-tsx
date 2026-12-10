---
title: OTA 增量更新
description: 使用签名清单、试用启动与自动回滚发布纯 TSX 的 OTA 增量更新。
group: 签名包与 OTA
order: 50
---

仅改动 TSX 的版本可通过签名 `.nsgopkg` 包与签名 OTA 清单（`nsgopkg.Manifest`）推送到 iOS、Android、桌面端与 Web，无需重新发布原生二进制。

## 发布包并签发清单

1. 用 `nsgo tsx publish` 构建并签名 `.nsgopkg`。
2. 用 `nsgo tsx manifest` 签发 OTA 清单（使用 `NSGO_ROOT_KEY`，或 `NSGO_RELEASE_KEY` 配合 `-cert`）。
3. 校验清单无误后，将两个文件一并托管到 HTTPS：

```sh
NSGO_RELEASE_KEY=<release secret> nsgo tsx publish -cert release.cert .
NSGO_RELEASE_KEY=<release secret> nsgo tsx manifest -cert release.cert \
  -url https://updates.example.com/App-1.0.2.nsgopkg \
  -channel stable -out ota-manifest.json dist/App-1.0.2.nsgopkg
nsgo tsx verify-manifest -root <root public> ota-manifest.json
```

## 在宿主应用中启用 OTA

用 `ota.AppWithConfig` 包裹 `compiler.App`（或用 `ota.Open` 打开客户端后传给 `ota.App`）：

```go
package main

import (
	"crypto/ed25519"
	"embed"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/ota"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
)

//go:embed *.tsx nsgo.yaml
var src embed.FS

func main() {
	nsgo.Run(ota.AppWithConfig(compiler.App(src, "App.tsx"), ota.Config{
		AppID:        "com.example.app",
		BuiltinBuild: 1,
		Roots:        []ed25519.PublicKey{rootKey},
		ManifestURL:  "https://updates.example.com/ota-manifest.json",
		Channel:      "stable",
	}, ota.AppOptions{
		CheckOnStart: true,
		Sandbox:      tsx.Sandbox{Grant: &hostCaps},
	}))
}
```

### 配置参考

| `ota.Config` 字段 | 用途 |
| --- | --- |
| `AppID` | 期望匹配的清单与包 `nsgopkg.App.ID` |
| `BuiltinBuild` | 内置包的构建号；`Build <= BuiltinBuild` 的更新包会被跳过并退役 |
| `Roots` | 受信任的 Ed25519 根公钥列表 |
| `ManifestURL` | 签名 OTA 清单 JSON 的 HTTPS 地址 |
| `RevocationsURL` | 可选的签名撤销列表 HTTPS 地址 |
| `Channel` | 非空时要求清单匹配该发布通道 |
| `RequireFreshRevocations` | 透传给 `nsgopkg.Trust.RequireFreshRevocations` |
| `MaxManifestSize`、`MaxPackageSize` | 下载体积上限（默认 `1 MiB` 与 `64 MiB`） |

| `ota.AppOptions` 字段 | 用途 |
| --- | --- |
| `Sandbox` | 应用于 OTA 包的沙盒；`Grant` 限定最大权限（未设置时默认为空权限） |
| `CheckOnStart` | 启动时在后台运行 `CheckAndInstall` |
| `ManualHealthConfirm` | 关闭首帧自动确认，改由宿主显式调用 `Client.ConfirmHealthy` |
| `OnLaunch`、`OnUpdateInstalled`、`OnCheckError`、`OnTrialFailed`、`OnOpenError` | 在引擎 goroutine 上触发的生命周期钩子 |

## 试用启动与自动回滚流程

OTA 更新绝不会热替换正在运行的进程：

1. **下载与暂存。** `CheckAndInstall` 使用 `nsgopkg.Trust` 校验清单与 `.nsgopkg`（签名、证书、撤销列表、最低运行时版本、通道、应用 ID 与单调递增构建号），并原子写入 `pending` 槽位。
2. **下次启动试用。** 下次启动时，`Prepare` 将 `pending` 切换为 `trial`，并在 `core.Catch` 中用 `tsx.View` 运行新包。
3. **健康确认。** 首帧挂载完成（或调用 `Client.ConfirmHealthy`）后，`trial` 晋升为 `current`，`Trust.Accept` 随之抬高最低可接受构建号。
4. **自动回滚。** 若试用包加载抛错或在确认前崩溃，客户端会自动回滚至上一个 `current` 包或内置包，并记录坏包的 SHA-256 以便后续跳过。
5. **原生升级退役。** 当发布的新版原生应用 `BuiltinBuild` 大于或等于已存 OTA 构建号时，旧的 OTA 槽位会自动退役。
