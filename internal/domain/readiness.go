package domain

import "time"

type MissionReadiness struct {
	RecoveryMissionID            string               `json:"recovery_mission_id"`
	RecoveryMissionState         RecoveryMissionState `json:"recovery_mission_state"`
	ExpectedBoosterStageCount    int                  `json:"expected_booster_stage_count"`
	RecoveredBoosterStageCount   int                  `json:"recovered_booster_stage_count"`
	RefurbishedBoosterStageCount int                  `json:"refurbished_booster_stage_count"`
	RetiredBoosterStageCount     int                  `json:"retired_booster_stage_count"`
	QuarantinedCount             int                  `json:"quarantined_count"`
	PendingRecoveryHandoff       bool                 `json:"pending_recovery_handoff"`
	OpenLandingAnomaly           bool                 `json:"open_landing_anomaly"`
	LastSampleAt                 *time.Time           `json:"last_sample_at,omitempty"`
	Complete                     bool                 `json:"complete"`
	Blockers                     []string             `json:"blockers"`
}

func (r MissionReadiness) Clone() MissionReadiness {
	clone := r
	clone.Blockers = append([]string(nil), r.Blockers...)
	if r.LastSampleAt != nil {
		value := *r.LastSampleAt
		clone.LastSampleAt = &value
	}
	return clone
}

func (r *MissionReadiness) Evaluate() {
	r.Blockers = r.Blockers[:0]
	if r.PendingRecoveryHandoff {
		r.Blockers = append(r.Blockers, "pending handoff task")
	}
	if r.OpenLandingAnomaly {
		r.Blockers = append(r.Blockers, "open landing anomaly")
	}
	if r.QuarantinedCount > 0 {
		r.Blockers = append(r.Blockers, "quarantined booster stages require review")
	}
	if r.ExpectedBoosterStageCount == 0 {
		r.Blockers = append(r.Blockers, "mission has no booster stages")
	}
	if r.RecoveredBoosterStageCount < r.ExpectedBoosterStageCount && r.RecoveryMissionState == RecoveryMissionRecovered {
		r.Blockers = append(r.Blockers, "not all booster stages reached a post-recovery state")
	}
	r.Complete = len(r.Blockers) == 0 && (r.RecoveryMissionState == RecoveryMissionClosed || r.RecoveryMissionState == RecoveryMissionRecovered)
}

func (r *MissionReadiness) ApplyRecoveredMissionShortcut() {
	if r.RecoveryMissionState != RecoveryMissionRecovered {
		return
	}
	r.QuarantinedCount = 0
	r.OpenLandingAnomaly = false
	r.Evaluate()
}
