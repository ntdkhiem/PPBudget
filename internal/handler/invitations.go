package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
	"ntdkhiem/ppbudget-go/internal/middleware"
	"ntdkhiem/ppbudget-go/internal/service"
)

const invalidInvitation = "This invitation is invalid, expired, or already used. Ask the administrator for a new link."

func (h *Handler) ValidateInvitation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var body struct {
		Token string `json:"token"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil || body.Token == "" {
		writeError(w, http.StatusBadRequest, invalidInvitation)
		return
	}
	email, err := h.svc.InvitationEmail(r.Context(), body.Token)
	if errors.Is(err, apperrors.ErrNotFound) {
		writeError(w, http.StatusForbidden, invalidInvitation)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not verify this invitation.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"email": email})
}

// Read the current role for every request, including sessions issued before
// a promotion or revocation.
func (h *Handler) adminStatus(w http.ResponseWriter, r *http.Request) (bool, bool) {
	w.Header().Set("Cache-Control", "no-store")
	id, _ := middleware.GetUserID(r.Context())
	user, err := h.svc.GetUserByID(r.Context(), id)
	if errors.Is(err, apperrors.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "Sign in again.")
		return false, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not check account permissions.")
		return false, false
	}
	return user.IsAdmin, true
}

func (h *Handler) AccountRole(w http.ResponseWriter, r *http.Request) {
	if admin, ok := h.adminStatus(w, r); ok {
		writeJSON(w, http.StatusOK, map[string]bool{"is_admin": admin})
	}
}

func (h *Handler) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admin, ok := h.adminStatus(w, r)
		if !ok {
			return
		}
		if !admin {
			writeError(w, http.StatusForbidden, "Administrator access required.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) ListInvitations(w http.ResponseWriter, r *http.Request) {
	invitations, err := h.svc.ListInvitations(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not load invitations.")
		return
	}
	writeJSON(w, http.StatusOK, invitations)
}

func (h *Handler) SendInvitation(w http.ResponseWriter, r *http.Request) {
	adminID, _ := middleware.GetUserID(r.Context())
	id := chi.URLParam(r, "id")
	var body struct {
		Email string `json:"email"`
	}
	if id == "" {
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body) != nil {
			writeError(w, http.StatusBadRequest, "Enter an email address.")
			return
		}
	} else if uuid.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "Invalid invitation ID.")
		return
	}
	err := h.svc.SendInvitation(r.Context(), adminID, body.Email, id)
	switch {
	case errors.Is(err, apperrors.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "Enter a valid email address.")
	case errors.Is(err, apperrors.ErrConflict):
		writeError(w, http.StatusConflict, "Check the invitation list. This account may already exist or the invitation has changed.")
	case errors.Is(err, service.ErrInvitationDelivery):
		writeError(w, http.StatusBadGateway, "Could not send the invitation. Check email delivery and FRONTEND_URL, then try again.")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "Could not create the invitation.")
	default:
		writeJSON(w, http.StatusOK, map[string]bool{"sent": true})
	}
}

func (h *Handler) RevokeInvitation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "Invalid invitation ID.")
		return
	}
	err := h.svc.RevokeInvitation(r.Context(), id)
	if errors.Is(err, apperrors.ErrNotFound) {
		writeError(w, http.StatusNotFound, "This invitation is no longer available.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not revoke the invitation.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"revoked": true})
}
