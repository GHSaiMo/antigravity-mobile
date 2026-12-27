import SwiftUI
import WidgetKit

@main
struct AgentActivityBundleLauncher {
    static func main() {
        if #available(iOS 18.0, *) {
            AgentActivityBundle18.main()
        } else {
            AgentActivityBundle17.main()
        }
    }
}

@available(iOS 18.0, *)
private struct AgentActivityBundle18: WidgetBundle {
    var body: some Widget {
        AgentActivityWidget()
        AudioRecordingActivityWidget()
        QuotaStatusWidget()
        AgentStatusWidget()
        PendingApprovalsControlWidget()
        NewChatControlWidget()
        ActiveSessionControlWidget()
        QuotaOverviewControlWidget()
        NotificationCenterControlWidget()
    }
}

private struct AgentActivityBundle17: WidgetBundle {
    var body: some Widget {
        AgentActivityWidgetLegacy()
        AudioRecordingActivityWidget()
        QuotaStatusWidget()
        AgentStatusWidget()
    }
}
