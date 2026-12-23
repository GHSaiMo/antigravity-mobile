package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

// WorkflowTemplate represents one reusable workflow/prompt template shown in the Workflow panel.
type WorkflowTemplate struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Subtitle       string `json:"subtitle,omitempty"`
	Icon           string `json:"icon,omitempty"`
	Color          string `json:"color,omitempty"`
	TemplatePrompt string `json:"templatePrompt"`
	InQuickMenu    bool   `json:"inQuickMenu,omitempty"`
}

// WorkflowTemplatesStore is the persisted JSON structure in workflow_templates.json.
type WorkflowTemplatesStore struct {
	Version   int                `json:"version"`
	UpdatedAt string             `json:"updatedAt,omitempty"`
	Templates []WorkflowTemplate `json:"templates"`
}

// WorkflowTemplatesResponse is returned by /gateway/workflow-templates.
type WorkflowTemplatesResponse struct {
	Templates []WorkflowTemplate `json:"templates"`
	UpdatedAt string             `json:"updatedAt,omitempty"`
}

var workflowTemplatesMu sync.RWMutex

// DefaultWorkflowTemplates returns a fresh slice of the built-in workflow presets in the gateway's active language.
func DefaultWorkflowTemplates() []WorkflowTemplate {
	return DefaultWorkflowTemplatesForLang(i18n.GetLang())
}

// DefaultWorkflowTemplatesForLang returns a fresh slice of the built-in workflow presets localized for lang.
func DefaultWorkflowTemplatesForLang(lang string) []WorkflowTemplate {
	return []WorkflowTemplate{
		{
			ID:             "code_review",
			Title:          i18n.CatFor(lang, "api.workflow.code_review.title"),
			Subtitle:       i18n.CatFor(lang, "api.workflow.code_review.subtitle"),
			Icon:           "security",
			Color:          "indigo",
			TemplatePrompt: i18n.CatFor(lang, "api.workflow.code_review.prompt"),
		},
		{
			ID:             "test_and_fix",
			Title:          i18n.CatFor(lang, "api.workflow.test_and_fix.title"),
			Subtitle:       i18n.CatFor(lang, "api.workflow.test_and_fix.subtitle"),
			Icon:           "bug",
			Color:          "green",
			TemplatePrompt: i18n.CatFor(lang, "api.workflow.test_and_fix.prompt"),
		},
		{
			ID:             "research",
			Title:          i18n.CatFor(lang, "api.workflow.research.title"),
			Subtitle:       i18n.CatFor(lang, "api.workflow.research.subtitle"),
			Icon:           "search",
			Color:          "blue",
			TemplatePrompt: i18n.CatFor(lang, "api.workflow.research.prompt"),
		},
		{
			ID:             "custom",
			Title:          i18n.CatFor(lang, "api.workflow.custom.title"),
			Subtitle:       i18n.CatFor(lang, "api.workflow.custom.subtitle"),
			Icon:           "workflow",
			Color:          "slate",
			TemplatePrompt: i18n.CatFor(lang, "api.workflow.custom.prompt"),
		},
	}
}

func getWorkflowTemplatesFilePath() string {
	return filepath.Join(config.GetDataDir(), "workflow_templates.json")
}

func loadWorkflowTemplatesForLang(lang string) ([]WorkflowTemplate, string, error) {
	workflowTemplatesMu.RLock()
	defer workflowTemplatesMu.RUnlock()

	filePath := getWorkflowTemplatesFilePath()
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultWorkflowTemplatesForLang(lang), "", nil
		}
		return nil, "", fmt.Errorf("failed to read workflow templates: %w", err)
	}

	var store WorkflowTemplatesStore
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, "", fmt.Errorf("failed to parse workflow templates: %w", err)
	}
	if store.Templates == nil {
		store.Templates = []WorkflowTemplate{}
	}
	return store.Templates, store.UpdatedAt, nil
}

