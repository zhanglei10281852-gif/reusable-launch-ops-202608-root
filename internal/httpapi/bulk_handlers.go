package httpapi

import (
	"net/http"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
)

type bulkRegisterRequest struct {
	BoosterStages []registerBoosterStageRequest `json:"booster_stages"`
}

func (s *Server) bulkRegisterBoosterStages(w http.ResponseWriter, r *http.Request) {
	var input bulkRegisterRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	stages := make([]domain.BoosterStage, 0, len(input.BoosterStages))
	for _, item := range input.BoosterStages {
		stages = append(stages, domain.BoosterStage{LaunchProgramID: item.LaunchProgramID, LaunchSiteID: item.LaunchSiteID, SerialNumber: item.SerialNumber, VehicleFamily: item.VehicleFamily, FlightCount: item.FlightCount, RecoveryMassKg: item.RecoveryMassKg, ExpiresAt: item.ExpiresAt})
	}
	result, err := s.services.Catalog.BulkRegisterBoosterStages(r.Context(), stages)
	if err != nil {
		writeError(w, r, err)
		return
	}
	status := http.StatusCreated
	if result.Failed > 0 {
		status = http.StatusMultiStatus
	}
	writeJSON(w, status, result)
}

func (s *Server) startRecoveryFleetMaintenance(w http.ResponseWriter, r *http.Request) {
	recovery_fleet, err := s.services.RecoveryFleets.StartMaintenance(r.Context(), parseID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, recovery_fleet)
}

func (s *Server) completeRecoveryFleetMaintenance(w http.ResponseWriter, r *http.Request) {
	recovery_fleet, err := s.services.RecoveryFleets.CompleteMaintenance(r.Context(), parseID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, recovery_fleet)
}

func (s *Server) retireRecoveryFleet(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	recovery_fleet, err := s.services.RecoveryFleets.Retire(r.Context(), parseID(r), input.Reason)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, recovery_fleet)
}
