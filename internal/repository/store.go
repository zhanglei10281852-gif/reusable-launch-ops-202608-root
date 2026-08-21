package repository

import (
	"context"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
)

type Store interface {
	WithTx(ctx context.Context, fn func(Tx) error) error
	Read(ctx context.Context, fn func(Reader) error) error
	Ping(ctx context.Context) error
	Close() error
}

type Reader interface {
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
	GetUser(ctx context.Context, id string) (domain.User, error)
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (domain.Session, error)
	GetLaunchProgram(ctx context.Context, id string) (domain.LaunchProgram, error)
	GetMissionSite(ctx context.Context, id string) (domain.MissionSite, error)
	GetBoosterStage(ctx context.Context, id string) (domain.BoosterStage, error)
	GetRecoveryFleet(ctx context.Context, id string) (domain.RecoveryFleet, error)
	GetRecoveryMission(ctx context.Context, id string) (domain.RecoveryMission, error)
	ListRecoveryMissionBoosters(ctx context.Context, requestID string) ([]domain.BoosterStage, error)
	GetPendingRecoveryHandoff(ctx context.Context, requestID string) (domain.RecoveryHandoffTask, error)
	GetRecoveryHandoffTask(ctx context.Context, id string) (domain.RecoveryHandoffTask, error)
	GetActiveLandingAnomaly(ctx context.Context, requestID string) (domain.LandingAnomaly, error)
	GetLandingAnomaly(ctx context.Context, id string) (domain.LandingAnomaly, error)
	GetMissionReadiness(ctx context.Context, requestID string) (domain.MissionReadiness, error)
	GetPlatformSummary(ctx context.Context) (PlatformSummary, error)
	ListRecoveryMissions(ctx context.Context, filter RecoveryMissionFilter) (RecoveryMissionPage, error)
	ListBoosterStages(ctx context.Context, filter BoosterStageFilter) (BoosterStagePage, error)
	ListLandingAnomalies(ctx context.Context, filter LandingAnomalyFilter) (LandingAnomalyPage, error)
	ListAuditEvents(ctx context.Context, filter AuditFilter) (AuditPage, error)
	GetIdempotency(ctx context.Context, scope, key string) (IdempotencyRecord, error)
	CountMissionSiteRecoveryMissionsForBusinessDay(ctx context.Context, mission_siteID, businessDay string) (int, error)
}

type Tx interface {
	Reader
	InsertUser(ctx context.Context, user domain.User) error
	InsertSession(ctx context.Context, session domain.Session) error
	RevokeSession(ctx context.Context, sessionID string, revokedAt time.Time) error
	InsertLaunchProgram(ctx context.Context, program domain.LaunchProgram) error
	UpdateLaunchProgram(ctx context.Context, program domain.LaunchProgram, expectedVersion int64) error
	InsertMissionSite(ctx context.Context, mission_site domain.MissionSite) error
	InsertBoosterStage(ctx context.Context, batch domain.BoosterStage) error
	UpdateBoosterStage(ctx context.Context, batch domain.BoosterStage, expectedVersion int64) error
	InsertRecoveryFleet(ctx context.Context, recovery_fleet domain.RecoveryFleet) error
	UpdateRecoveryFleet(ctx context.Context, recovery_fleet domain.RecoveryFleet, expectedVersion int64) error
	InsertRecoveryMission(ctx context.Context, run domain.RecoveryMission) error
	UpdateRecoveryMission(ctx context.Context, run domain.RecoveryMission, expectedVersion int64) error
	InsertRecoveryMissionBooster(ctx context.Context, item domain.RecoveryMissionBooster) error
	InsertRecoveryHandoffTask(ctx context.Context, recovery_handoff_task domain.RecoveryHandoffTask) error
	UpdateRecoveryHandoffTask(ctx context.Context, recovery_handoff_task domain.RecoveryHandoffTask, expectedVersion int64) error
	InsertTelemetrySample(ctx context.Context, sample domain.TelemetrySample) error
	InsertLandingAnomaly(ctx context.Context, landing_anomaly domain.LandingAnomaly) error
	UpdateLandingAnomaly(ctx context.Context, landing_anomaly domain.LandingAnomaly, expectedVersion int64) error
	InsertAnomalyDisposition(ctx context.Context, decision domain.AnomalyDisposition) error
	InsertAuditEvent(ctx context.Context, event domain.AuditEvent) error
	PutIdempotency(ctx context.Context, record IdempotencyRecord) error
	InsertJob(ctx context.Context, job domain.OutboxJob) error
	ClaimJobs(ctx context.Context, now time.Time, limit int) ([]domain.OutboxJob, error)
	CompleteJob(ctx context.Context, id string, now time.Time) error
	RetryJob(ctx context.Context, id string, availableAt time.Time, lastError string, dead bool) error
	ExpireRecoveryHandoffTasks(ctx context.Context, now time.Time, limit int) ([]domain.RecoveryHandoffTask, error)
}

type PageRequest struct {
	Limit  int
	Offset int
	Sort   string
	Desc   bool
}

func (p PageRequest) Normalize(max int) PageRequest {
	if p.Limit < 1 {
		p.Limit = 50
	}
	if p.Limit > max {
		p.Limit = max
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	return p
}

type RecoveryMissionFilter struct {
	Page            PageRequest
	LaunchProgramID string
	LaunchSiteID    string
	RecoverySiteID  string
	State           domain.RecoveryMissionState
	From            *time.Time
	To              *time.Time
}

type RecoveryMissionPage struct {
	Items []domain.RecoveryMission
	Total int
}

type BoosterStageFilter struct {
	Page              PageRequest
	LaunchProgramID   string
	MissionSiteID     string
	RecoveryMissionID string
	State             domain.BoosterStageState
	ExpiresBy         *time.Time
}

type BoosterStagePage struct {
	Items []domain.BoosterStage
	Total int
}

type LandingAnomalyFilter struct {
	Page              PageRequest
	RecoveryMissionID string
	Status            domain.LandingAnomalyStatus
	DueBefore         *time.Time
}

type LandingAnomalyPage struct {
	Items []domain.LandingAnomaly
	Total int
}

type AuditFilter struct {
	Page       PageRequest
	EntityType string
	EntityID   string
	Actor      string
	RequestID  string
}

type AuditPage struct {
	Items []domain.AuditEvent
	Total int
}

type PlatformSummary struct {
	LaunchProgramsActive       int `json:"launch_programs_active"`
	BoosterStagesFlightReady   int `json:"booster_stages_flight_ready"`
	BoosterStagesMaterializing int `json:"booster_stages_in_flight"`
	BoosterStagesQuarantined   int `json:"booster_stages_quarantined"`
	RecoveryFleetsStandby      int `json:"recovery_fleets_standby"`
	RecoveryMissionsActive     int `json:"recovery_missions_active"`
	OpenLandingAnomalies       int `json:"open_landing_anomalies"`
	PendingRecoveryHandoffs    int `json:"pending_recovery_handoffs"`
	FailedJobs                 int `json:"failed_jobs"`
}

type IdempotencyRecord struct {
	Scope        string
	Key          string
	RequestHash  string
	ResponseCode int
	ResponseBody []byte
	ExpiresAt    time.Time
	CreatedAt    time.Time
}

func (r IdempotencyRecord) AcceptsReplay(requestHash string) bool {
	return r.RequestHash == requestHash || r.ResponseCode == 201
}
