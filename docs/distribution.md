# Release channels and documentation checks / 发布通道与文档校验

[Documentation / 文档中心](README.md) · [Security](../SECURITY.md) · [Privacy](../PRIVACY.md)

## Choose a channel / 选择通道

| Source / 来源 | Installation and updates / 安装与更新 |
| --- | --- |
| [Stable / 正式版](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) | Direct APK, macOS Intel / Apple Silicon / Universal, Linux x86_64 / ARM64, Windows x64 and `checksums.txt`. NAS hosts need the matching Linux CPU and runtime. |
| [Rolling Beta / 滚动测试版](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) | Read the versioned APK name, `version.txt` and current Assets. The `beta` tag moves. Its original creation date and a checkout of `main` are insufficient to identify a published build. |
| [Homebrew](https://github.com/GHSaiMo/homebrew-tap/blob/main/Formula/mgy.rb) | Optional (macOS / Linux): `brew install GHSaiMo/tap/mgy` → `brew upgrade mgy`. Check the formula version and all four archive hashes. |
| [WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity) | Windows x64 default: [PowerShell](../scripts/install.ps1) or the stable ZIP. Optional WinGet package (`GHSaiMo.Multigravity`, merged in [#521897](https://github.com/microsoft/winget-pkgs/pull/521897)): `winget install GHSaiMo.Multigravity` → `winget upgrade GHSaiMo.Multigravity`. |
| [App Store](https://apps.apple.com/app/id6835508934) / [TestFlight](https://testflight.apple.com/join/YM7f4aSK) | Store availability varies by storefront. TestFlight builds vary by group. Self-signing is possible only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs notifications and remote Live Activity updates. |
| [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) / Direct | `com.ghsaimo.multigravity` updates through Play. `com.antigravity.mobile` includes the in-app updater. Beta APKs use Direct. Back up before migrating legacy Direct v1.2.6 and earlier builds with an incompatible signature. |

以正式版链接和本次附件为准。不要从主分支、旧的本地 `beta` 标签或搜索缓存推断当前发布版本。独立安装用 `mgy update` 升级到更新的正式版，`mgy update --beta` 获取测试版；Homebrew 用户用 `brew upgrade mgy`，WinGet 用户用 `winget upgrade GHSaiMo.Multigravity`。高版本 Beta 不会自动降级。回退前先备份并核对配置兼容性。商店按地区核对，TestFlight 以测试组实际可用构建为准。WinGet 新版本合并后需等待微软 Publish Pipeline 刷新索引（通常数十分钟至约 1.5 小时）。

## Reproduce the checks / 复现校验

From the repository root, run the same offline checks as the documentation job. These use Python 3.9+ and Bash. The installer test stops before platform detection and filesystem changes.

```bash
python3 scripts/check-docs.py
python3 scripts/test-install-docs.py -v
python3 scripts/test-docs.py -v
```

To verify both checkouts before publishing, pass the local [website repository](https://github.com/GHSaiMo/Multigravity) to the checker. It compares the stable version, store links, Google review date, setup instructions and digest, plus the IPA, push, upload and account guidance in all 20 languages. The website check reads local files only.

```bash
python3 scripts/check-docs.py --website ../Multigravity
```

[distribution.json](distribution.json) records the stable tag, rolling channel, languages, platform minimums, store links and date of the last upstream comparison. Update it with the current sections in the 20 READMEs, five sets of deployment guides and release notes. Historical screenshots, minimum-version requirements and dated RPC observations retain their original versions. Keep [the setup guide](../skills/multigravity-setup/SKILL.md) identical to both website copies, including the SHA-256 entry in the website’s agent skill index.

[发布流程](../.github/workflows/release.yml)在清理上一批滚动附件前，先核对本次文件名、版本标记和每项 SHA-256。上传后再对比 GitHub 的渠道、上传状态、大小和摘要。校验器只读，遇到已确认的不一致时会报错。暂时无法读取外部渠道时显示未知，人工复核后再宣布可用。已发布正式资产的哈希会被包管理器引用，修正文案不需要重建标签。

For a read-only public channel audit, run the following command. An optional `GH_TOKEN` is sent only to GitHub's API. Check the [Apple listing](https://apps.apple.com/app/id6835508934) and [Google Play listing](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) in the relevant storefronts. Confirm the version and rollout in the store console when public pages omit details. On Windows, you can verify live WinGet index availability with `winget show --id GHSaiMo.Multigravity --exact --source winget`.

```bash
python3 scripts/release_assets.py --channels
```

## Before changing comparisons / 更新对比前

Read Google's [mobile requirements](https://antigravity.google/docs/mobile/overview/), [workflows](https://antigravity.google/docs/mobile/workflows/), [Remote Control](https://antigravity.google/docs/remote-control/) and [settings](https://antigravity.google/docs/settings/). Verify each claim, record the review date and align the website's visible FAQs, FAQPage structured data and Markdown. Compare native apps separately from Web. Keep region, account and organization policy limits scoped to the affected client.

对照 [RPC 快照](../internal/proxy/testdata/ls_rpc_methods.txt) 与[实测说明](ls_rpc_integration_notes.md)核对版本和方法数。方法名相同无法证明字段、权限或运行时行为一致。修改隐私承诺前，请分别核对普通配对、中继内容、可选切号、推送和外部模型路径。
