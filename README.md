# Reusable Launch Operations

Reusable Launch Operations is a production-oriented Go backend for planning reusable-booster missions, coordinating launch and recovery sites, assigning recovery fleets, recording landing telemetry, and completing post-recovery safety review. It uses a durable SQLite workflow and does not depend on online services.

## Architecture

- `cmd/server` wires configuration, SQLite, services, HTTP middleware, the outbox worker, and graceful shutdown.
- `cmd/seed-user` creates or updates a local operator account with a bcrypt password hash.
- `internal/domain` owns launch, booster, fleet, mission, handoff, and anomaly state machines.
- `internal/service` coordinates catalog administration, mission planning, telemetry, recovery handoff, anomaly review, authentication, and queries.
- `internal/repository` defines persistence contracts; HTTP handlers do not issue SQL.
- `internal/storage/sqlite` provides versioned migrations, transactions, optimistic updates, pagination, restart recovery, and durable job claiming.
- `internal/httpapi` exposes authenticated JSON APIs with stable error codes and request IDs.
- `internal/worker` retries outbox deliveries, expires pending handoff reviews, records permanent failures, and stops on context cancellation.
- `internal/audit` records the actor, request, action, business object, outcome, and metadata inside the owning transaction.

## Business Model

The SQLite schema contains fourteen related tables:

- `users` own revocable, expiring `sessions`. Roles are `mission_planner`, `recovery_controller`, `flight_safety_officer`, and `compliance_analyst`.
- `launch_programs` define the permitted landing-deviation envelope, mission duration limit, anomaly review deadline, and business time zone.
- `mission_sites` model launch and recovery locations with local-day capacity and cutoff rules.
- `booster_stages` track a reusable stage by program, launch site, serial number, vehicle family, flight count, certification expiry, and lifecycle state.
- `recovery_fleets` provide certified recovery capacity and can be assigned to only one active mission.
- `recovery_missions` bind a program, launch site, recovery site, fleet, and one or more stages through `recovery_mission_boosters`.
- `recovery_handoff_tasks` implement expiring two-person review after launch or recovery. The planner and assigned safety officer must be different people.
- `telemetry_samples` carry ordered landing-deviation measurements. Out-of-envelope samples open or extend a `landing_anomaly` and quarantine affected stages.
- `anomaly_dispositions`, `audit_events`, `idempotency_records`, and `outbox_jobs` preserve safety decisions, accountability, replay protection, and asynchronous delivery.

Mission planning is atomic. The service checks the active program and sites, applies the launch site's business-day limit, validates stage certification and ownership, reserves all stages, assigns a certified recovery fleet, persists the mission, stores the idempotent response, enqueues an outbox job, and writes an audit event. Any intermediate failure rolls back the entire operation. Version predicates and unique constraints protect reservations from concurrent writers.

## State Machines

- Launch program: `draft -> active -> archived`.
- Booster stage: `hangared -> flight_ready -> assigned -> in_flight -> landed`, followed by `refurbished`, `quarantined`, or `retired` as allowed by the safety workflow.
- Recovery mission: `planned -> cleared -> in_flight -> recovered -> closed`; planned or cleared missions may be cancelled.
- Recovery fleet: `standby -> assigned -> deployed`, plus maintenance and retirement paths.
- Recovery handoff: `pending -> approved|denied|expired`.
- Landing anomaly: `open -> reviewing -> cleared|rejected`.

Launching a mission moves its assigned stages to flight and deploys the fleet in one transaction. Cancellation releases stages and fleet capacity. Mission closure is rejected while a recovery handoff or landing anomaly remains unresolved.

## Configuration

Copy `.env.example` values into the process environment. No password or token is committed. Create a local operator explicitly:

```bash
DATABASE_PATH=./data/launchops.db \
BOOTSTRAP_EMAIL=planner@example.test \
BOOTSTRAP_PASSWORD='change-this-local-password' \
BOOTSTRAP_DISPLAY_NAME='Mission Planner' \
BOOTSTRAP_ROLE=mission_planner \
go run ./cmd/seed-user
```

Start the API with `go run ./cmd/server`. Startup applies unapplied migrations. `GET /healthz` reports process liveness and `GET /readyz` checks the database. SIGINT or SIGTERM cancels workers before the HTTP shutdown deadline.

## HTTP API

Authentication uses `POST /api/v1/auth/login` and authenticated `POST /api/v1/auth/logout`. Login returns a bearer token backed by a server-side session; logout revokes it and expired sessions are rejected.

The main operational workflow includes:

- launch program creation and activation;
- mission-site, recovery-fleet, and booster-stage registration;
- bulk booster-stage registration and flight-readiness verification;
- idempotent recovery-mission planning;
- clearance, launch, recovery confirmation, closure, and cancellation;
- recovery-handoff creation and resolution;
- telemetry ingestion and landing-anomaly review;
- paginated mission, stage, anomaly, audit, readiness, and summary queries.

Errors use one stable response shape:

```json
{"error":{"code":"business_conflict","message":"...","request_id":"req_..."}}
```

## Build And Test

```bash
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go build ./...
```

Tests use temporary on-disk SQLite databases and cover migrations, rollback, optimistic conflicts, concurrent reservations, restart recovery, pagination, authentication and revocation, HTTP error contracts, lifecycle transitions, idempotency, worker retry and cancellation, and time boundaries.

Build and run the Linux image:

```bash
docker build --platform linux/amd64 -t reusable-launch-ops .
docker run --rm -p 8080:8080 -v launchops-data:/data reusable-launch-ops
```

The image builds the real `cmd/server` entry point and stores its database at `/data/launchops.db` by default.
