package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.ui.util.loc

data class ConversationDeleteCascadeNode(
    val id: String,
    val isSideQuestion: Boolean,
    val branchParentId: String?,
    val isWorking: Boolean,
)

data class ConversationDeleteCascadeImpact(
    val descendantIds: List<String> = emptyList(),
    val runningCount: Int = 0,
) {
    val totalCount: Int get() = descendantIds.size
    val hasSideBranches: Boolean get() = descendantIds.isNotEmpty()

    companion object {
        val NONE = ConversationDeleteCascadeImpact()
    }
}

fun computeConversationDeleteCascadeImpact(
    targetId: String,
    nodes: List<ConversationDeleteCascadeNode>,
): ConversationDeleteCascadeImpact {
    val rootId = targetId.trim()
    if (rootId.isEmpty() || nodes.isEmpty()) return ConversationDeleteCascadeImpact.NONE

    val childrenByParent = HashMap<String, MutableList<ConversationDeleteCascadeNode>>()
    for (node in nodes) {
        if (!node.isSideQuestion) continue
        val nodeId = node.id.trim()
        if (nodeId.isEmpty() || nodeId == rootId) continue
        val parentId = node.branchParentId?.trim().orEmpty()
        if (parentId.isEmpty()) continue
        childrenByParent.getOrPut(parentId) { mutableListOf() }.add(node)
    }

    if (!childrenByParent.containsKey(rootId)) return ConversationDeleteCascadeImpact.NONE

    val visited = HashSet<String>().apply { add(rootId) }
    val queue = ArrayDeque<String>().apply { add(rootId) }
    val descendantIds = mutableListOf<String>()
    var runningCount = 0

    while (queue.isNotEmpty()) {
        val current = queue.removeFirst()
        val children = childrenByParent[current] ?: continue
        for (child in children) {
            val childId = child.id.trim()
            if (childId.isEmpty() || !visited.add(childId)) continue
            descendantIds.add(childId)
            if (child.isWorking) {
                runningCount += 1
            }
            queue.addLast(childId)
        }
    }

    return ConversationDeleteCascadeImpact(
        descendantIds = descendantIds,
        runningCount = runningCount,
    )
}

fun computeConversationDeleteCascadeImpactForItems(
    targetId: String,
    items: List<ConversationItem>,
): ConversationDeleteCascadeImpact {
    val rootId = targetId.trim()
    if (rootId.isEmpty() || rootId.startsWith("local_draft_") || items.isEmpty()) {
        return ConversationDeleteCascadeImpact.NONE
    }
    return computeConversationDeleteCascadeImpact(
        targetId = rootId,
        nodes = items.map {
            ConversationDeleteCascadeNode(
                id = it.id,
                isSideQuestion = it.isSideQuestion,
                branchParentId = it.branchParentId,
                isWorking = it.isWorking,
            )
        },
    )
}

fun formatConversationDeleteConfirmBody(impact: ConversationDeleteCascadeImpact): String {
    if (!impact.hasSideBranches) {
        return "此操作将永久删除会话记录且无法撤销。".loc
    }
    if (impact.runningCount > 0) {
        if (impact.totalCount == 1) {
            return "该会话下有 1 个正在运行的 /btw 旁路分支将被一并永久删除，且无法撤销。".loc
        }
        return "该会话下有 %1\$d 个 /btw 旁路分支（含 %2\$d 个运行中）将被一并永久删除，且无法撤销。".loc(
            impact.totalCount,
            impact.runningCount,
        )
    }
    if (impact.totalCount == 1) {
        return "该会话下有 1 个 /btw 旁路分支将被一并永久删除，且无法撤销。".loc
    }
    return "该会话下有 %d 个 /btw 旁路分支将被一并永久删除，且无法撤销。".loc(impact.totalCount)
}
