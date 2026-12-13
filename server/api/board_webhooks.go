package api

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/mattermost/focalboard/server/model"
	"github.com/mattermost/focalboard/server/services/audit"
	"github.com/mattermost/focalboard/server/services/webhook"
)

func (a *API) registerBoardWebhookRoutes(r *mux.Router) {
	const path = "/boards/{boardID}/webhooks"
	handler := a.sessionRequired(a.handleBoardWebhooks)
	r.HandleFunc(path, handler).Methods("GET", "POST")
	r.HandleFunc(path+"/{hookID}", handler).Methods("PUT", "DELETE")
	r.HandleFunc(path+"/{hookID}/test", handler).Methods("POST")
}

func (a *API) boardWebhooksEnabled() bool {
	return !a.MattermostAuth && a.singleUserToken == "" && a.app.Webhooks().Enabled()
}

func (a *API) handleBoardWebhooks(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !a.boardWebhooksEnabled() {
		http.NotFound(w, r)
		return
	}
	vars := mux.Vars(r)
	boardID, id := vars["boardID"], vars["hookID"]
	if !a.permissions.HasPermissionToBoard(getUserID(r), boardID, model.PermissionManageBoardRoles) {
		a.errorResponse(w, r, model.NewErrForbidden("board administrator required"))
		return
	}
	board, err := a.app.GetBoard(boardID)
	if err != nil {
		a.errorResponse(w, r, err)
		return
	}
	rec := a.makeAuditRecord(r, "boardWebhook", audit.Fail)
	defer a.audit.LogRecord(audit.LevelModify, rec)
	rec.AddMeta("boardID", boardID)
	rec.AddMeta("method", r.Method)
	client := a.app.Webhooks()
	var result any = struct{}{}
	switch {
	case r.Method == http.MethodGet:
		result, err = client.List(boardID)
	case r.Method == http.MethodDelete:
		err = client.Delete(boardID, id)
	case r.Method == http.MethodPost && id != "":
		err = client.Test(r.Context(), board, id)
	default:
		var input webhook.Input
		body, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
		if readErr != nil || json.Unmarshal(body, &input) != nil {
			a.errorResponse(w, r, model.NewErrBadRequest("invalid webhook"))
			return
		}
		err = client.Save(boardID, id, input)
	}
	if err != nil {
		a.errorResponse(w, r, err)
		return
	}
	data, err := json.Marshal(result)
	if err != nil {
		a.errorResponse(w, r, err)
		return
	}
	jsonBytesResponse(w, http.StatusOK, data)
	rec.Success()
}
