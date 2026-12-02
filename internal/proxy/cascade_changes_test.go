package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInvertRevertPreviewCreatedFile(t *testing.T) {
	// 撤销时要删除整个文件 = Agent 新建了该文件
	files := invertRevertPreview([]RevertPreviewFile{{
		FileURI: "file:///w/SKILL.md", FileName: "SKILL.md", ActionType: "DELETE",
		Deletions: 2,
		DiffLines: []RevertDiffLine{{Text: "a", Type: "DELETE"}, {Text: "b", Type: "DELETE"}, {Text: "", Type: "UNCHANGED"}},
	}})
	if len(files) != 1 {
		t.Fatalf("got %d files", len(files))
	}
	f := files[0]
	if f.ActionType != "CREATE" || f.Additions != 2 || f.Deletions != 0 {
		t.Fatalf("unexpected: %+v", f)
	}
	for _, l := range f.DiffLines[:2] {
		if l.Type != "INSERT" {
			t.Errorf("line %q should be INSERT, got %s", l.Text, l.Type)
		}
	}
	if f.DiffLines[2].Type != "UNCHANGED" {
		t.Error("unchanged line must stay unchanged")
	}
}

func TestInvertRevertPreviewModifiedAndDeleted(t *testing.T) {
	files := invertRevertPreview([]RevertPreviewFile{
		{
			FileName: "m.go", ActionType: "MODIFY", Additions: 1, Deletions: 1,
			// 撤销 diff：删掉 Agent 写的 "new"，补回原来的 "old"
			DiffLines: []RevertDiffLine{
				{Text: "ctx", Type: "UNCHANGED"},
				{Text: "new", Type: "DELETE"},
				{Text: "old", Type: "INSERT"},
				{Text: "ctx2", Type: "UNCHANGED"},
			},
		},
		{FileName: "gone.txt", ActionType: "CREATE", Additions: 3},
	})

	m := files[0]
	if m.ActionType != "MODIFY" || m.Additions != 1 || m.Deletions != 1 {
		t.Fatalf("modify: %+v", m)
	}
	// 正向 diff：先删原来的 old，再加新的 new
	want := []RevertDiffLine{{"ctx", "UNCHANGED"}, {"old", "DELETE"}, {"new", "INSERT"}, {"ctx2", "UNCHANGED"}}
	for i, w := range want {
		if m.DiffLines[i] != w {
			t.Errorf("line %d = %+v, want %+v", i, m.DiffLines[i], w)
		}
	}

	d := files[1]
	if d.ActionType != "DELETE" || d.Deletions != 3 || d.Additions != 0 {
		t.Fatalf("deleted: %+v", d)
	}
}

