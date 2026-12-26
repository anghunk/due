# GitHub Releases 与 Android 应用内更新

## 首次发布前

该流程适用于 GitHub.com 公开仓库、默认分支、arm64-v8a 直装 APK。请先确认源码和文档可公开。私有仓库会跳过发布，客户端不带 GitHub 令牌。首次上传前可先在仓库中配置 Actions，或在配置完成后到 Actions → Android Release → Run workflow 手动执行。

已有正式用户时必须沿用原来的签名密钥。如果只有调试版本，切换为不同签名的正式版前，先导出加密备份，单独保存密钥，并在另一台设备或隔离环境验证恢复。不同签名不能直接覆盖，卸载会删除本机数据。首次获取支持更新的正式 APK 需要从 Releases 手动安装。

如尚无正式密钥，可在可信电脑上执行以下命令，交互输入密码，妥善离线备份密钥和密码。不要将密钥、密码或 Base64 内容放进代码、日志或 Release。

```sh
keytool -genkeypair -keystore "$HOME/due-release.jks" -alias due -keyalg RSA -keysize 3072 -validity 10000
keytool -list -v -keystore "$HOME/due-release.jks" -alias due
# macOS 将 keystore 编码后复制到剪贴板，粘贴到对应 Secret 后清空剪贴板
base64 < "$HOME/due-release.jks" | tr -d '\n' | pbcopy
```

在仓库 Settings → Secrets and variables → Actions 中配置以下值。

| 类型 | 名称 | 内容 |
| --- | --- | --- |
| Secret | ANDROID_KEYSTORE_BASE64 | 完整签名库的 Base64 |
| Secret | ANDROID_STORE_PASSWORD | 签名库密码 |
| Secret | ANDROID_KEY_ALIAS | 密钥别名，如 due |
| Secret | ANDROID_KEY_PASSWORD | 可选，默认同签名库密码 |
| Variable | ANDROID_CERT_SHA256 | keytool 输出的证书 SHA256 指纹，保留或去掉冒号均可 |

仅让受信任的维护者修改默认分支和工作流，确保仓库策略允许工作流写入 Releases。正式签名仅用于工作流的 APK 签名步骤。签名失败、证书指纹不匹配或检测到 Android Debug 时会阻止发布。

## 日常发版

1. 修改 `mygo.json` 的 `version`，例如从 `1.0.2` 改为 `1.0.3`。使用三段数字，不加 v，次版本和补丁均为 0 至 99，禁止前导零。MyGo 用主版本 × 10000 + 次版本 × 100 + 补丁计算内部版本号。正式版可从 0.0.1 起发，后续版本应高于最新正式版。MyGo 会将 0.0.0 和 0.0.1 都映射为 1，因此禁止使用 0.0.0。旧调试版与正式版使用不同签名，迁移前请按上文备份。
2. 在 `CHANGELOG.md` 中用 `## 1.0.3` 作标题，下面写面向用户的简短纯文本列表。未找到对应章节时会使用上一正式标签以来最多 20 条非合并提交标题，首版取最近 20 条。避免将敏感信息写在提交标题中。
3. 将代码和以上改动一起推到默认分支。Actions 会比较已发布的稳定版 v 标签，无需手动打 tag。相同或更旧的版本跳过。若首次上传未触发或构建失败，可以在默认分支手动重跑。若曾中断上传，先检查是否已有同名草稿或重复标签。
4. 在 Releases 检查 `v1.0.3`、正文、`due-1.0.3.apk` 和 `due-1.0.3.apk.sha256`。发布后可直接编辑 Release 正文修改日志。已发布的 APK 请通过递增版本替换，避免复用旧标签。

## 更新和验证

工作流在临时工作区将仓库名写入 `android/repository.txt`。本地已配置 `anghunk/due`，重新构建后生效。仓库私有时客户端无法匿名读取 Release。清空该文件并重新构建可关闭更新请求。本机构建仍使用调试签名。

用户手动检查时访问 GitHub 最新正式 Release 接口，读取正文（最多展示 4000 字符）及同版本 APK 的下载地址、大小和 SHA-256。仅用户确认后下载，失败或取消可重新下载。下载上限 256 MiB。无摘要或摘要不匹配停止安装。宿主再检查包名、签名、版本名和内部版本号，最后由系统提示用户授权和确认。检查更新不使用 WebDAV，也不传事项数据。网络受限或 GitHub 限流时需稍后重试。

本地通过只读 Android 模拟器和隔离构建模拟 Release 接口，验证了 1.0.1 → 1.0.2 的系统覆盖安装、数据和外观保留、错误摘要拦截、取消及重试。该流程使用相同调试签名。真实工作流、正式签名、GitHub 下载链路和真机仍需在具备发布条件后验证。
