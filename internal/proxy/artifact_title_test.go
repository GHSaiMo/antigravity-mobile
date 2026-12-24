package proxy

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFormatArtifactTitleUTF8AndURI(t *testing.T) {
	tests := []struct {
		name string
		uri  string
		want string
	}{
		{
			name: "chinese html filename",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/数据分析报告.html",
			want: "数据分析报告",
		},
		{
			name: "chinese html with underscore separator",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/项目_周报.html",
			want: "项目 周报",
		},
		{
			name: "mixed ascii and chinese html",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/html_测试报告.html",
			want: "Html 测试报告",
		},
		{
			name: "percent encoded chinese file uri",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/%E6%95%B0%E6%8D%AE%E5%88%86%E6%9E%90%E6%8A%A5%E5%91%8A.html",
			want: "数据分析报告",
		},
		{
			name: "percent encoded localhost file uri with spaces",
			uri:  "file://localhost/Users/dev/.gemini/antigravity/brain/cid/Q4%20%E5%91%A8%E6%8A%A5.htm",
			want: "Q4 周报",
		},
		{
			name: "windows backslash path with chinese",
			uri:  `C:\Users\dev\.gemini\antigravity\brain\cid\项目-总结.html`,
			want: "项目 总结",
		},
		{
			name: "windows file uri with percent encoded chinese",
			uri:  "file:///C:/Users/dev/.gemini/antigravity/brain/cid/%E5%91%A8%E6%8A%A5_v2.html",
			want: "周报 V2",
		},
		{
			name: "four byte emoji leading rune",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/📊_Q4数据.html",
			want: "📊 Q4数据",
		},
		{
			name: "non ascii latin and cyrillic title case",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/über_отчёт.html",
			want: "Über Отчёт",
		},
		{
			name: "literal hash preserved in unescaped path",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/C#_笔记.html",
			want: "C# 笔记",
		},
		{
			name: "percent encoded literal percent and hash",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/100%25_C%23_%E6%8A%A5%E5%91%8A.html",
			want: "100% C# 报告",
		},
		{
			name: "standard implementation plan",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/implementation_plan.md",
			want: "Implementation Plan",
		},
		{
			name: "standard walkthrough",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/walkthrough.md",
			want: "Walkthrough",
		},
		{
			name: "ascii snake and kebab case",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/api_design-guide.html",
			want: "Api Design Guide",
		},
		{
			name: "empty and directory uris return empty",
			uri:  "file:///Users/dev/.gemini/antigravity/brain/cid/",
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := formatArtifactTitle(tc.uri)
			if !utf8.ValidString(got) {
				t.Fatalf("formatArtifactTitle(%q) produced invalid UTF-8: %q", tc.uri, got)
			}
			if strings.ContainsRune(got, utf8.RuneError) {
				t.Fatalf("formatArtifactTitle(%q) contains U+FFFD replacement char: %q", tc.uri, got)
			}
			if got != tc.want {
				t.Fatalf("formatArtifactTitle(%q) = %q, want %q", tc.uri, got, tc.want)
			}
		})
	}
}

func TestExtractArtifactsFromStepChineseHTMLTitleNoMojibake(t *testing.T) {
	var step TrajectoryStep
	rawStep := `{
		"codeAction": {
			"isArtifactFile": true,
			"actionResult": {
				"absoluteUri": "file:///Users/dev/.gemini/antigravity/brain/cid/%E4%BA%A7%E5%93%81%E6%96%B9%E6%A1%88_%E9%A2%84%E8%A7%88.html"
			},
			"artifactMetadata": {
				"summary": "HTML interactive preview",
				"userFacing": true
			}
		}
	}`
	if err := json.Unmarshal([]byte(rawStep), &step); err != nil {
		t.Fatalf("unmarshal codeAction step failed: %v", err)
	}

	artifacts := extractArtifactsFromStep(step)
	if len(artifacts) != 1 {
		t.Fatalf("expected 1 artifact, got %d", len(artifacts))
	}
	if artifacts[0].Title != "产品方案 预览" {
		t.Fatalf("artifact title = %q, want %q", artifacts[0].Title, "产品方案 预览")
	}

	rawJSON, err := json.Marshal(artifacts[0])
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	if strings.Contains(string(rawJSON), `\ufffd`) || strings.ContainsRune(string(rawJSON), utf8.RuneError) {
		t.Fatalf("serialized artifact JSON contains replacement char: %s", string(rawJSON))
	}

	// Also verify tool-call raw Chinese target path without percent-encoding.
	var toolStep TrajectoryStep
	rawToolStep := `{
		"metadata": {
			"toolCall": {
				"id": "tc-1",
				"name": "write_to_file",
				"argumentsJson": "{\"TargetFile\":\"/Users/dev/.gemini/antigravity/brain/cid/数据分析报告.html\",\"ArtifactMetadata\":{\"Summary\":\"report\",\"UserFacing\":true}}"
			}
		}
	}`
	if err := json.Unmarshal([]byte(rawToolStep), &toolStep); err != nil {
		t.Fatalf("unmarshal toolCall step failed: %v", err)
	}
	toolArtifacts := extractArtifactsFromStep(toolStep)
	if len(toolArtifacts) != 1 {
		t.Fatalf("expected 1 tool artifact, got %d", len(toolArtifacts))
	}
	if toolArtifacts[0].Title != "数据分析报告" {
		t.Fatalf("tool artifact title = %q, want %q", toolArtifacts[0].Title, "数据分析报告")
	}
}