func TestDeletesBeforeInsertsKeepsSeparateBlocks(t *testing.T) {
	in := []RevertDiffLine{
		{"i1", "INSERT"}, {"d1", "DELETE"}, {"c", "UNCHANGED"},
		{"i2", "INSERT"}, {"d2", "DELETE"},
	}
	got := deletesBeforeInserts(in)
	want := []string{"d1", "i1", "c", "d2", "i2"}
	for i, w := range want {
		if got[i].Text != w {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

func TestInvertRevertPreviewEmpty(t *testing.T) {
	if got := invertRevertPreview(nil); got == nil || len(got) != 0 {
		t.Fatalf("empty input must give empty non-nil slice, got %#v", got)
	}
}

func TestHandleCascadeChanges_SummaryOnlyAndWeakETag304(t *testing.T) {
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetRevertPreview") {
			_, _ = w.Write([]byte(`{
				"codeEditPreviews": [
					{
						"fileUri": "file:///w/a.go",
						"actionType": "CODE_REVERT_ACTION_TYPE_MODIFY",
						"diff": {
							"lines": [
								{"text": "added1", "type": "UNIFIED_DIFF_LINE_TYPE_DELETE"},
								{"text": "added2", "type": "UNIFIED_DIFF_LINE_TYPE_DELETE"},
								{"text": "old1", "type": "UNIFIED_DIFF_LINE_TYPE_INSERT"}
							]
						}
					},
					{
						"fileUri": "file:///w/new.go",
						"actionType": "CODE_REVERT_ACTION_TYPE_DELETE",
						"diff": {
							"lines": [
								{"text": "pkg main", "type": "UNIFIED_DIFF_LINE_TYPE_DELETE"}
							]
						}
					}
				]
			}`))
			return
		}
		http.NotFound(w, r)
	})

	// 1. summaryOnly=true returns lightweight counts without files/diffLines + weak ETag
	reqSummary := httptest.NewRequest(http.MethodPost, "/gateway/cascade/changes", strings.NewReader(`{"cascadeId":"cid-sum-1","summaryOnly":true}`))
	recSummary := httptest.NewRecorder()
	p.HandleCascadeChanges(recSummary, reqSummary)
	if recSummary.Code != http.StatusOK {
		t.Fatalf("summary status=%d body=%s", recSummary.Code, recSummary.Body.String())
	}
	if strings.Contains(recSummary.Body.String(), `"diffLines"`) || strings.Contains(recSummary.Body.String(), `"files"`) {
		t.Fatalf("summaryOnly response must omit files and diffLines: %s", recSummary.Body.String())
	}
	var sumResp CascadeChangesSummaryResponse
	if err := json.Unmarshal(recSummary.Body.Bytes(), &sumResp); err != nil {
		t.Fatal(err)
	}
	if !sumResp.HasChanges || sumResp.FileCount != 2 || sumResp.Additions != 3 || sumResp.Deletions != 1 {
		t.Fatalf("unexpected summary counts: %+v", sumResp)
	}
	sumETag := recSummary.Header().Get("ETag")
	if !strings.HasPrefix(sumETag, `W/"chg-`) {
		t.Fatalf("expected weak chg ETag, got %q", sumETag)
	}

	// 2. If-None-Match on summaryOnly returns 304 Not Modified
	reqSummary304 := httptest.NewRequest(http.MethodPost, "/gateway/cascade/changes", strings.NewReader(`{"cascadeId":"cid-sum-1","summaryOnly":true}`))
	reqSummary304.Header.Set("If-None-Match", sumETag)
	recSummary304 := httptest.NewRecorder()
	p.HandleCascadeChanges(recSummary304, reqSummary304)
	if recSummary304.Code != http.StatusNotModified || recSummary304.Body.Len() != 0 {
		t.Fatalf("expected 304 empty body on summary If-None-Match, got %d (%d bytes)", recSummary304.Code, recSummary304.Body.Len())
	}

	// 3. Full mode returns diffLines + distinct weak ETag + 304 support
	reqFull := httptest.NewRequest(http.MethodPost, "/gateway/cascade/changes", strings.NewReader(`{"cascadeId":"cid-sum-1"}`))
	recFull := httptest.NewRecorder()
	p.HandleCascadeChanges(recFull, reqFull)
	if recFull.Code != http.StatusOK {
		t.Fatalf("full status=%d body=%s", recFull.Code, recFull.Body.String())
	}
	fullETag := recFull.Header().Get("ETag")
	if !strings.HasPrefix(fullETag, `W/"chg-`) || fullETag == sumETag {
		t.Fatalf("expected distinct weak full ETag, got %q vs summary %q", fullETag, sumETag)
	}
	reqFull304 := httptest.NewRequest(http.MethodPost, "/gateway/cascade/changes", strings.NewReader(`{"cascadeId":"cid-sum-1"}`))
	reqFull304.Header.Set("If-None-Match", fullETag)
	recFull304 := httptest.NewRecorder()
	p.HandleCascadeChanges(recFull304, reqFull304)
	if recFull304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 on full mode If-None-Match, got %d", recFull304.Code)
	}
}
