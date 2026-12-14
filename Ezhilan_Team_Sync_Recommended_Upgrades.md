# Ezhilan Team Sync Server --- Recommended Corrections & Feature Upgrades

> Purpose: Strengthen the existing Team Sync Server master plan before
> implementation.
>
> Scope: This document contains recommended corrections and additions.
> It does not authorize implementation or replace the original master
> plan.

## 1. Core Architecture Principles

Adopt these principles across the design:

1.  **Central coordination, local execution:** The server coordinates
    project state, permissions, events, contracts, and task ownership.
    Each Ezhilan instance remains responsible for its own machine,
    execution environment, and source code.
2.  **Server as shared source of truth:** The server maintains the
    authoritative shared project metadata and accepted event history.
3.  **Project isolation by default:** Every resource and operation must
    be scoped to a project and checked against the caller's membership
    and permissions.
4.  **Durability before real-time delivery:** WebSockets provide fast
    notifications, but durable storage and replay---not the socket
    connection---guarantee that updates are not lost.
5.  **Explicit conflict handling:** Concurrent changes must be detected
    and resolved deliberately. Never silently discard a teammate's work.
6.  **Human control for consequential actions:** Keep approval gates for
    sensitive actions such as locking contracts, changing ownership,
    accepting breaking changes, and merging integration work.

## 2. Critical Corrections to the Existing Plan

### 2.1 Replace ambiguous Last-Write-Wins conflict handling

The current plan mentions vector clocks, last-write-wins, and manual
override together. Define exactly when each mechanism applies.

Recommended approach:

-   Use optimistic concurrency with an expected entity revision on every
    update.
-   Reject or flag an update when its base revision is stale.
-   Detect concurrent edits rather than choosing a winner based only on
    timestamps.
-   Use a three-way merge for supported structured data when a safe
    merge is possible.
-   Require human resolution when automatic merging is unsafe or
    ambiguous.
-   Preserve both conflicting versions and the resolution record.
-   Record who resolved the conflict, when, and which version was
    selected or merged.

**Important:** Do not use timestamps as the sole authority for conflict
resolution. Clock skew and simultaneous edits make that unsafe.

### 2.2 Introduce a durable event log

Separate durable state changes from real-time message delivery.

Every accepted state-changing operation should create an immutable event
containing:

-   Unique event ID.
-   Project ID.
-   Event type and schema version.
-   Actor/member ID and Ezhilan instance ID.
-   Entity type and entity ID.
-   Entity revision before and after the change.
-   Server-assigned sequence number.
-   Creation/acceptance timestamp.
-   Correlation ID and causation ID where applicable.
-   Minimal payload or a reference to the stored change.

Required behavior:

-   Persist the event before acknowledging success.
-   Deliver event notifications to connected clients after persistence.
-   Let clients acknowledge the highest contiguous sequence they have
    processed.
-   Resume missed events from the last acknowledged sequence after
    reconnecting.
-   Make event processing idempotent so retries do not apply the same
    change twice.
-   Retain enough event history to support recovery and auditing.
-   Define event retention and archival policies.

WebSocket delivery should be treated as a notification channel. The
durable event log is the recovery mechanism.

### 2.3 Add project-level isolation

Add a first-class `Project` entity and scope all shared resources to it.

Each project should have:

-   `project_id`
-   Name and description
-   Owner/creator
-   Membership list and roles
-   Project status
-   Blueprint revision
-   Creation and update timestamps
-   Configuration and policy settings

All blueprints, contracts, messages, tasks, conflicts, approvals, and
events must include a `project_id`.

Enforce authorization on the server for every request and WebSocket
subscription. Never rely on client-side filtering to provide isolation.

### 2.4 Strengthen authentication and authorization

Recommended changes:

-   Generate high-entropy API keys and store only secure hashes
    server-side.
-   Display a newly generated secret only once.
-   Store client credentials in a dedicated secure configuration
    location, such as `~/.config/ezhilan/sync.env`, with restrictive
    file permissions.
