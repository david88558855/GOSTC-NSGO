# GOSTC 客户端

基于 Frp 的内网穿透客户端，提供两个图形界面客户端：

- **Android ARM64**（APK）
- **Windows x64**（GUI，托盘常驻）

管理端地址与密钥在「添加服务」里填写，支持三种服务类型：客户端、私有隧道、P2P 隧道。

## 功能

- 添加 / 编辑 / 删除服务，支持三种服务类型
- 服务运行开关（列表卡片上直接切换）
- 使用 TLS（走 https / wss；关闭走 http / ws）；管理端使用自签证书时按免配置证书处理
- 查看运行日志（关键字过滤、只看异常、复制、清空）
- 设置：日志级别、平台运行方式（Android 后台保活 / Windows 开机自启）

## 构建

需要 Go 1.27.5 与对应版本的 NSGo（`client/go.mod` 里已 pin）。

```shell
cd client

# Android ARM64 APK
cd androidapp && nsgo build -target android_arm64

# Windows x64 GUI（托盘模式）
cd ../winapp && nsgo build -target windows_x64
```

命令行客户端（可选）：

```shell
cd client
go build -ldflags "-s -w" -o gostc ./cli/
```

## 使用

- 客户端需要填写管理端地址和密钥；密钥在管理端生成。
- 「App 启动后自动运行」打开后，应用启动时自动连接该服务。
- Windows 端支持托盘常驻与开机自启；Android 端支持后台保活。

## 目录结构

```text
-- client
   -- appui         // 安卓与 Windows 共用的界面与后端桥接
   -- androidapp    // 安卓 ARM64 入口与打包配置
   -- winapp        // Windows x64 GUI 入口与打包配置
   -- cli           // 命令行客户端
   -- internal      // 连接、服务与配置拉取
   -- webui         // 本地 web 管理界面（可选）
```

## 说明

- 管理端地址支持 `http://` / `https://` 前缀，带前缀会自动识别协议。
- 管理端使用自签证书（TLS 免配置）时，客户端连接与配置拉取按统一的免配置信任策略处理。
