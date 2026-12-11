import SwiftUI
import WidgetKit

@main
struct AgentActivityBundleLauncher {
    static func main() {
        if #available(iOS 18.0, *) {
            AgentActivityBundle18.main()
        } else if #available(iOS 16.1, *) {
            AgentActivityBundle16_1.main()
        } else {
            AgentActivityBundle16_0.main()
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
    }
}

@available(iOS 16.1, *)
private struct AgentActivityBundle16_1: WidgetBundle {
    var body: some Widget {
        AgentActivityWidgetLegacy()
        AudioRecordingActivityWidget()
        QuotaStatusWidget()
        AgentStatusWidget()
    }
}

private struct AgentActivityBundle16_0: WidgetBundle {
    var body: some Widget {
        QuotaStatusWidget()
        AgentStatusWidget()
    }
}