-   Issue short-lived access tokens.
-   Use refresh-token rotation, revocation, and session/device tracking
    if refresh tokens are introduced.
-   Avoid putting JWTs or API keys in URL query parameters; use
    authorization headers or a secure WebSocket authentication
    handshake.
-   Authorize every action against both project membership and role
    permissions.
-   Add per-user, per-instance, and per-project rate limits.
-   Record security-relevant actions in an audit log.
-   Redact secrets and sensitive payloads from logs.
-   Use TLS in production and validate certificates.
-   Define credential revocation for lost devices or removed teammates.

CORS is not an authorization mechanism. Restrict origins where browser
clients exist, but enforce authentication and authorization
independently.

### 2.5 Add durable persistence and recovery

The proposed in-memory plus JSON persistence is suitable only for a
limited prototype.

Recommended storage progression:

-   **Prototype:** SQLite with transactions and migrations.
-   **Larger deployment:** PostgreSQL when concurrent usage, operational
    needs, or deployment scale justify it.
-   Keep storage access behind a repository/store interface so the
    backend can change without rewriting business logic.

Add:

-   Atomic state updates and event writes.
-   Database migrations and schema versioning.
-   Automated backups and restore testing.
-   Startup integrity checks.
-   Defined recovery behavior after an interrupted write.
-   Retention and archival policies.
-   Disk-space and database-health monitoring.

Do not claim high availability until replication, failover, and recovery
have actually been implemented and tested.

### 2.6 Define offline and reconnect behavior

A disconnected Ezhilan should be able to continue local work without
pretending that its shared changes have already been accepted.

Recommended behavior:

1.  Persist local pending operations in a durable client-side queue.
2.  Mark those operations as **pending sync** in the TUI.
3.  Reconnect with the last acknowledged server sequence and local
    pending-operation IDs.
4.  Pull and apply missing server events.
5.  Submit pending operations with their original base revisions and
    idempotency keys.
6.  Let the server accept, reject, or flag each operation as a conflict.
7.  Show the result and required action to the user.

Use exponential backoff with jitter for reconnect attempts. Avoid
infinite rapid retry loops.

## 3. New Features to Add

### 3.1 Intelligent Work Allocation

Add a coordinator-assisted assignment system.

The system should consider:

-   Member-declared skills and experience.
-   Current workload and active task count.
-   Task complexity and estimated effort.
-   Dependencies and critical-path constraints.
-   Availability and declared capacity.
-   Ownership preferences.
-   Required review or integration skills.

Expected output:

-   Recommended task assignments.
-   Reason for each recommendation.
-   Dependency-aware execution order.
-   Workload balance view.
-   Warnings for overloaded members or missing capabilities.

**Control:** Recommendations should not silently assign or reassign
work. Team policy should determine whether a human must approve
assignments.

### 3.2 Shared Project Memory

Provide a project-scoped knowledge area containing approved, durable
collaboration context.

It may include:

-   Architecture decisions and their rationale.
-   Project requirements and acceptance criteria.
-   Agreed API and data contracts.
-   Coding conventions and repository guidance.
-   Important discoveries and resolved blockers.
-   Integration notes and known limitations.
-   Links or references to relevant commits, issues, and documents.

Requirements:

-   Distinguish approved facts from proposals and agent-generated
    suggestions.
-   Track author, source, timestamp, and revision.
-   Support search and retrieval by project.
-   Allow correction, supersession, and archival.
-   Apply project permissions to every memory item.
-   Do not store secrets or unnecessary private data.

### 3.3 Integration Intelligence

Add automated checks that compare implementations against agreed
contracts.

Potential checks:

-   API route and method mismatches.
-   Request/response schema drift.
-   Type and interface incompatibilities.
-   Missing required fields.
-   Breaking changes to locked contracts.
-   Dependency version mismatches.
-   Missing integration tests.
-   Inconsistent module assumptions.

Each finding should include:

-   Affected modules and contract.
-   Severity and confidence.
-   Evidence, such as file paths, symbols, or test output.
-   Suggested resolution.
-   Whether human approval is required.

