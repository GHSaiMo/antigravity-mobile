package proxy

import (
	"fmt"
	"hash/maphash"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const delta2MinBaseBytes = 128

type deltaMsgBaseline struct {
	text             string
	thinking         string
	textUTF16Len     int
	thinkingUTF16Len int
	nonTextHash      uint64
}

type deltaPlannerBaseline struct {
	response            string
	thinking            string
	rawThinking         string
	responseUTF16Len    int
	thinkingUTF16Len    int
	rawThinkingUTF16Len int
	nonTextHash         uint64
}

// utf16Len returns the exact UTF-16 code unit length of s (matching JS .length,
// Kotlin .length, and Swift .utf16.count in O(len(s))), with a pure-ASCII fast path.
func utf16Len(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			n := i
			for i < len(s) {
				if s[i] < utf8.RuneSelf {
					i++
					n++
					continue
				}
				r, size := utf8.DecodeRuneInString(s[i:])
				if r > 0xFFFF {
					n += 2
				} else {
					n++
				}
				i += size
			}
			return n
		}
	}
	return len(s)
}

// streamDeltaState remembers what one WebSocket client has already been sent so that,
// for clients that opt in with `delta=1` or `delta=2`, "update" frames carry only what changed.
//
// Wire contract for delta frames (Type == "update", Delta == true):
//   - Messages holds only new or modified messages; MessageIDs is the complete ordered ID list
//     of the current window, so the client rebuilds the window from its local copy and drops
//     IDs that are no longer listed.
//   - Steps (non-messages-only clients) holds steps[StepsFrom:]; the client keeps its first
//     StepsFrom steps, appends Steps, and truncates to TotalSteps.
//   - When deltaVersion == 2 (`?delta=2`), pure prefix-appends on strings with len(prev) >= 128
//     emit `*Append` + `*BaseLen` (UTF-16 code unit count) and omit the full string for both
//     CascadeMessageItem (text/thinking) and TrajectoryStep.PlannerResponse (response/thinking/rawThinking).
//
// "init" frames are always complete and reset the client's baseline. All other fields are
// sent in full on every frame. Not safe for concurrent use; owned by one stream goroutine.
type streamDeltaState struct {
	deltaVersion    int
	msgSigs         map[string]uint64
	stepSigs        []uint64
	prevMsgs        map[string]deltaMsgBaseline
	prevStepPlanner map[int]deltaPlannerBaseline
	turnOutlineHash uint64
	hasTurnOutline  bool
}

const (
	fnvOffset64 uint64 = 14695981039346656037
	fnvPrime64  uint64 = 1099511628211
)

type fnv64 uint64

func newFNV64() fnv64 { return fnv64(fnvOffset64) }

func (h *fnv64) u8(b byte) {
	*h = (*h ^ fnv64(b)) * fnv64(fnvPrime64)
}

var streamHashSeed = maphash.MakeSeed()

func (h *fnv64) str(s string) {
	if len(s) >= 32 {
		v := (uint64(*h) ^ 0xff) * fnvPrime64
		*h = fnv64(v)
		h.num(len(s))
		h.i64(int64(maphash.String(streamHashSeed, s)))
		return
	}
	v := uint64(*h)
	for i := 0; i < len(s); i++ {
		v = (v ^ uint64(s[i])) * fnvPrime64
	}
	v = (v ^ 0) * fnvPrime64
	*h = fnv64(v)
}

func (h *fnv64) bytes(b []byte) {
	if len(b) >= 32 {
		v := (uint64(*h) ^ 0xff) * fnvPrime64
		*h = fnv64(v)
		h.num(len(b))
		h.i64(int64(maphash.Bytes(streamHashSeed, b)))
		return
	}
	v := uint64(*h)
	for i := 0; i < len(b); i++ {
		v = (v ^ uint64(b[i])) * fnvPrime64
	}
	v = (v ^ 0) * fnvPrime64
	*h = fnv64(v)
}

func (h *fnv64) flag(b bool) {
	if b {
		h.u8(1)
	} else {
		h.u8(0)
	}
}

func (h *fnv64) num(n int) {
	h.i64(int64(n))
}

func (h *fnv64) i64(n int64) {
	u := uint64(n)
	u ^= u >> 30
	u *= 0xbf58476d1ce4e5b9
	u ^= u >> 27
	*h = fnv64((uint64(*h) ^ u) * fnvPrime64)
}

func hashWorkflowItem(h *fnv64, wf *WorkflowItem) {
	if wf == nil {
		h.u8(0)
		return
	}
	h.u8(1)
	h.str(wf.Description)
	h.str(wf.ScriptPath)
	h.str(wf.Script)
	h.str(wf.Output)
	h.str(wf.ResultJSON)
	h.str(wf.Status)
	h.str(wf.Duration)
	h.str(wf.Error)
	h.num(len(wf.Logs))
	for _, lg := range wf.Logs {
		h.str(lg)
	}
	h.num(len(wf.Phases))
	for i := range wf.Phases {
		ph := &wf.Phases[i]
		h.str(ph.Name)
		h.str(ph.Status)
		h.str(ph.Duration)
		h.num(len(ph.Logs))
		for _, lg := range ph.Logs {
			h.str(lg)
		}
		h.num(len(ph.Subagents))
		for j := range ph.Subagents {
			hashSubagentItem(h, &ph.Subagents[j])
		}
	}
}

func hashSubagentItem(h *fnv64, sa *SubagentItem) {
	if sa == nil {
		h.u8(0)
		return
	}
	h.u8(1)
	h.str(sa.ConversationID)
	h.str(sa.TypeName)
	h.str(sa.Role)
	h.str(sa.Prompt)
	h.str(sa.ModelTier)
	h.str(sa.RuntimeModel)
	h.num(sa.StepIndex)
	h.str(sa.Status)
	h.num(sa.StepCount)
	h.flag(sa.Waiting)
	h.str(sa.Title)
}

