package httpapi

import (
	"net/http"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
)

type createLaunchProgramRequest struct {
	Code                    string  `json:"code"`
	Name                    string  `json:"name"`
	MinimumLandingDeviation float64 `json:"minimum_landing_deviation"`
	MaximumLandingDeviation float64 `json:"maximum_landing_deviation"`
	MaxMissionDurationHours int     `json:"max_mission_duration_hours"`
	ReviewHours             int     `json:"review_hours"`
	BusinessTimezone        string  `json:"business_timezone"`
}

func (s *Server) createLaunchProgram(w http.ResponseWriter, r *http.Request) {
	var input createLaunchProgramRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	minimum, err := domain.LandingDeviationFromFloat(input.MinimumLandingDeviation)
	if err != nil {
		writeError(w, r, err)
		return
	}
	maximum, err := domain.LandingDeviationFromFloat(input.MaximumLandingDeviation)
	if err != nil {
		writeError(w, r, err)
		return
	}
	rangeValue, err := domain.NewLandingEnvelope(minimum, maximum)
	if err != nil {
		writeError(w, r, err)
		return
	}
	program, err := s.services.Catalog.CreateLaunchProgram(r.Context(), domain.LaunchProgram{Code: input.Code, Name: input.Name, LandingDeviation: rangeValue, MaxMissionDuration: time.Duration(input.MaxMissionDurationHours) * time.Hour, AnomalyReviewDeadline: time.Duration(input.ReviewHours) * time.Hour, BusinessTimezone: input.BusinessTimezone})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, program)
}

func (s *Server) activateLaunchProgram(w http.ResponseWriter, r *http.Request) {
	program, err := s.services.Catalog.ActivateLaunchProgram(r.Context(), parseID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, program)
}

type createMissionSiteRequest struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Timezone   string `json:"timezone"`
	DailyLimit int    `json:"daily_limit"`
	CutoffHour int    `json:"cutoff_hour"`
}

func (s *Server) createMissionSite(w http.ResponseWriter, r *http.Request) {
	var input createMissionSiteRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	mission_site, err := s.services.Catalog.CreateMissionSite(r.Context(), domain.MissionSite{Code: input.Code, Name: input.Name, Timezone: input.Timezone, DailyLimit: input.DailyLimit, CutoffHour: input.CutoffHour})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, mission_site)
}

type createRecoveryFleetRequest struct {
	FleetCode          string    `json:"fleet_code"`
	RecoveryCapacityKg int       `json:"recovery_capacity_kg"`
	CertificationDueAt time.Time `json:"certification_due_at"`
	LastInspectionAt   time.Time `json:"last_inspected_at"`
}

func (s *Server) createRecoveryFleet(w http.ResponseWriter, r *http.Request) {
	var input createRecoveryFleetRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	recovery_fleet, err := s.services.Catalog.CreateRecoveryFleet(r.Context(), domain.RecoveryFleet{FleetCode: input.FleetCode, RecoveryCapacityKg: input.RecoveryCapacityKg, CertificationDueAt: input.CertificationDueAt, LastInspectionAt: input.LastInspectionAt})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, recovery_fleet)
}

type registerBoosterStageRequest struct {
	LaunchProgramID string    `json:"launch_program_id"`
	LaunchSiteID    string    `json:"launch_site_id"`
	SerialNumber    string    `json:"serial_number"`
	VehicleFamily   string    `json:"vehicle_family"`
	FlightCount     int       `json:"flight_count"`
	RecoveryMassKg  int       `json:"recovery_mass_kg"`
	ExpiresAt       time.Time `json:"expires_at"`
}

func (s *Server) registerBoosterStage(w http.ResponseWriter, r *http.Request) {
	var input registerBoosterStageRequest
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	batch, err := s.services.Catalog.RegisterBoosterStage(r.Context(), domain.BoosterStage{LaunchProgramID: input.LaunchProgramID, LaunchSiteID: input.LaunchSiteID, SerialNumber: input.SerialNumber, VehicleFamily: input.VehicleFamily, FlightCount: input.FlightCount, RecoveryMassKg: input.RecoveryMassKg, ExpiresAt: input.ExpiresAt})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, batch)
}

func (s *Server) verifyBoosterStage(w http.ResponseWriter, r *http.Request) {
	batch, err := s.services.Catalog.VerifyBoosterStage(r.Context(), parseID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}
