---
title: OTA 增量更新
description: 使用签名清单、试用启动与自动回滚发布纯 TSX 的 OTA 增量更新。
group: 签名包与 OTA
order: 50
---

只改动应用 TSX 代码的发布版本，可以通过签名 OTA 清单（`nsgopkg.Manifest`）下发签名 `.nsgopkg` 包，覆盖 iOS、Android、桌面端和 Web，无需更新原生二进制。

## 发布包并签署清单

1. 用 `nsgo tsx publish` 编译并签名 `.nsgopkg`。
2. 用 `nsgo tsx manifest` 生成并签署 OTA 清单（使用 `NSGO_ROOT_KEY`，或使用 `NSGO_RELEASE_KEY` 配合 `-cert`）。
3. 用 `nsgo tsx verify-manifest` 校验清单：

```sh
NSGO_RELEASE_KEY=<发布私钥> nsgo tsx publish -cert release.cert .
NSGO_RELEASE_KEY=<发布私钥> nsgo tsx manifest -cert release.cert \
  -url https://updates.example.com/App-1.0.2.nsgopkg \
  -channel stable -out ota-manifest.json dist/App-1.0.2.nsgopkg
nsgo tsx verify-manifest -root <根公钥> ota-manifest.json
```

将 `.nsgopkg` 文件与 `ota-manifest.json` 托管在 HTTPS 上。

## 在宿主应用中启用 OTA

用 `ota.AppWithConfig`（或先调用 `ota.Open` 再传给 `ota.App`）包装 `compiler.App`：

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

### 配置选项

| `ota.Config` 字段 | 作用 |
| --- | --- |
| `AppID` | 清单与包必须匹配的 `nsgopkg.App.ID` |
| `BuiltinBuild` | 应用内置 bundle 的构建号；`Build <= BuiltinBuild` 的包会被跳过并退休 |
| `Roots` | 受信任的 Ed25519 根公钥列表 |
| `ManifestURL` | 签名 OTA 清单 JSON 的 HTTPS 地址 |
| `RevocationsURL` | 可选的签名吊销列表 HTTPS 地址 |
| `Channel` | 非空时要求清单的发布通道与之匹配 |
| `RequireFreshRevocations` | 透传给 `nsgopkg.Trust.RequireFreshRevocations` |
| `MaxManifestSize`、`MaxPackageSize` | 下载大小上限（默认分别为 `1 MiB` 与 `64 MiB`） |

| `ota.AppOptions` 字段 | 作用 |
| --- | --- |
| `Sandbox` | 运行 OTA 包的沙盒配置；`Grant` 限定最高权限（未设置时默认为空权限） |
| `CheckOnStart` | 启动时在后台执行 `CheckAndInstall` |
| `ManualHealthConfirm` | 关闭首帧自动健康确认，改由宿主显式调用 `Client.ConfirmHealthy` |
| `OnLaunch`、`OnUpdateInstalled`、`OnCheckError`、`OnTrialFailed`、`OnOpenError` | 在引擎 goroutine 上运行的生命周期回调 |

## 试用启动与自动回滚

OTA 更新绝不会热替换正在运行的进程：

1. **下载与暂存。** `CheckAndInstall` 通过 `nsgopkg.Trust` 校验清单与 `.nsgopkg`（签名、证书、吊销列表、最低运行时版本、通道、应用 ID 与单调递增构建号），并原子写入 `pending` 槽位。
2. **下次启动进入试用。** 下次启动时，`Prepare` 将 `pending` 晋升为 `trial`，并在 `core.Catch` 保护下的 `tsx.View` 中运行新包。
3. **健康确认。** 首帧成功挂载后（若设置了 `ManualHealthConfirm`，则在宿主调用 `Client.ConfirmHealthy` 后），试用包晋升为 `current`，并调用 `Trust.Accept` 提高最低接受构建号水位。
4. **自动回滚。** 若试用包在确认前加载抛错或进程崩溃，客户端会自动回退到上一个 `current` 包或内置 bundle，并记录该坏包的 SHA-256，后续检查将跳过它。
5. **原生版本升级。** 当发布的新原生二进制的 `BuiltinBuild` 大于等于已存储的 OTA 构建号时，旧 OTA 槽位会自动退休。