func hashVoiceChatItem(h *fnv64, vc *VoiceChatItem) {
	if vc == nil {
		h.u8(0)
		return
	}
	h.u8(1)
	h.str(vc.StartedAt)
	h.str(vc.StoppedAt)
	h.num(vc.DurationSec)
	h.str(vc.Summary)
	h.flag(vc.SummaryPending)
	h.num(len(vc.SummaryPoints))
	for _, pt := range vc.SummaryPoints {
		h.str(pt)
	}
	h.num(len(vc.Lines))
	for i := range vc.Lines {
		ln := &vc.Lines[i]
		h.str(ln.Role)
		h.str(ln.Text)
		h.str(ln.Time)
		h.num(ln.SpokenChars)
	}
}

func hashMessageItem(m *CascadeMessageItem) uint64 {
	return hashMessageItemMode(m, true)
}

func hashMessageItemNonText(m *CascadeMessageItem) uint64 {
	return hashMessageItemMode(m, false)
}

func hashMessageItemMode(m *CascadeMessageItem, includeTextAndThinking bool) uint64 {
	h := newFNV64()
	h.str(m.ID)
	h.str(m.Type)
	h.str(m.Role)
	if includeTextAndThinking {
		h.str(m.Text)
		h.str(m.Content)
	} else {
		contentMatchesText := m.Content == m.Text || m.Content == ""
		h.flag(contentMatchesText)
		if !contentMatchesText {
			h.str(m.Content)
		}
	}
	if m.StepIndex != nil {
		h.u8(1)
		h.num(*m.StepIndex)
	} else {
		h.u8(0)
	}
	h.num(m.ToolCount)
	h.num(len(m.ToolNames))
	for _, tn := range m.ToolNames {
		h.str(tn)
	}
	h.num(len(m.ToolDetails))
	for i := range m.ToolDetails {
		hashToolDetailItem(&h, &m.ToolDetails[i])
	}
	if includeTextAndThinking {
		h.str(m.Thinking)
	}
	h.str(m.ThinkingDuration)
	h.num(len(m.ThinkingBlocks))
	for i := range m.ThinkingBlocks {
		hashThinkingBlockItem(&h, &m.ThinkingBlocks[i])
	}
	h.str(m.FocusText)
	h.str(m.StartedAt)
	hashStepPlanItem(&h, m.StepPlan)
	if m.AnsweredQuestion != nil {
		h.u8(1)
		h.num(m.AnsweredQuestion.StepIndex)
		h.num(len(m.AnsweredQuestion.Items))
		for i := range m.AnsweredQuestion.Items {
			aq := &m.AnsweredQuestion.Items[i]
			h.str(aq.Question)
			h.num(len(aq.Answers))
			for _, a := range aq.Answers {
				h.str(a)
			}
			h.str(aq.WriteIn)
		}
	} else {
		h.u8(0)
	}
	h.num(len(m.Media))
	for _, md := range m.Media {
		h.str(md)
	}
	h.num(len(m.ImageURLs))
	for _, u := range m.ImageURLs {
		h.str(u)
	}
	h.num(len(m.Artifacts))
	for _, a := range m.Artifacts {
		h.str(a.URI)
		h.str(a.Title)
		h.str(a.Summary)
		h.flag(a.RequestFeedback)
		h.flag(a.UserFacing)
	}
	h.num(len(m.SlashCommands))
	for _, sc := range m.SlashCommands {
		h.str(sc.Name)
		h.str(sc.Icon)
		h.str(sc.Kind)
		h.str(sc.DefinitionPath)
	}
	h.num(len(m.Quotes))
	for _, q := range m.Quotes {
		h.str(q.Content)
		h.str(q.Label)
		h.str(q.DisplayLabel)
	}
	h.num(m.AttemptCount)
	h.num(m.MaxAttempts)
	h.str(m.Model)
	h.str(m.ModelName)
	hashSubagentItem(&h, m.Subagent)
	hashWorkflowItem(&h, m.Workflow)
	h.str(m.Timestamp)
	h.str(m.CompletedAt)
	h.i64(m.DurationMs)
	h.str(m.ClientMessageID)
	h.str(m.ErrorKind)
	h.flag(m.IsOverflow)
	h.flag(m.IsScheduledTask)
	hashVoiceChatItem(&h, m.VoiceChat)
	return uint64(h)
}

func hashStep(s *TrajectoryStep) uint64 {
	return hashStepMode(s, true)
}

func hashStepNonPlannerText(s *TrajectoryStep) uint64 {
	return hashStepMode(s, false)
}

