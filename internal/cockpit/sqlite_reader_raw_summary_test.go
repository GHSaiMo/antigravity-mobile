package cockpit

import (
	"encoding/hex"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
)

func encodeProtoVarint(v uint64) []byte {
	var out []byte
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			b |= 0x80
		}
		out = append(out, b)
		if v == 0 {
			break
		}
	}
	return out
}

func encodeProtoVarintField(fn uint64, v uint64) []byte {
	var out []byte
	out = append(out, encodeProtoVarint((fn<<3)|0)...)
	out = append(out, encodeProtoVarint(v)...)
	return out
}

func encodeProtoBytesField(fn uint64, data []byte) []byte {
	var out []byte
	out = append(out, encodeProtoVarint((fn<<3)|2)...)
	out = append(out, encodeProtoVarint(uint64(len(data)))...)
	out = append(out, data...)
	return out
}

func TestReadConversationSummariesPureGo_ParsesRawSummaryVisibilityHints(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}

	// Build authentic CascadeTrajectorySummary protobuf blobs matching Antigravity 2.43 schema:
	// 1. run_workflow hidden task: hide_from_conversation_list=true, tool source, agent_script, interaction_mode=2
	srcMetaHidden := append(
		encodeProtoBytesField(1, encodeProtoBytesField(1, []byte("root-parent"))),
		encodeProtoVarintField(3, 1)...,
	)
	trajMetaHidden := append(encodeProtoBytesField(4, encodeProtoBytesField(1, []byte("self"))),
		encodeProtoBytesField(6, []byte("root-parent"))...)
	trajMetaHidden = append(trajMetaHidden, encodeProtoBytesField(12, srcMetaHidden)...)
	trajMetaHidden = append(trajMetaHidden, encodeProtoVarintField(25, 2)...)
	rawHidden := encodeProtoBytesField(17, trajMetaHidden)

	// 2. One-shot CLI print task (`agy -p`): source=17(CLI), project_id="default-cli-project",
	//    cli_invocation_mode=1(PRINT), interaction_mode=2(NON_INTERACTIVE)
	srcMetaPrint := encodeProtoVarintField(11, 1)
	trajMetaPrint := append(encodeProtoBytesField(12, srcMetaPrint),
		encodeProtoBytesField(18, []byte("default-cli-project"))...)
	trajMetaPrint = append(trajMetaPrint, encodeProtoVarintField(25, 2)...)
	rawCLIPrint := append(encodeProtoBytesField(17, trajMetaPrint), encodeProtoVarintField(20, 17)...)

	// 3. Normal scheduled task (sidecar + interaction_mode=1 INTERACTIVE, no hide)
	srcMetaSidecar := encodeProtoBytesField(2, []byte("sched-sidecar"))
	trajMetaSidecar := append(encodeProtoBytesField(12, srcMetaSidecar), encodeProtoVarintField(25, 1)...)
	rawScheduled := encodeProtoBytesField(17, trajMetaSidecar)

	// 4. Side question (/btw, trajectory_type=22) must never be flagged hidden/subagent
	rawSideQ := append(encodeProtoBytesField(17, encodeProtoBytesField(12, encodeProtoVarintField(3, 1))),
		encodeProtoVarintField(22, 22)...)

	dbPath := filepath.Join(t.TempDir(), "conversation_summaries.db")
	sql := fmt.Sprintf(`
CREATE TABLE conversation_summaries (
	conversation_id TEXT PRIMARY KEY,
	title TEXT NOT NULL DEFAULT '',
	preview TEXT NOT NULL DEFAULT '',
	step_count INTEGER NOT NULL DEFAULT 0,
	last_modified_time DATETIME NOT NULL,
	workspace_uris TEXT NOT NULL DEFAULT '[]',
	status TEXT NOT NULL DEFAULT '',
	source TEXT NOT NULL DEFAULT '',
	project_id TEXT NOT NULL DEFAULT '',
	agent_name TEXT NOT NULL DEFAULT '',
	parent_conversation_id TEXT NOT NULL DEFAULT '',
	nesting_depth INTEGER NOT NULL DEFAULT 0,
	raw_summary BLOB
);
INSERT INTO conversation_summaries VALUES ('hidden-wf', '', 'batch 1', 3, '2026-12-23T01:00:00Z', '[]', 'IDLE', '', 'proj-1', 'self', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('cli-print', 'reply OK', 'reply OK', 2, '2026-12-23T02:00:00Z', '[]', 'IDLE', 'CORTEX_TRAJECTORY_SOURCE_CLI', 'default-cli-project', '', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('sched-ok', 'Hourly Scan', 'scan', 10, '2026-12-23T03:00:00Z', '[]', 'IDLE', '', 'sched-1', '', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('side-q', 'Quick Q', 'q', 2, '2026-12-23T04:00:00Z', '[]', 'IDLE', '', 'proj-1', '', '', 0, X'%s');
`, hex.EncodeToString(rawHidden), hex.EncodeToString(rawCLIPrint), hex.EncodeToString(rawScheduled), hex.EncodeToString(rawSideQ))

	if out, err := exec.Command(sqliteBin, dbPath, sql).CombinedOutput(); err != nil {
		t.Fatalf("seed sqlite db: %v (%s)", err, string(out))
	}

	rows, err := ReadConversationSummariesPureGo(dbPath)
	if err != nil {
		t.Fatalf("ReadConversationSummariesPureGo: %v", err)
	}
	byID := make(map[string]PureConversationSummaryRow, len(rows))
	for _, r := range rows {
		byID[r.ConversationID] = r
	}

	wf := byID["hidden-wf"]
	if !wf.HideFromConversationList || !wf.HasSubagentOrScript || wf.InteractionMode != 2 || wf.AgentName != "self" {
		t.Fatalf("hidden-wf mismatch: %+v", wf)
	}
	cp := byID["cli-print"]
	if cp.Source != "CORTEX_TRAJECTORY_SOURCE_CLI" || cp.ProjectID != "default-cli-project" || cp.CLIInvocationMode != 1 || cp.InteractionMode != 2 {
		t.Fatalf("cli-print mismatch: %+v", cp)
	}
	sc := byID["sched-ok"]
	if sc.HideFromConversationList || sc.CLIInvocationMode != 0 || sc.HasSubagentOrScript || sc.InteractionMode != 1 {
		t.Fatalf("sched-ok should remain visible: %+v", sc)
	}
	sq := byID["side-q"]
	if !sq.IsSideQuestion || sq.HideFromConversationList || sq.HasSubagentOrScript {
		t.Fatalf("side-q should remain side question and not hidden: %+v", sq)
	}
}
