package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"ntdkhiem/ppbudget-go/internal/ai"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
	"ntdkhiem/ppbudget-go/internal/middleware"
	"ntdkhiem/ppbudget-go/internal/repository"
	"ntdkhiem/ppbudget-go/internal/service"
)

func assistantResponse(w http.ResponseWriter, data any, err error) {
	var denial *ai.AccessError
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, data)
	case errors.Is(err, apperrors.ErrNotFound):
		writeError(w, 404, "Conversation not found.")
	case errors.Is(err, apperrors.ErrForbidden):
		writeError(w, 403, "Enable the assistant in Settings before sending messages.")
	case errors.Is(err, apperrors.ErrInvalidInput):
		writeError(w, 400, "Enter a message of up to 8,000 bytes.")
	case errors.Is(err, apperrors.ErrConflict):
		writeError(w, 409, "A reply is already in progress. Please wait before sending another message.")
	case errors.Is(err, repository.ErrAssistantLimit):
		writeError(w, 429, "Insufficient monthly budget for this request. Check usage in Settings.")
	case errors.Is(err, repository.ErrReport):
		writeError(w, 400, "Choose a supported report and a valid month through this month.")
	case errors.Is(err, service.ErrRetirementProfile):
		writeError(w, 400, "Add your birth date and gross annual income in Wealth → Profile to preview retirement.")
	case errors.Is(err, service.ErrRetirementSpend):
		writeError(w, 400, "Set annual retirement spending or monthly essentials in Wealth → Profile.")
	case errors.Is(err, service.ErrRetirementOptions):
		writeError(w, 400, "Check the retirement assumptions. Choose age 30–100, at least your current age. Extra savings require a future age.")
	case errors.Is(err, service.ErrRetirementRange):
		writeError(w, 400, "These retirement assumptions are outside the projection range. Check the return, inflation and balances.")
	case errors.Is(err, repository.ErrRetirementLimits):
		writeError(w, 503, "The current year's workplace contribution limits are unavailable. Update the server's tax limits.")
	case errors.Is(err, service.ErrSavingsOptions):
		writeError(w, 400, "Choose a cut limit from 1% to 100% and either a positive monthly amount or a single goal.")
	case errors.Is(err, service.ErrSavingsHistory):
		writeError(w, 400, "The savings plan needs activity in at least one of the last six completed months.")
	case errors.Is(err, repository.ErrSavingsGoal):
		writeError(w, 400, "Choose an existing goal due in a future month or enter a monthly amount in Edit plan.")
	case errors.Is(err, service.ErrForecastOptions):
		writeError(w, 400, "Choose 3, 6 or 12 months and up to two scenarios. Check the amounts and purchase month.")
	case errors.Is(err, service.ErrForecastHistory):
		writeError(w, 400, "The forecast needs activity in at least one of the last six completed months.")
	case errors.Is(err, service.ErrForecastCash):
		writeError(w, 400, "Enter starting cash in Edit forecast or classify a checking or savings account in Accounts.")
	case errors.Is(err, service.ErrForecastNegative):
		writeError(w, 400, "A change would take income or regular spending below zero. Reduce the adjustment in Edit forecast.")
	case errors.Is(err, service.ErrReportChanged):
		writeError(w, 409, "A report changed. Refresh the previews and review the new figures before sending.")
	case errors.Is(err, service.ErrReportSet):
		writeError(w, 400, "Choose up to four distinct reports or report months.")
	case errors.Is(err, ai.ErrQuota):
		writeError(w, 429, "API credits or quota are exhausted. Check billing and usage limits with the selected provider.")
	case errors.Is(err, ai.ErrRateLimit):
		writeError(w, 429, "The provider is temporarily rate limiting requests. Wait a moment and try again.")
	case errors.Is(err, ai.ErrSelection):
		writeError(w, 400, "Choose a configured provider and model in Settings.")
	case errors.Is(err, ai.ErrConsent):
		writeError(w, 403, "Confirm that you want to share chat messages with this cloud provider.")
	case errors.Is(err, ai.ErrChanged):
		writeError(w, 409, "Your provider or model changed. Review the selection before sending again.")
	case errors.Is(err, ai.ErrThread):
		writeError(w, 409, "Switch back to this conversation’s provider or start a new chat.")
	case errors.Is(err, ai.ErrModel):
		writeError(w, 400, "The selected model is unavailable. Check model access or choose an installed local chat model.")
	case errors.Is(err, ai.ErrKeyFormat):
		writeError(w, 502, "Check the backend API key format. Paste only the secret value, without quotes, spaces, the variable name or a Bearer prefix.")
	case errors.As(err, &denial):
		// A 401 from our own API would sign the user out of PPBudget.
		writeError(w, http.StatusBadGateway, denial.Error())
	case errors.Is(err, ai.ErrLocalTimeout):
		writeError(w, http.StatusGatewayTimeout, "Ollama timed out. The model may still be loading. Retry once it has loaded or choose a smaller model in Settings.")
	case errors.Is(err, ai.ErrLocalLength):
		writeError(w, 502, "Ollama reached the reply length limit. Ask for a shorter answer or split your question into parts.")
	case errors.Is(err, ai.ErrLocal):
		writeError(w, 502, "Ollama could not complete the request. Test the connection in Settings and check the Ollama server log.")
	case errors.Is(err, ai.ErrRejected):
		writeError(w, 502, "The provider rejected the request. Check the model or try a shorter message.")
	case errors.Is(err, ai.ErrProvider):
		writeError(w, 502, "The selected provider could not complete the request. Please try again later.")
	default:
		writeError(w, 500, "Could not complete the assistant request.")
	}
}