Do not treat an AI-generated finding as proof. Where possible, validate
it with deterministic parsers, builds, schema checks, or tests.

### 3.4 Cross-Agent Review

Allow one Ezhilan instance to review another instance's proposed work.

Review stages:

1.  Author instance submits a change summary and relevant commit or diff
    reference.
2.  Reviewer instance receives the agreed requirements and contracts.
3.  Reviewer checks correctness, compatibility, security-sensitive
    changes, and test coverage.
4.  Findings are returned with evidence and severity.
5.  Author addresses findings or requests a human decision.
6.  Approval status is recorded before integration.

Keep review separate from merge authority. A review result must not
automatically merge code unless the project explicitly enables that
policy.

### 3.5 Project Recovery and Task Handover

Support safe reassignment when a teammate disconnects, becomes
unavailable, or cannot complete a task.

Store a handover record containing:

-   Task ID and current owner.
-   Current status and last known progress.
-   Completed work and remaining work.
-   Relevant decisions and blockers.
-   Files, branches, commits, and test results.
-   Required next steps.
-   Handover author and timestamp.

A new owner must explicitly accept the handover. Preserve the previous
owner's work and history; do not overwrite their local workspace.

## 4. Additional Data Model Requirements

Extend the existing models with the following fields where appropriate.

### Project

-   `id`
-   `name`
-   `owner_id`
-   `status`
-   `created_at`
-   `updated_at`
-   `policy`

### Membership

-   `id`
-   `project_id`
-   `member_id`
-   `role`
-   `status`
-   `joined_at`
-   `revoked_at`

### Event

-   `id`
-   `project_id`
-   `sequence`
-   `event_type`
-   `schema_version`
-   `actor_id`
-   `instance_id`
-   `entity_type`
-   `entity_id`
-   `base_revision`
-   `new_revision`
-   `payload`
-   `correlation_id`
-   `causation_id`
-   `created_at`

### Entity revision metadata

For mutable shared entities, include:

-   `revision`
-   `updated_by`
-   `updated_at`
-   `last_event_id`

Use vector clocks only if the implementation genuinely needs to track
causality across independently changing replicas. Do not add them as
decorative metadata.

### Task additions

-   `project_id`
-   `owner_id`
-   `created_by`
-   `priority`
-   `complexity`
-   `estimated_effort`
-   `dependencies`
-   `acceptance_criteria`
-   `base_revision`
-   `idempotency_key`
-   `started_at`
-   `completed_at`
-   `handover_record_id`

### Audit record

-   `id`
-   `project_id`
-   `actor_id`
-   `action`
-   `resource_type`
-   `resource_id`
-   `result`
-   `timestamp`
-   `correlation_id`
-   Redacted metadata sufficient for investigation

## 5. API and Protocol Improvements

Keep the existing REST and WebSocket design, but define consistent
behavior.

### API conventions

-   Include `project_id` in resource paths or enforce an equally
    explicit project scope.
-   Use entity revisions or ETags for optimistic concurrency.
-   Return structured error codes for stale revisions, permission
    failures, validation errors, and conflicts.
-   Support idempotency keys for retryable state-changing requests.
-   Paginate message, event, task, and audit-history endpoints.
-   Version event payload schemas independently from the HTTP API where
    necessary.
-   Define request-size limits and payload validation.
-   Document which operations require human approval.

### Suggested additional endpoints

  ----------------------------------------------------------------------------------------------------------
  Method                  Path                                                       Purpose
  ----------------------- ---------------------------------------------------------- -----------------------
  `GET`                   `/api/v1/projects`                                         List projects available
                                                                                     to the caller

  `POST`                  `/api/v1/projects`                                         Create a project

  `GET`                   `/api/v1/projects/:project_id/members`                     List project members

  `POST`                  `/api/v1/projects/:project_id/members`                     Invite or add a member

  `DELETE`                `/api/v1/projects/:project_id/members/:member_id`          Remove a member

  `GET`                   `/api/v1/projects/:project_id/events`                      Replay events from a
                                                                                     sequence

  `POST`                  `/api/v1/projects/:project_id/events/ack`                  Acknowledge processed
                                                                                     events

  `GET`                   `/api/v1/projects/:project_id/audit`                       Read authorized audit
                                                                                     history

  `POST`                  `/api/v1/projects/:project_id/tasks/:id/handover`          Propose a task handover

  `POST`                  `/api/v1/projects/:project_id/tasks/:id/accept-handover`   Accept a handover

  `GET`                   `/api/v1/projects/:project_id/integration/report`          Retrieve integration
                                                                                     findings
  ----------------------------------------------------------------------------------------------------------