func hashStepMode(s *TrajectoryStep, includePlannerText bool) uint64 {
	h := newFNV64()
	h.str(s.Type)
	h.str(s.Status)
	h.str(s.Content)
	h.str(s.Metadata.CreatedAt)
	h.str(s.Metadata.StartedAt)
	h.str(s.Metadata.CompletedAt)
	h.str(s.Metadata.GeneratorModel)
	h.str(s.Metadata.ToolSummary)
	h.str(s.Metadata.ToolAction)
	if s.Metadata.SourceTrajectoryStepInfo != nil {
		h.u8(1)
		h.num(s.Metadata.SourceTrajectoryStepInfo.StepIndex)
	} else {
		h.u8(0)
	}
	if s.Metadata.ToolCall != nil {
		h.u8(1)
		h.str(s.Metadata.ToolCall.ID)
		h.str(s.Metadata.ToolCall.Name)
		h.str(s.Metadata.ToolCall.ArgumentsJson)
	} else {
		h.u8(0)
	}
	if s.TaskDetails != nil {
		h.u8(1)
		h.str(s.TaskDetails.ID)
		h.str(s.TaskDetails.LogURI)
		h.str(s.TaskDetails.Description)
		h.flag(s.TaskDetails.IsDaemon)
	} else {
		h.u8(0)
	}
	if s.NotifyUser != nil {
		h.u8(1)
		h.str(s.NotifyUser.NotificationContent)
		h.flag(s.NotifyUser.IsBlocking)
		h.flag(s.NotifyUser.ShouldAutoProceed)
		h.num(len(s.NotifyUser.ReviewAbsoluteUris))
		for _, u := range s.NotifyUser.ReviewAbsoluteUris {
			h.str(u)
		}
	} else {
		h.u8(0)
	}
	if s.RunCommand != nil {
		h.u8(1)
		h.str(s.RunCommand.CommandLine)
		h.str(s.RunCommand.ProposedCommandLine)
		h.str(s.RunCommand.Cwd)
		h.str(s.RunCommand.WaitMsBeforeAsync)
		h.flag(s.RunCommand.IsDaemon)
		h.flag(s.RunCommand.UserRejected)
		if s.RunCommand.ExitCode != nil {
			h.u8(1)
			h.num(*s.RunCommand.ExitCode)
		} else {
			h.u8(0)
		}
		if s.RunCommand.CombinedOutput != nil {
			h.str(s.RunCommand.CombinedOutput.Full)
			h.str(s.RunCommand.CombinedOutput.Truncated)
			h.num(s.RunCommand.CombinedOutput.NumLinesAbove)
		}
		if s.RunCommand.StdoutOutput != nil {
			h.str(s.RunCommand.StdoutOutput.Full)
			h.str(s.RunCommand.StdoutOutput.Truncated)
		}
		if s.RunCommand.StderrOutput != nil {
			h.str(s.RunCommand.StderrOutput.Full)
			h.str(s.RunCommand.StderrOutput.Truncated)
		}
		h.str(s.RunCommand.StdoutBuffer)
		h.str(s.RunCommand.StderrBuffer)
		h.num(s.RunCommand.StdoutLinesAbove)
		h.num(s.RunCommand.StderrLinesAbove)
	} else {
		h.u8(0)
	}
	if s.ViewFile != nil {
		h.u8(1)
		h.str(s.ViewFile.AbsolutePathURI)
		h.num(s.ViewFile.StartLine)
		h.num(s.ViewFile.EndLine)
	} else {
		h.u8(0)
	}
	if s.GrepSearch != nil {
		h.u8(1)
		h.str(s.GrepSearch.Query)
		h.num(s.GrepSearch.TotalResults)
	} else {
		h.u8(0)
	}
	if s.CodeSearch != nil {
		h.u8(1)
		h.str(s.CodeSearch.Query)
	} else {
		h.u8(0)
	}
	if s.Find != nil {
		h.u8(1)
		h.str(s.Find.Pattern)
		h.num(s.Find.TotalResults)
	} else {
		h.u8(0)
	}
	if s.ListDirectory != nil {
		h.u8(1)
		h.str(s.ListDirectory.DirectoryPathURI)
		h.num(len(s.ListDirectory.Results))
		for i := range s.ListDirectory.Results {
			h.str(s.ListDirectory.Results[i].Name)
			h.flag(s.ListDirectory.Results[i].IsDir)
		}
	} else {
		h.u8(0)
	}
	if s.SearchWeb != nil {
		h.u8(1)
		h.str(s.SearchWeb.Query)
		h.str(s.SearchWeb.Domain)
	} else {
		h.u8(0)
	}
	if s.ReadURLContent != nil {
		h.u8(1)
		h.str(s.ReadURLContent.URL)
	} else {
		h.u8(0)
	}
	if s.InvokeSubagent != nil {
		h.u8(1)
		h.num(len(s.InvokeSubagent.Subagents))
		for i := range s.InvokeSubagent.Subagents {
			sub := &s.InvokeSubagent.Subagents[i]
			h.str(sub.TypeName)
			h.str(sub.Role)
			h.str(sub.InitialPrompt)
			h.str(sub.ModelTier)
		}
		h.num(len(s.InvokeSubagent.Results))
		for i := range s.InvokeSubagent.Results {
			h.str(s.InvokeSubagent.Results[i].ConversationID)
		}
	} else {
		h.u8(0)
	}
	if s.UserInput != nil {
		h.u8(1)
		h.str(s.UserInput.UserResponse)
		h.str(s.UserInput.ClientMessageID)
		h.num(len(s.UserInput.Items))
		for i := range s.UserInput.Items {
			it := &s.UserInput.Items[i]
			h.str(it.Text)
			if it.Item != nil {
				h.u8(1)
				if it.Item.SlashCommand != nil && it.Item.SlashCommand.Info != nil {
					h.u8(1)
					h.str(it.Item.SlashCommand.Info.Name)
					h.str(it.Item.SlashCommand.Info.Type)
					h.str(it.Item.SlashCommand.Info.Icon)
					h.str(it.Item.SlashCommand.Info.DefinitionPath)
				} else {
					h.u8(0)
				}
				if it.Item.Conversation != nil {
					h.u8(1)
					h.str(it.Item.Conversation.ID)
					h.str(it.Item.Conversation.Title)
				} else {
					h.u8(0)
				}
				if it.Item.Link != nil {
					h.u8(1)
					h.str(it.Item.Link.URL)
					h.str(it.Item.Link.Title)
					h.str(it.Item.Link.DisplayLabel)
				} else {
					h.u8(0)
				}
				if it.Item.File != nil {
					h.u8(1)
					h.str(it.Item.File.AbsoluteURI)
				} else {
					h.u8(0)
				}
				if it.Item.Directory != nil {
					h.u8(1)
					h.str(it.Item.Directory.AbsoluteURI)
				} else {
					h.u8(0)
				}
				if it.Item.TextBlock != nil {
					h.u8(1)
					h.str(it.Item.TextBlock.Content)
					h.str(it.Item.TextBlock.Label)
					h.str(it.Item.TextBlock.DisplayLabel)
					if it.Item.TextBlock.FileLineRange != nil {
						h.u8(1)
						h.str(it.Item.TextBlock.FileLineRange.AbsoluteURI)
						h.num(it.Item.TextBlock.FileLineRange.StartLine)
						h.num(it.Item.TextBlock.FileLineRange.EndLine)
					} else {
						h.u8(0)
					}
				} else {
					h.u8(0)
				}
			} else {
				h.u8(0)
			}
		}
		h.num(len(s.UserInput.Images))
		for i := range s.UserInput.Images {
			h.str(s.UserInput.Images[i].Base64Data)
			h.str(s.UserInput.Images[i].MimeType)
		}
		h.num(len(s.UserInput.Media))
		for i := range s.UserInput.Media {
			md := &s.UserInput.Media[i]
			h.str(md.MimeType)
			h.str(md.Description)
			h.str(md.Thumbnail)
			h.str(md.InlineData)
			h.str(md.URI)
		}
		h.num(len(s.UserInput.ArtifactComments))
		for i := range s.UserInput.ArtifactComments {
			ac := &s.UserInput.ArtifactComments[i]
			h.str(ac.ArtifactURI)
			h.str(fmt.Sprint(ac.ApprovalStatus))
			h.str(ac.Comment)
		}
		h.num(len(s.UserInput.Tags))
		for _, tg := range s.UserInput.Tags {
			h.str(tg)
		}
	} else {
		h.u8(0)
	}
	if s.PlannerResponse != nil {
		h.u8(1)
		if includePlannerText {
			h.str(s.PlannerResponse.Response)
			h.str(s.PlannerResponse.Thinking)
			h.str(s.PlannerResponse.RawThinking)
		}
		h.str(s.PlannerResponse.ThinkingDuration)
		h.num(len(s.PlannerResponse.ToolCalls))
		for i := range s.PlannerResponse.ToolCalls {
			tc := &s.PlannerResponse.ToolCalls[i]
			h.str(tc.ID)
			h.str(tc.Name)
			h.str(tc.ArgumentsJson)
		}
	} else {
		h.u8(0)
	}
	if s.SuggestedResponses != nil {
		h.u8(1)
		h.num(len(s.SuggestedResponses.Suggestions))
		for _, sg := range s.SuggestedResponses.Suggestions {
			h.str(sg)
		}
	} else {
		h.u8(0)
	}
	if s.TaskBoundary != nil {
		h.u8(1)
		h.str(s.TaskBoundary.TaskName)
		h.str(s.TaskBoundary.TaskStatus)
		h.str(s.TaskBoundary.TaskSummary)
		h.str(s.TaskBoundary.Mode)
	} else {
		h.u8(0)
	}
	if s.CaptureBrowserScreenshot != nil {
		h.u8(1)
		h.str(s.CaptureBrowserScreenshot.ScreenshotURI)
		h.str(s.CaptureBrowserScreenshot.ImageBase64)
		h.str(s.CaptureBrowserScreenshot.URL)
		h.str(s.CaptureBrowserScreenshot.PageTitle)
	} else {
		h.u8(0)
	}
	if s.CodeAction != nil {
		h.u8(1)
		h.flag(s.CodeAction.IsArtifactFile)
		if s.CodeAction.DiffStats != nil {
			h.u8(1)
			h.num(s.CodeAction.DiffStats.Additions)
			h.num(s.CodeAction.DiffStats.Deletions)
		} else {
			h.u8(0)
		}
		if s.CodeAction.ArtifactMetadata != nil {
			h.u8(1)
			h.str(s.CodeAction.ArtifactMetadata.Summary)
			h.flag(s.CodeAction.ArtifactMetadata.RequestFeedback)
			if s.CodeAction.ArtifactMetadata.UserFacing != nil {
				h.u8(1)
				h.flag(*s.CodeAction.ArtifactMetadata.UserFacing)
			} else {
				h.u8(0)
			}
		} else {
			h.u8(0)
		}
		if s.CodeAction.ActionResult != nil {
			h.u8(1)
			h.str(s.CodeAction.ActionResult.AbsoluteURI)
			if s.CodeAction.ActionResult.Edit != nil {
				h.u8(1)
				h.str(s.CodeAction.ActionResult.Edit.AbsoluteURI)
				h.flag(s.CodeAction.ActionResult.Edit.CreateFile)
			} else {
				h.u8(0)
			}
		} else {
			h.u8(0)
		}
		if s.CodeAction.ActionSpec != nil {
			h.u8(1)
			if s.CodeAction.ActionSpec.CreateFile != nil && s.CodeAction.ActionSpec.CreateFile.Path != nil {
				h.u8(1)
				h.str(s.CodeAction.ActionSpec.CreateFile.Path.AbsoluteURI)
				h.flag(s.CodeAction.ActionSpec.CreateFile.Overwrite)
			} else {
				h.u8(0)
			}
			if s.CodeAction.ActionSpec.EditFile != nil && s.CodeAction.ActionSpec.EditFile.Path != nil {
				h.u8(1)
				h.str(s.CodeAction.ActionSpec.EditFile.Path.AbsoluteURI)
			} else {
				h.u8(0)
			}
			if s.CodeAction.ActionSpec.DeleteFile != nil && s.CodeAction.ActionSpec.DeleteFile.Path != nil {
				h.u8(1)
				h.str(s.CodeAction.ActionSpec.DeleteFile.Path.AbsoluteURI)
			} else {
				h.u8(0)
			}
		} else {
			h.u8(0)
		}
	} else {
		h.u8(0)
	}
	hashRequestedInteraction(&h, s.RequestedInteraction)
	if s.AskQuestion != nil {
		h.u8(1)
		h.num(len(s.AskQuestion.Questions))
		for i := range s.AskQuestion.Questions {
			q := &s.AskQuestion.Questions[i]
			h.str(q.Question)
			h.flag(q.IsMultiSelect)
			h.num(len(q.Options))
			for j := range q.Options {
				h.str(q.Options[j].ID)
				h.str(q.Options[j].Text)
			}
			h.num(len(q.SelectedOptionIDs))
			for _, id := range q.SelectedOptionIDs {
				h.str(id)
			}
			h.str(q.WriteInResponse)
		}
	} else {
		h.u8(0)
	}
	h.num(len(s.CompletedInteractions))
	for i := range s.CompletedInteractions {
		ci := &s.CompletedInteractions[i]
		if ci.Request != nil && ci.Request.AskQuestion != nil {
			h.u8(1)
			qs := ci.Request.AskQuestion.Questions
			h.num(len(qs))
			for j := range qs {
				h.str(qs[j].Question)
				h.flag(qs[j].IsMultiSelect)
				h.num(len(qs[j].Options))
				for k := range qs[j].Options {
					h.str(qs[j].Options[k].ID)
					h.str(qs[j].Options[k].Text)
				}
			}
		} else {
			h.u8(0)
		}
		if ci.Response != nil {
			h.u8(1)
			h.num(ci.Response.StepIndex)
			if ci.Response.AskQuestion != nil {
				h.u8(1)
				resps := ci.Response.AskQuestion.Responses
				h.num(len(resps))
				for j := range resps {
					h.num(len(resps[j].SelectedOptionIDs))
					for _, id := range resps[j].SelectedOptionIDs {
						h.str(id)
					}
					h.str(resps[j].WriteInResponse)
				}
			} else {
				h.u8(0)
			}
		} else {
			h.u8(0)
		}
	}
	if s.McpTool != nil {
		h.u8(1)
		h.str(s.McpTool.ServerName)
		h.str(s.McpTool.ToolName)
		h.str(s.McpTool.ArgumentsJson)
		if s.McpTool.ToolCall != nil {
			h.u8(1)
			h.str(s.McpTool.ToolCall.ID)
			h.str(s.McpTool.ToolCall.Name)
			h.str(s.McpTool.ToolCall.ArgumentsJson)
		} else {
			h.u8(0)
		}
		h.str(s.McpTool.ResultString)
		if s.McpTool.AppView != nil {
			h.u8(1)
			h.str(s.McpTool.AppView.ResourceURI)
			h.str(s.McpTool.AppView.CallToolResultJSON)
		} else {
			h.u8(0)
		}
	} else {
		h.u8(0)
	}
	if s.ErrorMessage != nil {
		h.u8(1)
		e := &s.ErrorMessage.Error
		h.str(e.UserErrorMessage)
		h.str(e.ModelErrorMessage)
		h.str(e.ShortError)
		h.str(e.FullError)
		h.num(e.ErrorCode)
		h.str(e.ErrorID)
		h.flag(e.IsBenign)
		h.flag(s.ErrorMessage.ShouldShowUser)
		h.flag(s.ErrorMessage.ShouldShowModel)
	} else {
		h.u8(0)
	}
	if s.Error != nil {
		h.u8(1)
		h.str(s.Error.UserErrorMessage)
		h.str(s.Error.ShortError)
		h.str(s.Error.FullError)
	} else {
		h.u8(0)
	}
	if s.SystemMessage != nil {
		h.u8(1)
		h.str(s.SystemMessage.Content)
		h.str(s.SystemMessage.Message)
		h.str(s.SystemMessage.EventType)
		if s.SystemMessage.RenderInfo != nil {
			h.u8(1)
			h.str(s.SystemMessage.RenderInfo.Title)
			h.str(s.SystemMessage.RenderInfo.Markdown)
		} else {
			h.u8(0)
		}
	} else {
		h.u8(0)
	}
	if s.Checkpoint != nil {
		h.u8(1)
		h.str(s.Checkpoint.SessionSummary)
		h.str(s.Checkpoint.CodeChangeSummary)
		h.str(s.Checkpoint.UserIntent)
		h.str(s.Checkpoint.MemorySummary)
		h.flag(s.Checkpoint.ModelSummarizationFailed)
	} else {
		h.u8(0)
	}
	if s.ToolCall != nil {
		h.u8(1)
		h.str(s.ToolCall.ID)
		h.str(s.ToolCall.Name)
		h.str(s.ToolCall.ToolSummary)
		h.str(s.ToolCall.ToolAction)
		h.str(s.ToolCall.ArgumentsJson)
	} else {
		h.u8(0)
	}
	if s.Generic != nil {
		h.u8(1)
		if len(s.Generic.Args) > 0 {
			keys := make([]string, 0, len(s.Generic.Args))
			for k := range s.Generic.Args {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			h.num(len(keys))
			for _, k := range keys {
				h.str(k)
				h.bytes(s.Generic.Args[k])
			}
		} else {
			h.num(0)
		}
		if s.Generic.Result != nil && s.Generic.Result.StepRenderInfo != nil {
			h.u8(1)
			hashStepRenderInfo(&h, s.Generic.Result.StepRenderInfo, 0)
		} else {
			h.u8(0)
		}
	} else {
		h.u8(0)
	}
	return uint64(h)
}

func hashStepRenderInfo(h *fnv64, ri *TrajectoryStepRenderInfo, depth int) {
	if ri == nil || depth > maxStepRenderInfoAgentDepth {
		return
	}
	h.str(ri.Title)
	h.str(ri.TitlePrefix)
	h.str(ri.Markdown)
	h.flag(ri.Hidden)
	h.str(ri.AggregationKey)
	h.num(len(ri.TitleParts))
	for _, tp := range ri.TitleParts {
		h.str(tp.Text)
		if tp.File != nil {
			h.str(tp.File.URI)
			h.num(tp.File.StartLine)
			h.num(tp.File.EndLine)
		}
		if tp.FileDiff != nil {
			h.str(tp.FileDiff.URI)
			if tp.FileDiff.DiffStats != nil {
				h.num(tp.FileDiff.DiffStats.Additions)
				h.num(tp.FileDiff.DiffStats.Deletions)
			}
		}
		if tp.Agent != nil {
			h.str(tp.Agent.ConversationID)
			h.str(tp.Agent.Title)
			h.str(tp.Agent.Subtitle)
		}
	}
	h.num(len(ri.ContentBlocks))
	for _, cb := range ri.ContentBlocks {
		h.str(cb.Markdown)
		if cb.Terminal != nil {
			h.str(cb.Terminal.Command)
			h.str(cb.Terminal.Cwd)
			h.str(cb.Terminal.Output)
			h.num(cb.Terminal.NumLinesAbove)
			if cb.Terminal.ExitCode != nil {
				h.u8(1)
				h.num(*cb.Terminal.ExitCode)
			} else {
				h.u8(0)
			}
		}
		if cb.Agent != nil {
			h.str(cb.Agent.ConversationID)
			h.str(cb.Agent.Title)
			h.str(cb.Agent.Subtitle)
		}
		if cb.Step != nil {
			h.str(cb.Step.Status)
			if cb.Step.RenderInfo != nil {
				h.u8(1)
				hashStepRenderInfo(h, cb.Step.RenderInfo, depth+1)
			} else {
				h.u8(0)
			}
		}
	}
}

func hashTurnOutline(outline []TurnOutlineItem) uint64 {
	h := newFNV64()
	h.num(len(outline))
	for i := range outline {
		it := &outline[i]
		h.num(it.TurnIndex)
		h.str(it.FirstMessageID)
		h.num(it.MessageOffset)
		h.num(it.MessageCount)
		if it.StartStepIndex != nil {
			h.u8(1)
			h.num(*it.StartStepIndex)
		} else {
			h.u8(0)
		}
		if it.EndStepIndex != nil {
			h.u8(1)
			h.num(*it.EndStepIndex)
		} else {
			h.u8(0)
		}
		h.str(it.PromptSummary)
		h.num(it.TotalTools)
		h.num(len(it.Artifacts))
		for _, a := range it.Artifacts {
			h.str(a.URI)
			h.str(a.Title)
		}
		h.flag(it.HasError)
		h.str(it.ModelName)
		h.str(it.Timestamp)
		h.flag(it.IsVoiceTurn)
		h.flag(it.IsScheduledTask)
	}
	return uint64(h)
}

// apply records the payload as the client's new baseline and, for non-init payloads,
// rewrites it into delta form.
func (d *streamDeltaState) apply(p *StreamUpdatePayload) {
	d.applyWithStepHashes(p, nil)
}

// applyWithStepHashes behaves like apply while reusing precomputed per-step FNV-64 hashes
// (e.g. from trajCache.stepHashes) to avoid re-hashing unchanged closed steps on every frame.
// Published msgSigs and stepSigs are treated as immutable snapshots (3-index capped slices)
// so streamResumeStore can snapshot/restore them in O(1) without deep-copying per frame.
func (d *streamDeltaState) applyWithStepHashes(p *StreamUpdatePayload, precomputedStepSigs []uint64) {
	isInit := p.Type == "init"
	isDelta2 := d.deltaVersion == 2

	newMsgSigs := make(map[string]uint64, len(p.Messages))
	var newPrevMsgs map[string]deltaMsgBaseline
	if isDelta2 && len(p.Messages) > 0 {
		newPrevMsgs = make(map[string]deltaMsgBaseline, len(p.Messages))
	}
	ids := make([]string, 0, len(p.Messages))
	changed := make([]CascadeMessageItem, 0, 2)
	for i := range p.Messages {
		m := &p.Messages[i]
		sig := hashMessageItem(m)
		newMsgSigs[m.ID] = sig
		ids = append(ids, m.ID)

		// Fast path for unchanged messages: reuse the immutable previous delta=2 baseline in O(1)
		// instead of running a second full hashMessageItemNonText pass over all unchanged messages.
		if prevSig, ok := d.msgSigs[m.ID]; ok && prevSig == sig {
			if isDelta2 {
				if prevBase, hasPrev := d.prevMsgs[m.ID]; hasPrev {
					newPrevMsgs[m.ID] = prevBase
				} else if len(m.Text) >= delta2MinBaseBytes || len(m.Thinking) >= delta2MinBaseBytes {
					newPrevMsgs[m.ID] = deltaMsgBaseline{
						text:             m.Text,
						thinking:         m.Thinking,
						textUTF16Len:     utf16Len(m.Text),
						thinkingUTF16Len: utf16Len(m.Thinking),
						nonTextHash:      hashMessageItemNonText(m),
					}
				}
			}
			continue
		}

		var nonTextHash uint64
		hasNonTextHash := false
		storeNextBaseline := isDelta2 && (len(m.Text) >= delta2MinBaseBytes || len(m.Thinking) >= delta2MinBaseBytes)
		if storeNextBaseline {
			nonTextHash = hashMessageItemNonText(m)
			hasNonTextHash = true
		}

		wire := *m
		nextTextU16 := -1
		nextThinkU16 := -1
		if !isInit && isDelta2 {
			if prevBase, hasPrev := d.prevMsgs[m.ID]; hasPrev {
				if !hasNonTextHash {
					nonTextHash = hashMessageItemNonText(m)
				}
				if nonTextHash == prevBase.nonTextHash {
					textApp := len(prevBase.text) >= delta2MinBaseBytes &&
						len(m.Text) > len(prevBase.text) &&
						strings.HasPrefix(m.Text, prevBase.text) &&
						(m.Content == m.Text || m.Content == "")
					thinkApp := len(prevBase.thinking) >= delta2MinBaseBytes &&
						len(m.Thinking) > len(prevBase.thinking) &&
						strings.HasPrefix(m.Thinking, prevBase.thinking)
					textOK := textApp || m.Text == prevBase.text
					thinkOK := thinkApp || m.Thinking == prevBase.thinking
					if textOK && thinkOK && (textApp || thinkApp) {
						if textApp {
							bl := prevBase.textUTF16Len
							app := m.Text[len(prevBase.text):]
							wire.TextAppend = app
							wire.TextBaseLen = &bl
							wire.Text = ""
							wire.Content = ""
							nextTextU16 = bl + utf16Len(app)
						} else if m.Text == prevBase.text {
							nextTextU16 = prevBase.textUTF16Len
						}
						if thinkApp {
							bl := prevBase.thinkingUTF16Len
							app := m.Thinking[len(prevBase.thinking):]
							wire.ThinkingAppend = app
							wire.ThinkingBaseLen = &bl
							wire.Thinking = ""
							nextThinkU16 = bl + utf16Len(app)
						} else if m.Thinking == prevBase.thinking {
							nextThinkU16 = prevBase.thinkingUTF16Len
						}
					}
				}
			}
		}
		if storeNextBaseline {
			if nextTextU16 < 0 {
				nextTextU16 = utf16Len(m.Text)
			}
			if nextThinkU16 < 0 {
				nextThinkU16 = utf16Len(m.Thinking)
			}
			newPrevMsgs[m.ID] = deltaMsgBaseline{
				text:             m.Text,
				thinking:         m.Thinking,
				textUTF16Len:     nextTextU16,
				thinkingUTF16Len: nextThinkU16,
				nonTextHash:      nonTextHash,
			}
		}
		changed = append(changed, wire)
	}

	var newStepSigs []uint64
	from := len(p.Steps)
	if len(p.Steps) > 0 && len(precomputedStepSigs) == len(p.Steps) {
		// Reuse immutable precomputed step hashes directly (zero hashing & zero allocation).
		newStepSigs = precomputedStepSigs[:len(p.Steps):len(p.Steps)]
		for i := range newStepSigs {
			if i >= len(d.stepSigs) || d.stepSigs[i] != newStepSigs[i] {
				from = i
				break
			}
		}
	} else {
		newStepSigs = make([]uint64, len(p.Steps))
		for i := range p.Steps {
			newStepSigs[i] = hashStep(&p.Steps[i])
			if from == len(p.Steps) && (i >= len(d.stepSigs) || d.stepSigs[i] != newStepSigs[i]) {
				from = i
			}
		}
		if len(newStepSigs) > 0 {
			newStepSigs = newStepSigs[:len(newStepSigs):len(newStepSigs)]
		}
	}

	var newPrevStepPlanner map[int]deltaPlannerBaseline
	var wireSteps []TrajectoryStep
	if isDelta2 && len(p.Steps) > 0 {
		// Build next planner baseline via COW: retain unchanged prefix baselines [0..from-1],
		// compute only changed tail [from..len-1] (or full scan on init).
		scanStart := from
		if isInit {
			scanStart = 0
		}
		if !isInit && from == len(p.Steps) {
			newPrevStepPlanner = d.prevStepPlanner
		} else if !isInit && len(d.prevStepPlanner) > 0 {
			newPrevStepPlanner = make(map[int]deltaPlannerBaseline, len(d.prevStepPlanner)+2)
			for idx, base := range d.prevStepPlanner {
				if idx < from {
					newPrevStepPlanner[idx] = base
				}
			}
		}
		if !isInit && p.Steps != nil && from < len(p.Steps) {
			wireSteps = make([]TrajectoryStep, len(p.Steps)-from)
		}
		for i := scanStart; i < len(p.Steps); i++ {
			st := p.Steps[i]
			pr := st.PlannerResponse
			var nonTextHash uint64
			hasHash := false
			storePlannerBase := pr != nil && (len(pr.Response) >= delta2MinBaseBytes || len(pr.Thinking) >= delta2MinBaseBytes || len(pr.RawThinking) >= delta2MinBaseBytes)
			if storePlannerBase {
				nonTextHash = hashStepNonPlannerText(&st)
				hasHash = true
			}
			nextRespU16, nextThinkU16, nextRawThinkU16 := -1, -1, -1
			if wireSteps != nil {
				if pr != nil {
					if prevBase, hasPrev := d.prevStepPlanner[i]; hasPrev {
						if !hasHash {
							nonTextHash = hashStepNonPlannerText(&st)
						}
						if nonTextHash == prevBase.nonTextHash {
							respApp := len(prevBase.response) >= delta2MinBaseBytes &&
								len(pr.Response) > len(prevBase.response) &&
								strings.HasPrefix(pr.Response, prevBase.response)
							thinkApp := len(prevBase.thinking) >= delta2MinBaseBytes &&
								len(pr.Thinking) > len(prevBase.thinking) &&
								strings.HasPrefix(pr.Thinking, prevBase.thinking)
							rawThinkApp := len(prevBase.rawThinking) >= delta2MinBaseBytes &&
								len(pr.RawThinking) > len(prevBase.rawThinking) &&
								strings.HasPrefix(pr.RawThinking, prevBase.rawThinking)
							respOK := respApp || pr.Response == prevBase.response
							thinkOK := thinkApp || pr.Thinking == prevBase.thinking
							rawThinkOK := rawThinkApp || pr.RawThinking == prevBase.rawThinking
							if respOK && thinkOK && rawThinkOK && (respApp || thinkApp || rawThinkApp) {
								prCopy := *pr
								if respApp {
									bl := prevBase.responseUTF16Len
									app := pr.Response[len(prevBase.response):]
									prCopy.ResponseAppend = app
									prCopy.ResponseBaseLen = &bl
									prCopy.Response = ""
									nextRespU16 = bl + utf16Len(app)
								} else if pr.Response == prevBase.response {
									nextRespU16 = prevBase.responseUTF16Len
								}
								if thinkApp {
									bl := prevBase.thinkingUTF16Len
									app := pr.Thinking[len(prevBase.thinking):]
									prCopy.ThinkingAppend = app
									prCopy.ThinkingBaseLen = &bl
									prCopy.Thinking = ""
									nextThinkU16 = bl + utf16Len(app)
								} else if pr.Thinking == prevBase.thinking {
									nextThinkU16 = prevBase.thinkingUTF16Len
								}
								if rawThinkApp {
									bl := prevBase.rawThinkingUTF16Len
									app := pr.RawThinking[len(prevBase.rawThinking):]
									prCopy.RawThinkingAppend = app
									prCopy.RawThinkingBaseLen = &bl
									prCopy.RawThinking = ""
									nextRawThinkU16 = bl + utf16Len(app)
								} else if pr.RawThinking == prevBase.rawThinking {
									nextRawThinkU16 = prevBase.rawThinkingUTF16Len
								}
								st.PlannerResponse = &prCopy
							}
						}
					}
				}
				wireSteps[i-from] = st
			}
			if storePlannerBase {
				if nextRespU16 < 0 {
					nextRespU16 = utf16Len(pr.Response)
				}
				if nextThinkU16 < 0 {
					nextThinkU16 = utf16Len(pr.Thinking)
				}
				if nextRawThinkU16 < 0 {
					nextRawThinkU16 = utf16Len(pr.RawThinking)
				}
				if newPrevStepPlanner == nil {
					newPrevStepPlanner = make(map[int]deltaPlannerBaseline, 4)
				}
				newPrevStepPlanner[i] = deltaPlannerBaseline{
					response:            pr.Response,
					thinking:            pr.Thinking,
					rawThinking:         pr.RawThinking,
					responseUTF16Len:    nextRespU16,
					thinkingUTF16Len:    nextThinkU16,
					rawThinkingUTF16Len: nextRawThinkU16,
					nonTextHash:         nonTextHash,
				}
			}
		}
	}

	outlineSig := hashTurnOutline(p.TurnOutline)
	prevOutlineUnchanged := d.hasTurnOutline && d.turnOutlineHash == outlineSig

	d.msgSigs, d.stepSigs = newMsgSigs, newStepSigs
	d.prevMsgs, d.prevStepPlanner = newPrevMsgs, newPrevStepPlanner
	d.turnOutlineHash = outlineSig
	d.hasTurnOutline = true
	if isInit {
		return
	}

	p.Delta = true
	p.MessageIDs = ids
	p.Messages = changed
	if prevOutlineUnchanged {
		p.TurnOutline = nil
	}
	if p.Steps != nil {
		if wireSteps != nil {
			p.Steps = wireSteps
		} else {
			p.Steps = p.Steps[from:]
		}
		p.StepsFrom = &from
	}
}

// hashStrings returns a zero-allocation FNV-1a hash over the strings, separated so ("ab","c") != ("a","bc").
func hashStrings(parts ...string) uint64 {
	h := newFNV64()
	for _, s := range parts {
		h.str(s)
	}
	return uint64(h)
}

// snapshot returns an O(1) COW shallow copy of streamDeltaState. Safe because applyWithStepHashes
// always replaces msgSigs and stepSigs with freshly published immutable maps/capped slices and
// never mutates previously stored references in place.
func (d *streamDeltaState) snapshot() streamDeltaState {
	if d == nil {
		return streamDeltaState{}
	}
	out := *d
	if len(out.stepSigs) > 0 {
		out.stepSigs = out.stepSigs[:len(out.stepSigs):len(out.stepSigs)]
	}
	return out
}

func (d *streamDeltaState) clone() streamDeltaState {
	return d.snapshot()
}

const (
	streamResumeTTL        = 90 * time.Second
	maxStreamResumeEntries = 64
)

type streamResumeEntry struct {
	cascadeID      string
	isMessagesOnly bool
	omitMessages   bool
	fingerprint    string
	deltaState     streamDeltaState
	stepsOffset    int
	hasStepsOffset bool
	savedAt        time.Time
}

// streamResumeStore retains recent delta baselines across brief WebSocket disconnects so clients
// reconnecting with `?sinceRev=N&delta=1` receive a tiny `noop` or incremental `delta` frame
// instead of re-downloading a multi-hundred-KB `init` snapshot. Zero value is ready to use.
type streamResumeStore struct {
	mu      sync.Mutex
	seq     atomic.Uint64
	entries map[uint64]*streamResumeEntry
}

func (s *streamResumeStore) nextRev() uint64 {
	return s.seq.Add(1)
}

// save records a new baseline under a fresh revision and replaces prevRev (if > 0) so each active
// WebSocket connection occupies at most one entry in the store regardless of token rate.
func (s *streamResumeStore) save(
	prevRev uint64,
	cascadeID string,
	isMessagesOnly bool,
	omitMessages bool,
	fingerprint string,
	state *streamDeltaState,
) uint64 {
	rev := s.nextRev()
	cloned := state.clone()
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		s.entries = make(map[uint64]*streamResumeEntry)
	}
	if prevRev > 0 {
		delete(s.entries, prevRev)
	}
	// Proactively prune expired baselines on every save (at most maxStreamResumeEntries=64)
	// so disconnected sessions never pin full message/planner strings waiting for the cap.
	var oldestKey uint64
	var oldestAt time.Time
	for k, v := range s.entries {
		if now.Sub(v.savedAt) > streamResumeTTL {
			delete(s.entries, k)
			continue
		}
		if oldestKey == 0 || v.savedAt.Before(oldestAt) {
			oldestKey = k
			oldestAt = v.savedAt
		}
	}
	if len(s.entries) >= maxStreamResumeEntries && oldestKey != 0 {
		delete(s.entries, oldestKey)
	}
	s.entries[rev] = &streamResumeEntry{
		cascadeID:      cascadeID,
		isMessagesOnly: isMessagesOnly,
		omitMessages:   omitMessages,
		fingerprint:    fingerprint,
		deltaState:     cloned,
		savedAt:        now,
	}
	return rev
}