func (h *Handler) AssistantSettings(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetUserID(r.Context())
	if r.Method == http.MethodPut {
		var body struct {
			ai.Selection
			CloudConsent bool  `json:"cloud_consent"`
			Enabled      *bool `json:"enabled"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil || body.Enabled == nil {
			writeError(w, 400, "Specify whether to enable the assistant.")
			return
		}
		if err := h.svc.SetAssistant(r.Context(), user, *body.Enabled, body.Selection, body.CloudConsent); err != nil {
			assistantResponse(w, nil, err)
			return
		}
	}
	settings, err := h.svc.AssistantSettings(r.Context(), user)
	assistantResponse(w, settings, err)
}

func (h *Handler) OllamaModels(w http.ResponseWriter, r *http.Request) {
	models, err := h.svc.OllamaModels(r.Context())
	assistantResponse(w, models, err)
}

func (h *Handler) TestAssistant(w http.ResponseWriter, r *http.Request) {
	var selection ai.Selection
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&selection) != nil {
		assistantResponse(w, nil, ai.ErrSelection)
		return
	}
	err := h.svc.TestAssistant(r.Context(), selection)
	assistantResponse(w, map[string]bool{"connected": err == nil}, err)
}

func (h *Handler) Conversations(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetUserID(r.Context())
	items, err := h.svc.Conversations(r.Context(), user)
	assistantResponse(w, items, err)
}

func (h *Handler) Conversation(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetUserID(r.Context())
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		writeError(w, 400, "Invalid conversation.")
		return
	}
	if r.Method == http.MethodDelete {
		err := h.svc.DeleteConversation(r.Context(), user, id)
		assistantResponse(w, map[string]bool{"deleted": true}, err)
		return
	}
	messages, err := h.svc.ConversationMessages(r.Context(), user, id)
	assistantResponse(w, messages, err)
}

func (h *Handler) AssistantReport(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetUserID(r.Context())
	w.Header().Set("Cache-Control", "private, no-store")
	// Keep scenario amounts out of URLs, access logs and browser history.
	if r.Method == http.MethodPost {
		var attachment service.ReportAttachment
		var options any
		invalid := service.ErrForecastOptions
		switch r.URL.Query().Get("tool") {
		case "retirement":
			attachment.Tool = "retirement"
			options = &attachment.Retirement
			invalid = service.ErrRetirementOptions
		case "", "forecast":
			attachment.Tool = "forecast"
			options = &attachment.Forecast
		case "optimize":
			attachment.Tool = "optimize"
			options = &attachment.Savings
			invalid = service.ErrSavingsOptions
		default:
			assistantResponse(w, nil, repository.ErrReport)
			return
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if decoder.Decode(options) != nil || decoder.Decode(&struct{}{}) != io.EOF {
			assistantResponse(w, nil, invalid)
			return
		}
		report, err := h.svc.PreviewAttachment(r.Context(), user, attachment)
		assistantResponse(w, report, err)
		return
	}
	query := r.URL.Query()
	report, err := h.svc.PreviewReport(r.Context(), user, query.Get("tool"), query.Get("month"))
	assistantResponse(w, report, err)
}

func (h *Handler) Chat(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.GetUserID(r.Context())
	var body struct {
		ai.Selection
		ConversationID string                     `json:"conversation_id"`
		Message        string                     `json:"message"`
		Report         *service.ReportAttachment  `json:"report"`
		Reports        []service.ReportAttachment `json:"reports"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 50000))
	if decoder.Decode(&body) != nil || decoder.Decode(&struct{}{}) != io.EOF ||
		(body.Report != nil && body.Reports != nil) ||
		(body.ConversationID != "" && uuid.Validate(body.ConversationID) != nil) {
		writeError(w, 400, "Invalid chat request.")
		return
	}
	// Keep clients using the original single-report request working.
	if body.Report != nil {
		body.Reports = []service.ReportAttachment{*body.Report}
	}
	id, reply, err := h.svc.ChatWithReports(r.Context(), user, body.ConversationID, body.Message, body.Selection, body.Reports)
	assistantResponse(w, map[string]string{"conversation_id": id, "reply": reply}, err)
}
