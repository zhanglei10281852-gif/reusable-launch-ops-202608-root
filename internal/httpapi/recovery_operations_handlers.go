package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/service"
)

type createRecoveryHandoffTaskRequest struct {
	PlannerID       string `json:"planner_id"`
	SafetyOfficerID string `json:"safety_officer_id"`
	HandoffStation  string `json:"handoff_station"`
}

func (s *Server) createRecoveryHandoffTask(w http.ResponseWriter, r *http.Request) {
	var input createRecoveryHandoffTaskRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	recovery_handoff_task, err := s.services.Handoffs.CreateRecoveryHandoffTask(r.Context(), service.CreateRecoveryHandoffTaskInput{RecoveryMissionID: parseID(r), PlannerID: input.PlannerID, SafetyOfficerID: input.SafetyOfficerID, HandoffStation: input.HandoffStation})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, recovery_handoff_task)
}

type resolveRecoveryHandoffTaskRequest struct {
	Accepted bool   `json:"accepted"`
	Note     string `json:"note"`
}

func (s *Server) resolveRecoveryHandoffTask(w http.ResponseWriter, r *http.Request) {
	var input resolveRecoveryHandoffTaskRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	recovery_handoff_task, err := s.services.Handoffs.ResolveRecoveryHandoffTask(r.Context(), parseID(r), input.Accepted, input.Note)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, recovery_handoff_task)
}

type sampleRequest struct {
	TelemetryChannel      string    `json:"telemetry_channel"`
	Sequence              int64     `json:"sequence"`
	LandingDeviationValue float64   `json:"landing_deviation"`
	RecordedAt            time.Time `json:"recorded_at"`
}

func (s *Server) recordTelemetrySample(w http.ResponseWriter, r *http.Request) {
	var input sampleRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	landing_deviation, err := domain.LandingDeviationFromFloat(input.LandingDeviationValue)
	if err != nil {
		writeError(w, r, err)
		return
	}
	sample, landing_anomaly, err := s.services.Telemetry.RecordTelemetrySample(r.Context(), service.RecordTelemetrySampleInput{RecoveryMissionID: parseID(r), TelemetryChannel: input.TelemetryChannel, Sequence: input.Sequence, LandingDeviation: landing_deviation, RecordedAt: input.RecordedAt})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"sample": sample, "landing_anomaly": landing_anomaly})
}

func (s *Server) listLandingAnomalies(w http.ResponseWriter, r *http.Request) {
	dueBefore, err := parseTimeQuery(r.URL.Query().Get("due_before"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	page, err := s.services.Query.LandingAnomalies(r.Context(), repository.LandingAnomalyFilter{Page: parsePage(r), RecoveryMissionID: r.URL.Query().Get("recovery_mission_id"), Status: domain.LandingAnomalyStatus(r.URL.Query().Get("status")), DueBefore: dueBefore})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) startReview(w http.ResponseWriter, r *http.Request) {
	landing_anomaly, err := s.services.Review.StartReview(r.Context(), parseID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, landing_anomaly)
}

type decisionRequest struct {
	Decision  domain.LandingAnomalyStatus `json:"decision"`
	Rationale string                      `json:"rationale"`
}

func (s *Server) decideLandingAnomaly(w http.ResponseWriter, r *http.Request) {
	var input decisionRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	landing_anomaly, err := s.services.Review.Decide(r.Context(), service.DecideInput{LandingAnomalyID: parseID(r), Decision: input.Decision, Rationale: input.Rationale})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, landing_anomaly)
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	page, err := s.services.Query.Audit(r.Context(), repository.AuditFilter{Page: parsePage(r), EntityType: r.URL.Query().Get("entity_type"), EntityID: r.URL.Query().Get("entity_id"), Actor: r.URL.Query().Get("actor"), RequestID: r.URL.Query().Get("request_id")})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	summary, err := s.services.Query.PlatformSummary(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func queryInt(r *http.Request, key string) int {
	value, _ := strconv.Atoi(r.URL.Query().Get(key))
	return value
}