func normalizeAndValidateWorkflowTemplates(raw []WorkflowTemplate) ([]WorkflowTemplate, error) {
	if len(raw) > 200 {
		return nil, fmt.Errorf("too many workflow templates (max 200)")
	}
	out := make([]WorkflowTemplate, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	nowMs := time.Now().UnixMilli()

	for i, item := range raw {
		title := strings.TrimSpace(item.Title)
		prompt := strings.TrimSpace(item.TemplatePrompt)
		if title == "" {
			return nil, fmt.Errorf("template at index %d has empty title", i)
		}
		if prompt == "" {
			return nil, fmt.Errorf("template %q has empty templatePrompt", title)
		}

		id := strings.TrimSpace(item.ID)
		if id == "" {
			id = fmt.Sprintf("wf_%d_%d", nowMs, i)
		}
		baseID := id
		suffix := 1
		for seen[id] {
			suffix++
			id = fmt.Sprintf("%s_%d", baseID, suffix)
		}
		seen[id] = true

		icon := strings.TrimSpace(item.Icon)
		if icon == "" {
			icon = "workflow"
		} else if icon == "star" {
			// Migrate deprecated star icon to Xcode build hammer icon.
			icon = "build"
		}
		color := strings.TrimSpace(item.Color)
		if color == "" {
			color = "indigo"
		}

		out = append(out, WorkflowTemplate{
			ID:             id,
			Title:          title,
			Subtitle:       strings.TrimSpace(item.Subtitle),
			Icon:           icon,
			Color:          color,
			TemplatePrompt: prompt,
			InQuickMenu:    item.InQuickMenu,
		})
	}

	// Stable partition: keep quick-menu templates first, then other templates, preserving relative order.
	quick := make([]WorkflowTemplate, 0, len(out))
	rest := make([]WorkflowTemplate, 0, len(out))
	for _, tpl := range out {
		if tpl.InQuickMenu {
			quick = append(quick, tpl)
		} else {
			rest = append(rest, tpl)
		}
	}
	return append(quick, rest...), nil
}

func saveWorkflowTemplates(raw []WorkflowTemplate) (WorkflowTemplatesResponse, error) {
	normalized, err := normalizeAndValidateWorkflowTemplates(raw)
	if err != nil {
		return WorkflowTemplatesResponse{}, err
	}

	workflowTemplatesMu.Lock()
	defer workflowTemplatesMu.Unlock()

	filePath := getWorkflowTemplatesFilePath()

	updatedAt := time.Now().UTC().Format(time.RFC3339)
	store := WorkflowTemplatesStore{
		Version:   1,
		UpdatedAt: updatedAt,
		Templates: normalized,
	}

	buf, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return WorkflowTemplatesResponse{}, fmt.Errorf("failed to encode workflow templates: %w", err)
	}

	if err := writeFileAtomicSync(filePath, buf, 0o600); err != nil {
		return WorkflowTemplatesResponse{}, fmt.Errorf("failed to replace workflow templates file: %w", err)
	}

	return WorkflowTemplatesResponse{
		Templates: normalized,
		UpdatedAt: updatedAt,
	}, nil
}

func resetWorkflowTemplatesForLang(lang string) (WorkflowTemplatesResponse, error) {
	workflowTemplatesMu.Lock()
	defer workflowTemplatesMu.Unlock()

	filePath := getWorkflowTemplatesFilePath()
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		return WorkflowTemplatesResponse{}, fmt.Errorf("failed to remove workflow templates file: %w", err)
	}

	return WorkflowTemplatesResponse{
		Templates: DefaultWorkflowTemplatesForLang(lang),
	}, nil
}

func writeWorkflowTemplatesJSON(w http.ResponseWriter, status int, v interface{}) {
	data, err := json.Marshal(v)
	if err != nil {
		writeCodedJSONError(w, http.StatusInternalServerError, "encode_failed", i18n.CatFor(responseWriterUILang(w), "api.err.encode_failed"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

// HandleWorkflowTemplates handles GET, PUT/POST, and DELETE /gateway/workflow-templates.
func (p *Proxy) HandleWorkflowTemplates(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	switch r.Method {
	case http.MethodGet:
		templates, updatedAt, err := loadWorkflowTemplatesForLang(uiLang)
		if err != nil {
			writeCodedJSONError(w, http.StatusInternalServerError, "load_failed", err.Error())
			return
		}
		writeWorkflowTemplatesJSON(w, http.StatusOK, WorkflowTemplatesResponse{
			Templates: templates,
			UpdatedAt: updatedAt,
		})

	case http.MethodPut, http.MethodPost:
		var req struct {
			Templates []WorkflowTemplate `json:"templates"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "invalid_request", "api.err.invalid_request_detail", "detail", err.Error())
			return
		}
		if req.Templates == nil {
			writeAPIError(w, r, http.StatusBadRequest, "templates_required", "api.err.templates_required")
			return
		}
		resp, err := saveWorkflowTemplates(req.Templates)
		if err != nil {
			writeCodedJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		writeWorkflowTemplatesJSON(w, http.StatusOK, resp)

	case http.MethodDelete:
		resp, err := resetWorkflowTemplatesForLang(uiLang)
		if err != nil {
			writeCodedJSONError(w, http.StatusInternalServerError, "reset_failed", err.Error())
			return
		}
		writeWorkflowTemplatesJSON(w, http.StatusOK, resp)

	default:
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
	}
}
