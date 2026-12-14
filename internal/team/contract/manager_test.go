package contract

import (
	"testing"
	"time"
)

func TestManagerCreateContract(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	con, err := m.CreateContract("proj-1", "User API", "api", "User authentication API", "mod-1", "mod-2", `{"type": "object"}`, "openapi", "m-1", "Alice")
	if err != nil {
		t.Fatalf("create contract: %v", err)
	}
	if con.ID == "" {
		t.Error("expected contract ID to be assigned")
	}
	if con.Status != ContractProposed {
		t.Errorf("expected status proposed, got %s", con.Status)
	}
	if con.ModuleA != "mod-1" {
		t.Errorf("expected module_a mod-1, got %s", con.ModuleA)
	}
	if con.ModuleB != "mod-2" {
		t.Errorf("expected module_b mod-2, got %s", con.ModuleB)
	}
	if con.Version != 1 {
		t.Errorf("expected version 1, got %d", con.Version)
	}
}

func TestManagerGetContract(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	con, _ := m.CreateContract("proj-1", "Test API", "api", "desc", "mod-1", "mod-2", `{}`, "json", "m-1", "Alice")

	found, ok := m.GetContract(con.ID)
	if !ok {
		t.Fatal("expected to find contract")
	}
	if found.ID != con.ID {
		t.Errorf("expected contract %s, got %s", con.ID, found.ID)
	}
}

func TestManagerGetAllContracts(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.CreateContract("proj-1", "Z API", "api", "desc", "mod-1", "mod-2", `{}`, "json", "m-1", "Alice")
	m.CreateContract("proj-1", "A Schema", "schema", "desc", "mod-2", "mod-3", `{}`, "json", "m-2", "Bob")
	m.CreateContract("proj-1", "M Interface", "interface", "desc", "mod-1", "mod-3", `{}`, "typescript", "m-1", "Alice")

	contracts := m.GetAllContracts()
	if len(contracts) != 3 {
		t.Errorf("expected 3 contracts, got %d", len(contracts))
	}
	if contracts[0].Name != "A Schema" {
		t.Errorf("expected first contract to be A Schema (sorted), got %s", contracts[0].Name)
	}
}

func TestManagerGetContractsByModule(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.CreateContract("proj-1", "API 1", "api", "desc", "mod-1", "mod-2", `{}`, "json", "m-1", "Alice")
	m.CreateContract("proj-1", "API 2", "api", "desc", "mod-2", "mod-3", `{}`, "json", "m-2", "Bob")
	m.CreateContract("proj-1", "API 3", "api", "desc", "mod-1", "mod-3", `{}`, "json", "m-1", "Alice")

	mod1Contracts := m.GetContractsByModule("mod-1")
	if len(mod1Contracts) != 2 {
		t.Errorf("expected 2 contracts for mod-1, got %d", len(mod1Contracts))
	}

	mod2Contracts := m.GetContractsByModule("mod-2")
	if len(mod2Contracts) != 2 {
		t.Errorf("expected 2 contracts for mod-2, got %d", len(mod2Contracts))
	}

	mod3Contracts := m.GetContractsByModule("mod-3")
	if len(mod3Contracts) != 2 {
		t.Errorf("expected 2 contracts for mod-3, got %d", len(mod3Contracts))
	}
}

func TestManagerAgreeToContract(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	con, _ := m.CreateContract("proj-1", "Test API", "api", "desc", "mod-1", "mod-2", `{}`, "json", "m-1", "Alice")

	// Module A owner agrees
	if err := m.AgreeToContract(con.ID, "m-1", "Alice"); err != nil {
		t.Fatalf("agree: %v", err)
	}

	con, ok := m.GetContract(con.ID)
	if !ok {
		t.Fatal("expected to find contract")
	}
	if len(con.AgreedBy) != 1 {
		t.Errorf("expected 1 agreement, got %d", len(con.AgreedBy))
	}
	if con.Status != ContractProposed {
		t.Errorf("expected status still proposed (needs 2 agreements), got %s", con.Status)
	}

	// Module B owner agrees - now both agreed
	if err := m.AgreeToContract(con.ID, "m-2", "Bob"); err != nil {
		t.Fatalf("agree: %v", err)
	}

	con, ok = m.GetContract(con.ID)
	if !ok {
		t.Fatal("expected to find contract")
	}
	if con.Status != ContractAgreed {
		t.Errorf("expected status agreed, got %s", con.Status)
	}
	if con.AgreedAt.IsZero() {
		t.Error("expected agreed_at to be set")
	}
}

