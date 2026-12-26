# 到期清单 · Due

在电脑上录入，在手机上续期。打开就能知道最近哪件事要到期。无需注册、没有到期通知，可离线使用。

**1.0.3 本地验证版**　Web 和 Android 共用 Go 业务逻辑和 MyGo Native UI。可以离线录入、筛选、续期、统计、恢复备份，也能连接可选的 WebDAV。当前验证范围为本机受控服务与 Android 模拟器，暂缓无障碍，不上线。

[移动端样式验收](docs/evidence/mobile/index.html) · [桌面原型对照](docs/evidence/visual/index.html) · [实测结果与未覆盖项](docs/verification.md) · [配置、换机与故障恢复](docs/implementation.md)

## 本地运行

需要 Go 1.27.3、Python 3、zip 和 Bash。脚本按 go.mod 使用 MyGo v1.0.0-beta.16。首次构建需要下载依赖。

```sh
./build.sh web
python3 -m http.server 4187 --bind 127.0.0.1 --directory dist/web
```

访问 [本地网页](http://127.0.0.1:4187/)，待提示可离线打开后再断网。更换协议、主机名或端口会进入另一份浏览器存储。

Android 构建环境为 macOS、JDK 21、Android SDK 36、NDK 27.1.12297006。脚本默认使用 Android Studio 内置 JDK 和 ~/Library/Android/sdk，可通过 DUE_JDK 与 ANDROID_HOME 指定路径。

```sh
./build.sh android
adb -e install -r dist/android/due-1.0.3.apk
```

仅支持 arm64-v8a，最低 API 26。当前 APK 和 AAB 使用调试签名。构建结果位于 dist/Due-web.zip、dist/web/ 和 dist/android/。交付包在 dist 下运行 `shasum -a 256 -c SHA256SUMS` 校验，重建后需重新生成摘要。

## Android 桌面图标

进入「我的 → 外观 → 桌面图标」，点选海风蓝、青柠绿或晚霞粉。本机系统保留选择，不参与备份及同步。桌面可能延迟刷新或移除原快捷方式，可从应用列表重新添加。Web 保持海风蓝。

## Android 应用内更新

在「我的 → 关于与隐私 → 检查更新」查看 GitHub Release 日志并选择下载安装。首次发布前请先阅读[签名、发布与升级说明](docs/android-release.md)。本地构建已绑定 `anghunk/due`。仓库保持私有时，自动发布会跳过，应用无法匿名获取更新。

## 设计原图

![山野手记 · 电脑和手机首页](docs/Due-shanye.png)

## 从这里开始

1. [开发计划](docs/development-plan.md) · 目标、范围、6 个里程碑、24 项任务和投入
2. [产品需求](docs/requirements.md) · REQ-01 至 REQ-17，逐页说明字段、交互、异常与业务规则
3. [山野手记设计规范](docs/design.md) · 已选 A 风格、排版、色彩、响应式与文案
4. [技术设计与数据字典](docs/architecture.md) · 共用 Go 核心、MyGo 与两端平台适配
5. [WebDAV 同步与恢复](docs/sync-and-recovery.md) · SY-01 至 SY-12，配对、冲突、加密、换机与兼容性
6. [验收与发布](docs/acceptance.md) · 41 个验收场景、证据与回退要求

[已选首页](docs/Due-shanye.html) · [双端页面图册](docs/Due-screens.html)

图册用顶部下拉框或左右键切换 14 个页面与状态。示例数据只用于看布局。
