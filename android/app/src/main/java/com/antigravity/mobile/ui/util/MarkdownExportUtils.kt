package com.antigravity.mobile.ui.util

import com.antigravity.mobile.ui.util.loc
import android.content.Context
import android.content.Intent
import androidx.core.content.FileProvider
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File

/** 把导出的 Markdown 写入 cache 并调起系统分享（可存到「文件」、发给微信/邮件等）。 */
object MarkdownExportUtils {
    private const val DIR_NAME = "exports"
    private val GENERIC_TITLES = setOf(
        "新对话", "新会话", "会话", "会话详情",
        "New Chat", "New Conversation", "Conversation", "Conversation Details"
    )

    /** 规范化单条消息的 Markdown 文本：去除首尾空白并补齐结尾换行，原样保留标题、表格、代码块与公式。 */
    internal fun prepareMessageMarkdown(markdown: String): String {
        val trimmed = markdown.trim()
        if (trimmed.isEmpty()) return ""
        return "$trimmed\n"
    }

    /** 优先取非占位的会话标题；若标题为空或通用占位名，则提取正文首条非空标题/文本行。 */
    internal fun preferredTitle(sessionTitle: String, markdown: String): String {
        val trimmedTitle = sessionTitle.trim()
        if (trimmedTitle.isNotEmpty() && trimmedTitle !in GENERIC_TITLES) {
            return trimmedTitle
        }
        var inCodeFence = false
        for (rawLine in markdown.lineSequence()) {
            val line = rawLine.trim()
            if (line.startsWith("```") || line.startsWith("~~~")) {
                inCodeFence = !inCodeFence
                continue
            }
            if (inCodeFence || line.isEmpty()) continue
            if (line.all { it == '-' || it == '*' || it == '_' || it == '=' }) continue
            val candidate = line
                .trimStart('#', '>', '-', '*', '+', ' ', '\t')
                .replace("**", "")
                .replace("__", "")
                .replace("`", "")
                .trim()
            if (candidate.isNotEmpty()) return candidate
        }
        return ""
    }

    /** 文件名：去掉路径与保留字符，限制长度，空标题回退到固定名。 */
    internal fun safeFileName(title: String): String {
        val cleaned = title
            .replace(Regex("[\\\\/:*?\"<>|\\p{Cntrl}]"), " ")
            .replace(Regex("\\s+"), " ")
            .trim()
            .take(60)
            .trim('.', ' ')
        return cleaned.ifEmpty { "conversation" }
    }

    suspend fun shareMarkdown(context: Context, title: String, markdown: String) {
        val resolvedTitle = preferredTitle(title, markdown)
        val uri = withContext(Dispatchers.IO) {
            val dir = File(context.cacheDir, DIR_NAME).apply { mkdirs() }
            // 清掉旧导出，避免 cache 无限增长
            dir.listFiles()?.filter { it.isFile }?.forEach { it.delete() }
            val file = File(dir, "${safeFileName(resolvedTitle)}.md")
            file.writeText(markdown, Charsets.UTF_8)
            FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file)
        }
        withContext(Dispatchers.Main) {
            val intent = Intent(Intent.ACTION_SEND).apply {
                type = "text/markdown"
                putExtra(Intent.EXTRA_STREAM, uri)
                putExtra(Intent.EXTRA_SUBJECT, resolvedTitle.ifEmpty { title })
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
            context.startActivity(
                Intent.createChooser(intent, "导出 Markdown".loc).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            )
        }
    }
}
