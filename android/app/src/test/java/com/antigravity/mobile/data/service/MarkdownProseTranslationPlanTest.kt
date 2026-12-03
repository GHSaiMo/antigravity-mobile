package com.antigravity.mobile.data.service

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MarkdownProseTranslationPlanTest {

    private val zhHansTarget = DeviceTitleTargetLanguage(
        kind = DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE,
        bcp47Tag = "zh-Hans",
        englishDisplayName = "Simplified Chinese"
    )

    private val englishTarget = DeviceTitleTargetLanguage(
        kind = DeviceTitleTargetLanguage.Kind.ENGLISH,
        bcp47Tag = "en",
        englishDisplayName = "English"
    )

    @Test
    fun `fenced code blocks and mermaid blocks are preserved verbatim while surrounding prose translates`() {
        val md = """
            ## Architecture Overview
            This service routes requests to the closest healthy relay.

            ```kotlin
            fun routeRequest(host: String): String {
                // Keep all English comments inside code blocks untouched
                return "https://" + host
            }
            ```

            ```mermaid
            graph TD
              Client[Mobile Client] --> Relay[Edge Relay]
            ```

            ~~~bash
            echo "Running verification suite"
            ~~~

            Deployment completed without errors.
        """.trimIndent()

        val plan = MarkdownProseTranslationPlan.build(md, target = zhHansTarget)
        assertEquals(
            listOf(
                "Architecture Overview",
                "This service routes requests to the closest healthy relay.",
                "Deployment completed without errors."
            ),
            plan.items.map { it.text }
        )

        val resolved = mapOf(
            plan.items[0].id to "架构总览",
            plan.items[1].id to "该服务将请求路由至最近的健康中继节点。",
            plan.items[2].id to "部署已完成，无任何错误。"
        )
        val reconstructed = plan.apply(resolved)
        val expected = """
            ## 架构总览
            该服务将请求路由至最近的健康中继节点。

            ```kotlin
            fun routeRequest(host: String): String {
                // Keep all English comments inside code blocks untouched
                return "https://" + host
            }
            ```

            ```mermaid
            graph TD
              Client[Mobile Client] --> Relay[Edge Relay]
            ```

            ~~~bash
            echo "Running verification suite"
            ~~~

            部署已完成，无任何错误。
        """.trimIndent()
        assertEquals(expected, reconstructed)
    }

    @Test
    fun `markdown tables are preserved verbatim alongside translated prose`() {
        val md = """
            Summary of benchmark results:

            | Region | Latency | Status |
            | --- | ---: | :---: |
            | Tokyo | 28 ms | Healthy |
            | Frankfurt | 42 ms | Healthy |

            All regions passed the health check.
        """.trimIndent()

        val plan = MarkdownProseTranslationPlan.build(md, target = zhHansTarget)
        assertEquals(
            listOf(
                "Summary of benchmark results:",
                "All regions passed the health check."
            ),
            plan.items.map { it.text }
        )

        val reconstructed = plan.apply(
            mapOf(
                plan.items[0].id to "基准测试结果汇总：",
                plan.items[1].id to "所有区域均通过健康检查。"
            )
        )
        val expected = """
            基准测试结果汇总：

            | Region | Latency | Status |
            | --- | ---: | :---: |
            | Tokyo | 28 ms | Healthy |
            | Frankfurt | 42 ms | Healthy |

            所有区域均通过健康检查。
        """.trimIndent()
        assertEquals(expected, reconstructed)
    }

    @Test
    fun `display latex math blocks single-line and multi-line are preserved verbatim`() {
        val md = """
            We compute the energy objective as follows:
            ${"$$"} E = mc^2 ${"$$"}

            ${"$$"}
            \mathcal{L}(\theta) = \frac{1}{N} \sum_{i=1}^{N} (y_i - \hat{y}_i)^2
            ${"$$"}

            \[
            A = \begin{bmatrix} 1 & 0 \\ 0 & 1 \end{bmatrix}
            \]

            Convergence is guaranteed under convex assumptions.
        """.trimIndent()

        val plan = MarkdownProseTranslationPlan.build(md, target = zhHansTarget)
        assertEquals(
            listOf(
                "We compute the energy objective as follows:",
                "Convergence is guaranteed under convex assumptions."
            ),
            plan.items.map { it.text }
        )

        val reconstructed = plan.apply(
            mapOf(
                plan.items[0].id to "我们按如下方式计算能量目标函数：",
                plan.items[1].id to "在凸假设下可保证收敛。"
            )
        )
        assertTrue(reconstructed!!.contains("\$\$ E = mc^2 \$\$"))
        assertTrue(reconstructed.contains("""\mathcal{L}(\theta) = \frac{1}{N} \sum_{i=1}^{N} (y_i - \hat{y}_i)^2"""))
        assertTrue(reconstructed.contains("""A = \begin{bmatrix} 1 & 0 \\ 0 & 1 \end{bmatrix}"""))
        assertTrue(reconstructed.startsWith("我们按如下方式计算能量目标函数："))
        assertTrue(reconstructed.endsWith("在凸假设下可保证收敛。"))
    }

    @Test
    fun `prose reconstruction preserves headings lists checkboxes blockquotes and skips urls paths rules and images`() {
        val md = """
            > Important release note for all mobile clients
            - [x] Verify unit test suite passes
            - [ ] Upload signed release artifacts
            1. First step checks connectivity
            https://multigravity.app/docs/release
            /Users/dev/project/src/Main.kt
            ![architecture](https://multigravity.app/diagram.png)
            ---
            已经是纯中文内容，不需要重复翻译。
        """.trimIndent()

        val plan = MarkdownProseTranslationPlan.build(md, target = zhHansTarget)
        assertEquals(
            listOf(
                "Important release note for all mobile clients",
                "Verify unit test suite passes",
                "Upload signed release artifacts",
                "First step checks connectivity"
            ),
            plan.items.map { it.text }
        )

        val reconstructed = plan.apply(
            mapOf(
                plan.items[0].id to "面向所有移动端的重要发布说明",
                plan.items[1].id to "确认单元测试全部通过",
                // Leave item[2] unresolved to verify graceful fallback to original line
                plan.items[3].id to "第一步检查连接性"
            )
        )
        val expected = """
            > 面向所有移动端的重要发布说明
            - [x] 确认单元测试全部通过
            - [ ] Upload signed release artifacts
            1. 第一步检查连接性
            https://multigravity.app/docs/release
            /Users/dev/project/src/Main.kt
            ![architecture](https://multigravity.app/diagram.png)
            ---
            已经是纯中文内容，不需要重复翻译。
        """.trimIndent()
        assertEquals(expected, reconstructed)
    }

    @Test
    fun `english target language skips all translation items and empty map applies to null`() {
        val md = "This is an English paragraph."
        val enPlan = MarkdownProseTranslationPlan.build(md, target = englishTarget)
        assertTrue(enPlan.items.isEmpty())
        assertNull(enPlan.apply(mapOf("ln_0" to "ignored")))

        val zhPlan = MarkdownProseTranslationPlan.build(md, target = zhHansTarget)
        assertEquals(1, zhPlan.items.size)
        assertNull(zhPlan.apply(emptyMap()))
    }
}
