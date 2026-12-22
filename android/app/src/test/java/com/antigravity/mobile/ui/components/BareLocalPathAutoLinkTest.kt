package com.antigravity.mobile.ui.components

import org.junit.Assert.assertEquals
import org.junit.Test

class BareLocalPathAutoLinkTest {

    @Test
    fun `auto-links bare POSIX, tilde, and Windows previewable file paths`() {
        assertEquals(
            "Report saved to [/Users/alice/Downloads/report.pdf](file:///Users/alice/Downloads/report.pdf).",
            autoLinkBareLocalPaths("Report saved to /Users/alice/Downloads/report.pdf.")
        )
        assertEquals(
            "详见：[~/Desktop/季度复盘.md](file://~/Desktop/%E5%AD%A3%E5%BA%A6%E5%A4%8D%E7%9B%98.md)，请查收！",
            autoLinkBareLocalPaths("详见：~/Desktop/季度复盘.md，请查收！")
        )
        assertEquals(
            "输出图（[/tmp/chart(1).png](file:///tmp/chart%281%29.png)）已完成",
            autoLinkBareLocalPaths("输出图（/tmp/chart(1).png）已完成")
        )
        assertEquals(
            "Windows 导出: [C:\\Users\\Alice\\Desktop\\demo.mp4](file:///C:/Users/Alice/Desktop/demo.mp4)",
            autoLinkBareLocalPaths("Windows 导出: C:\\Users\\Alice\\Desktop\\demo.mp4")
        )
        assertEquals(
            "Forward slash win: [D:/work/slides.pptx](file:///D:/work/slides.pptx)",
            autoLinkBareLocalPaths("Forward slash win: D:/work/slides.pptx")
        )
    }

    @Test
    fun `handles bold wrappers, parens, and line suffixes cleanly`() {
        assertEquals(
            "请查看 **[/Users/alice/notes.md:42](file:///Users/alice/notes.md)**",
            autoLinkBareLocalPaths("请查看 **/Users/alice/notes.md:42**")
        )
        assertEquals(
            "(见 [/var/log/app.log](file:///var/log/app.log))",
            autoLinkBareLocalPaths("(见 /var/log/app.log)")
        )
    }

    @Test
    fun `skips code spans, existing markdown links, images, and URLs`() {
        val inCode = "Run `open /Users/alice/report.pdf` in terminal"
        assertEquals(inCode, autoLinkBareLocalPaths(inCode))

        val existingLink = "See [Report](file:///Users/alice/report.pdf) now"
        assertEquals(existingLink, autoLinkBareLocalPaths(existingLink))

        val existingImg = "Preview ![chart](/tmp/chart.png) here"
        assertEquals(existingImg, autoLinkBareLocalPaths(existingImg))

        val bareUrl = "Open https://example.com/Users/alice/report.pdf or file:///tmp/chart.png"
        assertEquals(bareUrl, autoLinkBareLocalPaths(bareUrl))

        val angleUrl = "Link <file:///Users/alice/report.pdf> ok"
        assertEquals(angleUrl, autoLinkBareLocalPaths(angleUrl))
    }

    @Test
    fun `never links scripts, API routes, relative paths, or extensionless dirs`() {
        val scriptPath = "Edited /Users/alice/project/main.go and /tmp/run.py and /Users/alice/app.ts"
        assertEquals(scriptPath, autoLinkBareLocalPaths(scriptPath))

        val apiRoutes = "Call /api/v1/report.pdf or relative docs/report.pdf"
        assertEquals(apiRoutes, autoLinkBareLocalPaths(apiRoutes))

        val dirPath = "Directory /Users/alice/Downloads and /tmp/out"
        assertEquals(dirPath, autoLinkBareLocalPaths(dirPath))

        val dotOnly = "Hidden /tmp/.pdf should not link"
        assertEquals(dotOnly, autoLinkBareLocalPaths(dotOnly))

        val sensitivePaths = "Never link /Users/alice/secrets.yaml or ~/.ssh/config.conf or /Users/alice/.multigravity/app.conf"
        assertEquals(sensitivePaths, autoLinkBareLocalPaths(sensitivePaths))
    }

    @Test
    fun `auto-links common safe config and profile paths such as conf yaml ini toml ovpn`() {
        assertEquals(
            "配置已生成：[/Users/rewarding/Downloads/claude_shadowrocket_v2.conf](file:///Users/rewarding/Downloads/claude_shadowrocket_v2.conf)",
            autoLinkBareLocalPaths("配置已生成：/Users/rewarding/Downloads/claude_shadowrocket_v2.conf")
        )
        assertEquals(
            "VPN: [~/Downloads/office.ovpn](file://~/Downloads/office.ovpn) and [/tmp/app.yaml](file:///tmp/app.yaml)",
            autoLinkBareLocalPaths("VPN: ~/Downloads/office.ovpn and /tmp/app.yaml")
        )
    }

    @Test
    fun `auto-links installers, archives, CAD, disk images, and datasets while blocking sensitive db paths`() {
        assertEquals(
            "安装包：[/Users/alice/Downloads/pinduoduo_8.6.0.apk](file:///Users/alice/Downloads/pinduoduo_8.6.0.apk)",
            autoLinkBareLocalPaths("安装包：/Users/alice/Downloads/pinduoduo_8.6.0.apk")
        )
        assertEquals(
            "镜像：[~/Downloads/Multigravity.dmg](file://~/Downloads/Multigravity.dmg) 与 [/tmp/backup.7z](file:///tmp/backup.7z) 及 [/tmp/disk.img](file:///tmp/disk.img)",
            autoLinkBareLocalPaths("镜像：~/Downloads/Multigravity.dmg 与 /tmp/backup.7z 及 /tmp/disk.img")
        )
        assertEquals(
            "图纸：[/Users/alice/cad/plan.dwg](file:///Users/alice/cad/plan.dwg) 数据：[/tmp/metrics.parquet](file:///tmp/metrics.parquet)",
            autoLinkBareLocalPaths("图纸：/Users/alice/cad/plan.dwg 数据：/tmp/metrics.parquet")
        )
        val blocked = "Keep /Users/alice/credentials.db and /tmp/evil.lnk unlinked"
        assertEquals(blocked, autoLinkBareLocalPaths(blocked))
    }
}
