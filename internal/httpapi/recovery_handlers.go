package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/service"
)

type planRecoveryMissionRequest struct {
	LaunchProgramID     string    `json:"launch_program_id"`
	LaunchSiteID        string    `json:"launch_site_id"`
	RecoverySiteID      string    `json:"recovery_site_id"`
	RecoveryFleetID     string    `json:"recovery_fleet_id"`
	MissionCode         string    `json:"mission_code"`
	BoosterStageIDs     []string  `json:"booster_stage_ids"`
	LaunchWindowOpensAt time.Time `json:"launch_window_opens_at"`
	RecoveryDeadlineAt  time.Time `json:"recovery_deadline_at"`
}

func (s *Server) planRecoveryMission(w http.ResponseWriter, r *http.Request) {
	var input planRecoveryMissionRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	run, err := s.services.RecoveryMissions.PlanRecoveryMission(r.Context(), service.PlanRecoveryMissionInput{LaunchProgramID: input.LaunchProgramID, LaunchSiteID: input.LaunchSiteID, RecoverySiteID: input.RecoverySiteID, RecoveryFleetID: input.RecoveryFleetID, MissionCode: input.MissionCode, BoosterStageIDs: append([]string(nil), input.BoosterStageIDs...), LaunchWindowOpensAt: input.LaunchWindowOpensAt, RecoveryDeadlineAt: input.RecoveryDeadlineAt, IdempotencyKey: r.Header.Get("Idempotency-Key")})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, run)
}

func (s *Server) getRecoveryMission(w http.ResponseWriter, r *http.Request) {
	run, items, err := s.services.Query.RecoveryMission(r.Context(), parseID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_mission": run, "booster_stages": items})
}

func (s *Server) getRecoveryMissionReadiness(w http.ResponseWriter, r *http.Request) {
	report, err := s.services.Query.GetRecoveryMissionReadiness(r.Context(), parseID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) listRecoveryMissions(w http.ResponseWriter, r *http.Request) {
	from, err := parseTimeQuery(r.URL.Query().Get("from"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	to, err := parseTimeQuery(r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	page, err := s.services.Query.RecoveryMissions(r.Context(), repository.RecoveryMissionFilter{Page: parsePage(r), LaunchProgramID: r.URL.Query().Get("launch_program_id"), LaunchSiteID: r.URL.Query().Get("launch_site_id"), RecoverySiteID: r.URL.Query().Get("recovery_site_id"), State: domain.RecoveryMissionState(r.URL.Query().Get("state")), From: from, To: to})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) clearRecoveryMission(w http.ResponseWriter, r *http.Request) {
	s.writeRecoveryMissionTransition(w, r, s.services.RecoveryMissions.ClearRecoveryMission)
}
func (s *Server) launchRecoveryMission(w http.ResponseWriter, r *http.Request) {
	s.writeRecoveryMissionTransition(w, r, s.services.RecoveryMissions.LaunchRecoveryMission)
}
func (s *Server) confirmRecoveryMissionRecovery(w http.ResponseWriter, r *http.Request) {
	s.writeRecoveryMissionTransition(w, r, s.services.RecoveryMissions.ConfirmRecoveryMissionRecovery)
}
func (s *Server) closeRecoveryMission(w http.ResponseWriter, r *http.Request) {
	s.writeRecoveryMissionTransition(w, r, s.services.RecoveryMissions.CloseRecoveryMission)
}

func (s *Server) writeRecoveryMissionTransition(w http.ResponseWriter, r *http.Request, transition func(context.Context, string) (domain.RecoveryMission, error)) {
	run, err := transition(r.Context(), parseID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) cancelRecoveryMission(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Note string `json:"note"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	run, err := s.services.RecoveryMissions.CancelRecoveryMission(r.Context(), parseID(r), input.Note)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}