These are proposed additions, not a requirement to implement every
endpoint in the first milestone.

### WebSocket improvements

-   Authenticate without query-string tokens.
-   Subscribe only to explicitly authorized project channels.
-   Include event IDs and sequence numbers in notifications.
-   Support reconnect and replay from the durable event log.
-   Define message-size limits and heartbeat timeouts.
-   Handle duplicate and out-of-order notifications safely.
-   Treat notifications as hints to fetch authoritative state when
    needed.

## 6. TUI Improvements

In addition to the existing `/sync-*` commands, consider:

  Command               Purpose
  --------------------- --------------------------------------------
  `/team`               Show current project and members
  `/team-projects`      List accessible projects
  `/team-tasks`         Show assignments, status, and dependencies
  `/team-assign`        Propose or approve task assignment
  `/team-memory`        Search approved project memory
  `/team-contracts`     Inspect contract status and revisions
  `/team-review`        View cross-agent review findings
  `/team-integration`   Show integration readiness and blockers
  `/team-handover`      Review or accept a task handover
  `/team-audit`         Show authorized project activity

TUI status should distinguish:

-   Connected / disconnected.
-   Last successful sync.
-   Pending local operations.
-   Last acknowledged event sequence.
-   Unresolved conflicts.
-   Failed operations requiring attention.

Do not make the interface report a change as synchronized until the
server has acknowledged it.

## 7. Testing and Reliability Requirements

Expand the original test plan with the following cases.

### Correctness

-   Concurrent updates to the same entity.
-   Stale revision rejection.
-   Safe three-way merge.
-   Duplicate event delivery.
-   Out-of-order event delivery.
-   Idempotent request retries.
-   Event replay after reconnect.
-   Partial event acknowledgement.
-   Contract breaking-change detection.

### Security

-   Cross-project data access attempts.
-   Unauthorized WebSocket subscriptions.
-   Revoked API key and session behavior.
-   Expired token behavior.
-   Role-permission matrix.
-   Rate-limit enforcement.
-   Secret redaction in logs.
-   Malformed and oversized payloads.

### Failure recovery

-   Server restart during active updates.
-   Client disconnect during submission.
-   Database interruption or write failure.
-   Reconnect after a long offline period.
-   Duplicate pending operations after restart.
-   Backup restoration.
-   Disk-full and storage-health behavior.

### Scale and performance

Test with progressively larger numbers of:

-   Projects.
-   Connected clients.
-   Events per project.
-   Concurrent updates.
-   Message subscribers.
-   Replayed events.

Measure latency, memory, CPU, database growth, and recovery time. Set
explicit targets only after establishing a baseline and expected
deployment size.

## 8. Revised Implementation Order

Build a reliable foundation before adding advanced intelligence.

1.  **Models and project isolation:** Project, membership, revisions,
    validation, and permission model.
2.  **Persistence:** SQLite schema, migrations, transactions, repository
    interfaces, and backup basics.
3.  **Authentication and authorization:** API keys, sessions/tokens,
    RBAC, project checks, and audit records.
4.  **Durable event system:** Event log, sequence numbers, idempotency,
    acknowledgements, and replay.
5.  **HTTP and WebSocket server:** Authenticated routes, authorized
    subscriptions, notifications, and reconnect support.
6.  **Core collaboration:** Blueprint, contracts, messaging, task state,
    and approvals.
7.  **Conflict handling:** Optimistic concurrency, conflict records,
    safe merges, and human resolution.