func TestManagerAgreeDuplicate(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	con, _ := m.CreateContract("proj-1", "Test API", "api", "desc", "mod-1", "mod-2", `{}`, "json", "m-1", "Alice")

	m.AgreeToContract(con.ID, "m-1", "Alice")

	err := m.AgreeToContract(con.ID, "m-1", "Alice")
	if err == nil {
		t.Error("expected error for duplicate agreement")
	}
}

func TestManagerRejectContract(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	con, _ := m.CreateContract("proj-1", "Test API", "api", "desc", "mod-1", "mod-2", `{}`, "json", "m-1", "Alice")

	if err := m.RejectContract(con.ID, "m-2", "Schema is too complex"); err != nil {
		t.Fatalf("reject: %v", err)
	}

	con, ok := m.GetContract(con.ID)
	if !ok {
		t.Fatal("expected to find contract")
	}
	if con.Status != ContractRejected {
		t.Errorf("expected status rejected, got %s", con.Status)
	}
	if con.RejectedBy != "m-2" {
		t.Errorf("expected rejected_by m-2, got %s", con.RejectedBy)
	}
	if con.RejectionReason != "Schema is too complex" {
		t.Errorf("expected rejection reason, got %s", con.RejectionReason)
	}
}

func TestManagerLockContract(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	con, _ := m.CreateContract("proj-1", "Test API", "api", "desc", "mod-1", "mod-2", `{}`, "json", "m-1", "Alice")
	m.AgreeToContract(con.ID, "m-1", "Alice")
	m.AgreeToContract(con.ID, "m-2", "Bob")

	if err := m.LockContract(con.ID, "m-1"); err != nil {
		t.Fatalf("lock: %v", err)
	}

	con, ok := m.GetContract(con.ID)
	if !ok {
		t.Fatal("expected to find contract")
	}
	if con.Status != ContractLocked {
		t.Errorf("expected status locked, got %s", con.Status)
	}
	if con.LockedBy != "m-1" {
		t.Errorf("expected locked_by m-1, got %s", con.LockedBy)
	}
}

func TestManagerLockWithoutAgreement(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	con, _ := m.CreateContract("proj-1", "Test API", "api", "desc", "mod-1", "mod-2", `{}`, "json", "m-1", "Alice")

	err := m.LockContract(con.ID, "m-1")
	if err == nil {
		t.Error("expected error for locking non-agreed contract")
	}
}

func TestManagerDeprecateContract(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	con, _ := m.CreateContract("proj-1", "Old API", "api", "desc", "mod-1", "mod-2", `{}`, "json", "m-1", "Alice")
	m.AgreeToContract(con.ID, "m-1", "Alice")
	m.AgreeToContract(con.ID, "m-2", "Bob")
	m.LockContract(con.ID, "m-1")

	if err := m.DeprecateContract(con.ID, "m-1"); err != nil {
		t.Fatalf("deprecate: %v", err)
	}

	con, ok := m.GetContract(con.ID)
	if !ok {
		t.Fatal("expected to find contract")
	}
	if con.Status != ContractDeprecated {
		t.Errorf("expected status deprecated, got %s", con.Status)
	}
}

func TestManagerCreateProposal(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	con, _ := m.CreateContract("proj-1", "Test API", "api", "desc", "mod-1", "mod-2", `{"v1": true}`, "json", "m-1", "Alice")

	prop, err := m.CreateProposal(con.ID, "proj-1", "m-2", "Bob", "modify_schema", `{"v2": true}`, "Need v2 fields")
	if err != nil {
		t.Fatalf("create proposal: %v", err)
	}
	if prop.ID == "" {
		t.Error("expected proposal ID to be assigned")
	}
	if prop.Status != "pending" {
		t.Errorf("expected status pending, got %s", prop.Status)
	}
	if prop.ProposedSchema != `{"v2": true}` {
		t.Errorf("expected proposed schema, got %s", prop.ProposedSchema)
	}
}

