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

func TestReadConversationSummariesPureGo_PreservesStandaloneForkMainAgentAndInteractivelyResumed(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}

	// 1. Standalone forked main conversation carrying inherited parent/tool/script/hide metadata
	//    alongside top-level fork_parent_conversation_id (field 24).
	srcMetaFork := append(
		encodeProtoBytesField(1, encodeProtoBytesField(1, []byte("orig-root"))),
		encodeProtoVarintField(3, 1)...,
	)
	trajMetaFork := append(encodeProtoBytesField(4, encodeProtoBytesField(1, []byte("helper"))),
		encodeProtoBytesField(5, []byte("orig-root"))...)
	trajMetaFork = append(trajMetaFork, encodeProtoBytesField(6, []byte("orig-root"))...)
	trajMetaFork = append(trajMetaFork, encodeProtoBytesField(12, srcMetaFork)...)
	trajMetaFork = append(trajMetaFork, encodeProtoVarintField(16, 1)...)
	trajMetaFork = append(trajMetaFork, encodeProtoVarintField(17, 1)...)
	rawStandaloneFork := append(encodeProtoBytesField(17, trajMetaFork),
		encodeProtoBytesField(24, []byte("orig-root"))...)

	// 2. Main conversation using a main_agent=true (subagent=false, hidden=false) AgentScriptItem.
	mainScript := append(encodeProtoBytesField(1, []byte("default-main")), encodeProtoVarintField(13, 1)...)
	rawMainScript := encodeProtoBytesField(17, encodeProtoBytesField(4, mainScript))

	// 3. Explicit subagent script (main_agent=true AND subagent=true) must still be flagged as subagent.
	subScript := append(encodeProtoBytesField(1, []byte("sub-helper")), encodeProtoVarintField(12, 1)...)
	subScript = append(subScript, encodeProtoVarintField(13, 1)...)
	rawSubScript := encodeProtoBytesField(17, encodeProtoBytesField(4, subScript))

	// 4. Hidden script (main_agent=true AND hidden=true) must still be flagged as subagent/script.
	hiddenScript := append(encodeProtoBytesField(1, []byte("hidden-helper")), encodeProtoVarintField(10, 1)...)
	hiddenScript = append(hiddenScript, encodeProtoVarintField(13, 1)...)
	rawHiddenScript := encodeProtoBytesField(17, encodeProtoBytesField(4, hiddenScript))

	// 5. CLI session interactively resumed in Desktop: annotations.project_id (23) + annotations.interactively_resumed (26).
	srcMetaCLI := append(encodeProtoVarintField(3, 1), encodeProtoVarintField(11, 1)...)
	trajMetaCLI := append(encodeProtoBytesField(12, srcMetaCLI), encodeProtoBytesField(18, []byte("default-cli-project"))...)
	trajMetaCLI = append(trajMetaCLI, encodeProtoVarintField(25, 2)...)
	annResumed := append(encodeProtoBytesField(23, []byte("proj-desktop")), encodeProtoVarintField(26, 1)...)
	rawResumed := append(encodeProtoBytesField(15, annResumed), encodeProtoBytesField(17, trajMetaCLI)...)
	rawResumed = append(rawResumed, encodeProtoVarintField(20, 17)...)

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
INSERT INTO conversation_summaries VALUES ('standalone-fork', 'Main 1234', 'hi', 4, '2026-12-26T01:00:00Z', '[]', 'IDLE', '', 'proj-1', '', 'orig-root', 1, X'%s');
INSERT INTO conversation_summaries VALUES ('main-script', 'Main Script', 'hi', 4, '2026-12-26T02:00:00Z', '[]', 'IDLE', '', 'proj-1', 'default-main', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('sub-script', 'Sub Script', 'hi', 4, '2026-12-26T03:00:00Z', '[]', 'IDLE', '', 'proj-1', 'sub-helper', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('hidden-script', 'Hidden Script', 'hi', 4, '2026-12-26T04:00:00Z', '[]', 'IDLE', '', 'proj-1', 'hidden-helper', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('cli-resumed', 'Resumed CLI', 'hi', 4, '2026-12-26T05:00:00Z', '[]', 'IDLE', 'CORTEX_TRAJECTORY_SOURCE_CLI', 'default-cli-project', '', '', 0, X'%s');
`,
		hex.EncodeToString(rawStandaloneFork),
		hex.EncodeToString(rawMainScript),
		hex.EncodeToString(rawSubScript),
		hex.EncodeToString(rawHiddenScript),
		hex.EncodeToString(rawResumed),
	)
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

	sf := byID["standalone-fork"]
	if sf.ForkParentConversationID != "orig-root" || sf.HasSubagentOrScript || sf.HideFromConversationList || sf.CLIInvocationMode != 0 {
		t.Fatalf("standalone-fork must not be hidden/subagent: %+v", sf)
	}
	ms := byID["main-script"]
	if ms.HasSubagentOrScript {
		t.Fatalf("main-script (main_agent=true) must not set HasSubagentOrScript: %+v", ms)
	}
	if !byID["sub-script"].HasSubagentOrScript {
		t.Fatalf("sub-script (subagent=true) must still set HasSubagentOrScript: %+v", byID["sub-script"])
	}
	if !byID["hidden-script"].HasSubagentOrScript {
		t.Fatalf("hidden-script (hidden=true) must still set HasSubagentOrScript: %+v", byID["hidden-script"])
	}
	cr := byID["cli-resumed"]
	if !cr.InteractivelyResumed || cr.AnnotationsProjectID != "proj-desktop" || cr.HideFromConversationList || cr.CLIInvocationMode != 0 {
		t.Fatalf("cli-resumed mismatch: %+v", cr)
	}
}

func TestReadConversationSummariesPureGo_ParsesAnnotationsPinnedAndArchived(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}

	// annotations (f15): f4=archived (optional bool), f12=pinned (optional bool)
	rawPinnedTrue := encodeProtoBytesField(15, encodeProtoVarintField(12, 1))
	rawPinnedFalse := encodeProtoBytesField(15, encodeProtoVarintField(12, 0))
	rawArchivedTrue := encodeProtoBytesField(15, append(encodeProtoVarintField(4, 1), encodeProtoVarintField(12, 0)...))
	rawArchivedFalse := encodeProtoBytesField(15, encodeProtoVarintField(4, 0))
	rawNone := encodeProtoBytesField(15, encodeProtoBytesField(1, []byte("Plain")))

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
INSERT INTO conversation_summaries VALUES ('c-pin-true', 'Pin True', 'hi', 2, '2026-12-26T01:00:00Z', '[]', 'IDLE', '', 'proj-1', '', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('c-pin-false', 'Pin False', 'hi', 2, '2026-12-26T02:00:00Z', '[]', 'IDLE', '', 'proj-1', '', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('c-arch-true', 'Arch True', 'hi', 2, '2026-12-26T03:00:00Z', '[]', 'IDLE', '', 'proj-1', '', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('c-arch-false', 'Arch False', 'hi', 2, '2026-12-26T04:00:00Z', '[]', 'IDLE', '', 'proj-1', '', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('c-none', 'Plain', 'hi', 2, '2026-12-26T05:00:00Z', '[]', 'IDLE', '', 'proj-1', '', '', 0, X'%s');
`,
		hex.EncodeToString(rawPinnedTrue),
		hex.EncodeToString(rawPinnedFalse),
		hex.EncodeToString(rawArchivedTrue),
		hex.EncodeToString(rawArchivedFalse),
		hex.EncodeToString(rawNone),
	)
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

	if r := byID["c-pin-true"]; !r.HasAnnotationsPinned || !r.AnnotationsPinned || r.HasAnnotationsArchived {
		t.Fatalf("c-pin-true mismatch: %+v", r)
	}
	if r := byID["c-pin-false"]; !r.HasAnnotationsPinned || r.AnnotationsPinned {
		t.Fatalf("c-pin-false mismatch: %+v", r)
	}
	if r := byID["c-arch-true"]; !r.HasAnnotationsArchived || !r.AnnotationsArchived || !r.HasAnnotationsPinned || r.AnnotationsPinned {
		t.Fatalf("c-arch-true mismatch: %+v", r)
	}
	if r := byID["c-arch-false"]; !r.HasAnnotationsArchived || r.AnnotationsArchived || r.HasAnnotationsPinned {
		t.Fatalf("c-arch-false mismatch: %+v", r)
	}
	if r := byID["c-none"]; r.HasAnnotationsPinned || r.AnnotationsPinned || r.HasAnnotationsArchived || r.AnnotationsArchived {
		t.Fatalf("c-none mismatch: %+v", r)
	}
}