8.  **Client sync agent:** Durable pending queue, replay, retry policy,
    and truthful TUI status.
9.  **End-to-end reliability:** Multi-instance tests, restart tests,
    security tests, and load tests.
10. **Intelligent work allocation:** Skill/workload-aware
    recommendations and approval workflow.
11. **Shared project memory:** Approved knowledge, provenance, search,
    and access control.
12. **Integration intelligence and cross-agent review:** Deterministic
    checks plus evidence-backed agent review.
13. **Handover and recovery:** Task transfer, acceptance, and continuity
    records.
14. **Production hardening:** Monitoring, backups, deployment
    documentation, operational runbooks, and security review.

## 9. Definition of Done

Do not consider Team Sync ready for team use until all applicable
criteria are verified:

-   [ ] Multiple Ezhilan instances can join the same project securely.
-   [ ] A member cannot read or modify another project's data without
    authorization.
-   [ ] Shared state survives a server restart.
-   [ ] Accepted changes are durably recorded before success is
    returned.
-   [ ] Reconnecting clients can recover missed events.
-   [ ] Duplicate requests and events do not create duplicate effects.
-   [ ] Concurrent edits are detected and never silently overwrite one
    another.
-   [ ] Contract changes are versioned and breaking changes are visible.
-   [ ] Task ownership and approvals are auditable.
-   [ ] Offline changes are visibly pending until accepted by the
    server.
-   [ ] Credentials can be revoked.
-   [ ] Backups can be restored successfully.
-   [ ] Automated tests cover the core correctness, security, and
    recovery paths.
-   [ ] Operational logs do not expose credentials or sensitive data.

## 10. Decisions to Confirm Before Implementation

Resolve these design choices before coding:

1.  **Hosting:** Start with one self-hosted central server; define a
    deployment path for a VPS later.
2.  **Database:** Use SQLite for the initial implementation, behind an
    interface that permits PostgreSQL later.
3.  **Credentials:** Use a dedicated sync credential store with
    restrictive permissions; do not reuse unrelated Telegram
    credentials.
4.  **Transport:** Use HTTPS/WSS with valid TLS in production. Local
    development may use localhost without exposing the service publicly.
5.  **Project membership:** Define who can create projects, invite
    members, change roles, and remove members.
6.  **Offline policy:** Decide which operations may be queued offline
    and which require a live server.
7.  **Approval policy:** Define which task, contract, and integration
    actions require human approval.
8.  **Retention:** Define event, message, audit, and project-memory
    retention.
9.  **Deployment target:** Define expected initial team size and
    connected-instance count before setting performance targets.

## 11. Implementation Guardrails for the Coding Agent

Before making code changes:

-   Inspect the existing repository and identify existing team,
    blueprint, contract, messaging, integration, and coordinator
    implementations.
-   Reuse existing components where appropriate; do not create parallel
    systems that duplicate current functionality.
-   Produce a repository-specific implementation map and identify files
    that will change.
-   Identify migration and backward-compatibility risks.
-   Present the revised architecture and implementation milestones for
    approval if they materially differ from this plan.

During implementation:

-   Work in small, testable milestones.
-   Add tests alongside each feature.
-   Keep interfaces and storage boundaries explicit.
-   Never log credentials or sensitive payloads.
-   Do not silently weaken authorization or conflict checks to make
    tests pass.
-   Do not claim a feature is complete without test evidence.

At each milestone, report:

-   Files changed.
-   Behavior implemented.
-   Tests executed and their results.
-   Known limitations.
-   Security and migration considerations.
-   The next milestone.

------------------------------------------------------------------------

## Final Recommendation

Prioritize **project isolation, durable persistence, event replay,
authorization, and safe conflict handling** before advanced agent
intelligence.

The long-term goal is not merely to synchronize Ezhilan instances. It is
to create a dependable distributed collaboration layer in which
autonomous instances can coordinate, share approved project knowledge,
divide work, review one another's output, and integrate changes while
preserving local execution autonomy and human control.
