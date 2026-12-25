package agentstore_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"felix-room-ops-core/internal/agent"
	"felix-room-ops-core/internal/agent/agentstore"
	"felix-room-ops-core/internal/store"
)

func TestPGAgentStore_RunAuditPolicyRoundTrip(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pg, err := store.OpenPG(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPG: %v", err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	st := agentstore.New(pg.DB())

	var b [6]byte
	_, _ = rand.Read(b[:])
	suffix := hex.EncodeToString(b[:])
	runID := "run-" + suffix
	roomID := "room-" + suffix
	now := time.Now().UTC()
	t.Cleanup(func() {
		_, _ = pg.DB().ExecContext(context.Background(), `DELETE FROM agent_runs WHERE run_id = $1`, runID)
		_, _ = pg.DB().ExecContext(context.Background(), `DELETE FROM agent_audit WHERE room_id = $1`, roomID)
		_, _ = pg.DB().ExecContext(context.Background(), `DELETE FROM agent_policies WHERE room_id = $1`, roomID)
	})

	run := agent.Run{
		ID: runID, RoomID: roomID, PlayerID: "p0", ViewerID: "p0",
		Scenario: agent.ScenarioOps, Status: agent.RunAwaitingApproval,
		RoomVersion:   agent.RoomVersion{Phase: "night", Round: 1, LatestSeq: 1},
		Draft:         &agent.Draft{ID: "draft-1", Kind: "config_change", Summary: "dry-run"},
		PromptVersion: 1, Model: "rule-based", CreatedAt: now, UpdatedAt: now,
	}
	if err := st.CreateRun(ctx, run); err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	got, err := st.GetRun(ctx, runID)
	if err != nil || got.ID != runID || got.Draft == nil || got.RoomVersion.LatestSeq != 1 {
		t.Fatalf("GetRun = %+v err=%v", got, err)
	}
	updated, err := st.UpdateRun(ctx, runID, func(r *agent.Run) error {
		r.Status = agent.RunExecuted
		r.Decision = &agent.Decision{Kind: "approve", ActorID: "p0", At: now}
		return nil
	})
	if err != nil || updated.Status != agent.RunExecuted || updated.Decision == nil {
		t.Fatalf("UpdateRun = %+v err=%v", updated, err)
	}
	list, err := st.ListRuns(ctx, roomID, agent.ListFilter{Status: string(agent.RunExecuted), Limit: 10})
	if err != nil || len(list) != 1 || list[0].ID != runID {
		t.Fatalf("ListRuns = %+v err=%v", list, err)
	}

	entry := agent.AuditEntry{ID: "audit-" + suffix, RoomID: roomID, RunID: runID, ActorID: "p0", ViewerID: "p0", Action: "approved", At: now}
	if err := st.AppendAudit(ctx, entry); err != nil {
		t.Fatalf("AppendAudit: %v", err)
	}
	audit, err := st.ListAudit(ctx, roomID, 10)
	if err != nil || len(audit) != 1 || audit[0].Action != "approved" {
		t.Fatalf("ListAudit = %+v err=%v", audit, err)
	}

	policy := agent.DelegationPolicy{RoomID: roomID, PlayerID: "p0", Enabled: true, Fallback: agent.FallbackFollow, UpdatedAt: now}
	if err := st.UpsertPolicy(ctx, policy); err != nil {
		t.Fatalf("UpsertPolicy: %v", err)
	}
	gotPolicy, err := st.GetPolicy(ctx, roomID, "p0")
	if err != nil || gotPolicy.Fallback != agent.FallbackFollow || !gotPolicy.Enabled {
		t.Fatalf("GetPolicy = %+v err=%v", gotPolicy, err)
	}
}