// lookup retrieves and refreshes a stored delta baseline if sinceRev is valid and matches the client format.
func (s *streamResumeStore) lookup(
	sinceRev uint64,
	cascadeID string,
	isMessagesOnly bool,
	omitMessages bool,
) (streamDeltaState, string, bool) {
	if sinceRev == 0 || cascadeID == "" {
		return streamDeltaState{}, "", false
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[sinceRev]
	if !ok {
		return streamDeltaState{}, "", false
	}
	if now.Sub(entry.savedAt) > streamResumeTTL {
		delete(s.entries, sinceRev)
		return streamDeltaState{}, "", false
	}
	if entry.cascadeID != cascadeID || entry.isMessagesOnly != isMessagesOnly || entry.omitMessages != omitMessages {
		return streamDeltaState{}, "", false
	}
	entry.savedAt = now
	return entry.deltaState.clone(), entry.fingerprint, true
}

func (s *streamResumeStore) setStepsOffset(rev uint64, offset int) {
	if rev == 0 {
		return
	}
	s.mu.Lock()
	if entry, ok := s.entries[rev]; ok {
		entry.stepsOffset = offset
		entry.hasStepsOffset = true
	}
	s.mu.Unlock()
}

func (s *streamResumeStore) lookupStepsOffset(rev uint64) (int, bool) {
	if rev == 0 {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry, ok := s.entries[rev]; ok && entry.hasStepsOffset {
		return entry.stepsOffset, true
	}
	return 0, false
}

// sweepExpired deletes all stream resume entries older than streamResumeTTL.
func (s *streamResumeStore) sweepExpired(now time.Time) int {
	if s == nil {
		return 0
	}
	if now.IsZero() {
		now = time.Now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	for k, v := range s.entries {
		if v == nil || now.Sub(v.savedAt) > streamResumeTTL {
			delete(s.entries, k)
			removed++
		}
	}
	return removed
}