func TestManagerAgreeToProposal(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	con, _ := m.CreateContract("proj-1", "Test API", "api", "desc", "mod-1", "mod-2", `{"v1": true}`, "json", "m-1", "Alice")
	m.AgreeToContract(con.ID, "m-1", "Alice")
	m.AgreeToContract(con.ID, "m-2", "Bob")
	m.LockContract(con.ID, "m-1")

	prop, _ := m.CreateProposal(con.ID, "proj-1", "m-2", "Bob", "modify_schema", `{"v2": true}`, "Need v2 fields")

	// First agreement
	if err := m.AgreeToProposal(prop.ID, "m-1"); err != nil {
		t.Fatalf("agree: %v", err)
	}
	prop, ok := m.GetProposals()[0], true
	if !ok || prop.Status != "pending" {
		t.Error("expected proposal still pending after 1 agreement")
	}

	// Second agreement - should apply
	if err := m.AgreeToProposal(prop.ID, "m-2"); err != nil {
		t.Fatalf("agree: %v", err)
	}

	// Contract should be back to proposed (needs re-agreement)
	con, ok = m.GetContract(con.ID)
	if !ok {
		t.Fatal("expected to find contract")
	}
	if con.Status != ContractProposed {
		t.Errorf("expected status proposed (re-negotiation needed), got %s", con.Status)
	}
	if con.Schema != `{"v2": true}` {
		t.Errorf("expected schema updated, got %s", con.Schema)
	}
	if con.Version != 2 {
		t.Errorf("expected version 2, got %d", con.Version)
	}
}

func TestManagerRejectProposal(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	con, _ := m.CreateContract("proj-1", "Test API", "api", "desc", "mod-1", "mod-2", `{}`, "json", "m-1", "Alice")

	prop, _ := m.CreateProposal(con.ID, "proj-1", "m-2", "Bob", "modify_schema", `{"new": true}`, "test")

	if err := m.RejectProposal(prop.ID, "m-1", "Not needed"); err != nil {
		t.Fatalf("reject: %v", err)
	}

	props := m.GetProposals()
	if len(props) != 1 {
		t.Errorf("expected 1 proposal, got %d", len(props))
	}
	if props[0].Status != "rejected" {
		t.Errorf("expected status rejected, got %s", props[0].Status)
	}
}

func TestManagerStats(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.CreateContract("proj-1", "A", "api", "desc", "mod-1", "mod-2", `{}`, "json", "m-1", "Alice")
	m.CreateContract("proj-1", "B", "schema", "desc", "mod-2", "mod-3", `{}`, "json", "m-2", "Bob")
	m.CreateContract("proj-1", "C", "interface", "desc", "mod-1", "mod-3", `{}`, "typescript", "m-1", "Alice")

	// Agree to first two
	c1, _ := m.GetAllContracts()[0], true
	_ = c1
	// Agree to contract 0 and 1
	all := m.GetAllContracts()
	m.AgreeToContract(all[0].ID, "m-1", "Alice")
	m.AgreeToContract(all[0].ID, "m-2", "Bob")
	m.AgreeToContract(all[1].ID, "m-1", "Alice")
	m.AgreeToContract(all[1].ID, "m-2", "Bob")
	m.LockContract(all[1].ID, "m-1")
	m.RejectContract(all[2].ID, "m-2", "No longer needed")

	stats := m.Stats()
	if stats.ContractCount != 3 {
		t.Errorf("expected 3 contracts, got %d", stats.ContractCount)
	}
	if stats.AgreedCount != 1 {
		t.Errorf("expected 1 agreed, got %d", stats.AgreedCount)
	}
	if stats.LockedCount != 1 {
		t.Errorf("expected 1 locked, got %d", stats.LockedCount)
	}
	if stats.RejectedCount != 1 {
		t.Errorf("expected 1 rejected, got %d", stats.RejectedCount)
	}
}

func TestManagerSaveLoad(t *testing.T) {
	dir := t.TempDir()
	m1 := NewManager(dir)

	con, _ := m1.CreateContract("proj-1", "Persist API", "api", "desc", "mod-1", "mod-2", `{"v1": true}`, "json", "m-1", "Alice")
	m1.AgreeToContract(con.ID, "m-1", "Alice")
	m1.AgreeToContract(con.ID, "m-2", "Bob")

	if err := m1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	m2 := NewManager(dir)
	if err := m2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	con, ok := m2.GetContract(con.ID)
	if !ok {
		t.Fatal("expected contract to persist after load")
	}
	if con.Name != "Persist API" {
		t.Errorf("expected name Persist API, got %s", con.Name)
	}
	if con.Status != ContractAgreed {
		t.Errorf("expected status agreed, got %s", con.Status)
	}
	if len(con.AgreedBy) != 2 {
		t.Errorf("expected 2 agreements, got %d", len(con.AgreedBy))
	}
}

var _ = time.Second
