package contract

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// ContractStatus defines the status of a contract.
type ContractStatus string

const (
	ContractProposed  ContractStatus = "proposed"
	ContractAgreed    ContractStatus = "agreed"
	ContractRejected  ContractStatus = "rejected"
	ContractLocked    ContractStatus = "locked"
	ContractDeprecated ContractStatus = "deprecated"
)

// ContractType defines the type of contract.
type ContractType string

const (
	ContractAPI        ContractType = "api"
	ContractSchema     ContractType = "schema"
	ContractInterface  ContractType = "interface"
	ContractDataModel  ContractType = "data_model"
	ContractEndpoint   ContractType = "endpoint"
	ContractEvent      ContractType = "event"
)

// Contract represents an agreement between modules about API contracts, schemas, interfaces.
type Contract struct {
	ID             string            `json:"id"`
	ProjectID      string            `json:"project_id"`
	Name           string            `json:"name"`
	Type           ContractType      `json:"type"`
	Description    string            `json:"description"`
	ModuleA        string            `json:"module_a"`         // module_id providing the contract
	ModuleB        string            `json:"module_b"`         // module_id consuming the contract
	Schema         string            `json:"schema"`           // JSON schema, OpenAPI spec, TypeScript interface, etc.
	SchemaFormat   string            `json:"schema_format"`    // json, openapi, proto, graphql, typescript, etc.
	Status         ContractStatus    `json:"status"`
	ProposedBy     string            `json:"proposed_by"`      // member_id
	ProposedByName string            `json:"proposed_by_name"`
	ProposedAt     time.Time         `json:"proposed_at"`
	AgreedBy       []string          `json:"agreed_by"`        // member_ids who agreed
	AgreedAt       time.Time         `json:"agreed_at"`
	RejectedBy     string            `json:"rejected_by,omitempty"`
	RejectedAt     time.Time         `json:"rejected_at,omitempty"`
	RejectionReason string           `json:"rejection_reason,omitempty"`
	LockedAt       time.Time         `json:"locked_at,omitempty"`
	LockedBy       string            `json:"locked_by,omitempty"`
	Version        int               `json:"version"`          // contract version
	PreviousVersion string           `json:"previous_version,omitempty"`
	BreakingChange bool             `json:"breaking_change"`  // if true, requires re-negotiation
	Tags           []string          `json:"tags"`
}

// ContractProposal represents a proposed contract change.
type ContractProposal struct {
	ID             string    `json:"id"`
	ContractID     string    `json:"contract_id"`
	ProjectID      string    `json:"project_id"`
	ProposedBy     string    `json:"proposed_by"`
	ProposedByName string    `json:"proposed_by_name"`
	Type           string    `json:"type"`             // modify_schema, add_endpoint, change_interface, deprecate
	ProposedSchema string    `json:"proposed_schema"`  // new schema content
	Reasoning      string    `json:"reasoning"`
	Status         string    `json:"status"`           // pending, agreed, rejected
	AgreedBy       []string  `json:"agreed_by"`
	CreatedAt      time.Time `json:"created_at"`
	ResolvedAt     time.Time `json:"resolved_at,omitempty"`
}

// Manager manages contract synchronization between team modules.
type Manager struct {
	mu        sync.RWMutex
	contracts map[string]*Contract       // contract_id -> contract
	proposals map[string]*ContractProposal // proposal_id -> proposal
	dir       string
	nextContractID int
	nextProposalID int
}

// NewManager creates a new contract manager.
func NewManager(dir string) *Manager {
	return &Manager{
		contracts:     make(map[string]*Contract),
		proposals:     make(map[string]*ContractProposal),
		dir:           dir,
	}
}

// Load loads contract data from disk.
func (c *Manager) Load() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	contractsPath := filepath.Join(c.dir, "contracts.json")
	proposalsPath := filepath.Join(c.dir, "proposals.json")

	if _, err := os.Stat(contractsPath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(contractsPath)
	if err != nil {
		return err
	}
	var contracts []*Contract
	if err := json.Unmarshal(data, &contracts); err == nil {
		for _, con := range contracts {
			c.contracts[con.ID] = con
			if con.ID > fmt.Sprintf("ct-%d", c.nextContractID) {
				var n int
				fmt.Sscanf(con.ID, "ct-%d", &n)
				if n >= c.nextContractID {
					c.nextContractID = n + 1
				}
			}
		}
	}

	if _, err := os.Stat(proposalsPath); os.IsNotExist(err) {
		return nil
	}

	data, err = os.ReadFile(proposalsPath)
	if err != nil {
		return err
	}
	var proposals []*ContractProposal
	if err := json.Unmarshal(data, &proposals); err == nil {
		for _, p := range proposals {
			c.proposals[p.ID] = p
			if p.ID > fmt.Sprintf("cp-%d", c.nextProposalID) {
				var n int
				fmt.Sscanf(p.ID, "cp-%d", &n)
				if n >= c.nextProposalID {
					c.nextProposalID = n + 1
				}
			}
		}
	}

	return nil
}

// Save persists contract data to disk.
func (c *Manager) Save() error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return err
	}

	contracts := make([]*Contract, 0, len(c.contracts))
	for _, con := range c.contracts {
		contracts = append(contracts, con)
	}
	data, err := json.MarshalIndent(contracts, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(c.dir, "contracts.json"), data, 0o644); err != nil {
		return err
	}

	proposals := make([]*ContractProposal, 0, len(c.proposals))
	for _, p := range c.proposals {
		proposals = append(proposals, p)
	}
	data, err = json.MarshalIndent(proposals, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.dir, "proposals.json"), data, 0o644)
}

// CreateContract creates a new contract proposal.
func (c *Manager) CreateContract(projectID, name, conType, description, moduleA, moduleB, schema, schemaFormat, proposedBy, proposedByName string) (*Contract, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.nextContractID++
	contractID := fmt.Sprintf("ct-%d", c.nextContractID)

	contract := &Contract{
		ID:             contractID,
		ProjectID:      projectID,
		Name:           name,
		Type:           ContractType(conType),
		Description:    description,
		ModuleA:        moduleA,
		ModuleB:        moduleB,
		Schema:         schema,
		SchemaFormat:   schemaFormat,
		Status:         ContractProposed,
		ProposedBy:     proposedBy,
		ProposedByName: proposedByName,
		ProposedAt:     time.Now(),
		Version:        1,
	}
	c.contracts[contractID] = contract
	return contract, nil
}

// GetContract returns a contract by ID.
func (c *Manager) GetContract(contractID string) (*Contract, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	con, ok := c.contracts[contractID]
	return con, ok
}

// GetAllContracts returns all contracts.
func (c *Manager) GetAllContracts() []*Contract {
	c.mu.RLock()
	defer c.mu.RUnlock()

	contracts := make([]*Contract, 0, len(c.contracts))
	for _, con := range c.contracts {
		contracts = append(contracts, con)
	}
	sort.Slice(contracts, func(i, j int) bool {
		return contracts[i].Name < contracts[j].Name
	})
	return contracts
}

// GetContractsByModule returns contracts involving a specific module.
func (c *Manager) GetContractsByModule(moduleID string) []*Contract {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var result []*Contract
	for _, con := range c.contracts {
		if con.ModuleA == moduleID || con.ModuleB == moduleID {
			result = append(result, con)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// GetContractsByStatus returns contracts filtered by status.
func (c *Manager) GetContractsByStatus(status ContractStatus) []*Contract {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var result []*Contract
	for _, con := range c.contracts {
		if con.Status == status {
			result = append(result, con)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// AgreeToContract marks a contract as agreed by a member. When all required members agree, status becomes agreed.
func (c *Manager) AgreeToContract(contractID, memberID, memberName string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	contract, ok := c.contracts[contractID]
	if !ok {
		return fmt.Errorf("contract %s not found", contractID)
	}
	if contract.Status != ContractProposed {
		return fmt.Errorf("contract %s is already %s", contractID, contract.Status)
	}

	// Check if already agreed
	for _, id := range contract.AgreedBy {
		if id == memberID {
			return fmt.Errorf("member %s already agreed to contract %s", memberID, contractID)
		}
	}

	contract.AgreedBy = append(contract.AgreedBy, memberID)

	// Require both module owners to agree (ModuleA and ModuleB owners)
	// For now, we require 2 agreements (both sides)
	if len(contract.AgreedBy) >= 2 {
		contract.Status = ContractAgreed
		contract.AgreedAt = time.Now()
	}

	return nil
}

// RejectContract rejects a contract.
func (c *Manager) RejectContract(contractID, rejectedBy, reason string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	contract, ok := c.contracts[contractID]
	if !ok {
		return fmt.Errorf("contract %s not found", contractID)
	}
	if contract.Status != ContractProposed {
		return fmt.Errorf("contract %s is already %s", contractID, contract.Status)
	}

	contract.Status = ContractRejected
	contract.RejectedBy = rejectedBy
	contract.RejectedAt = time.Now()
	contract.RejectionReason = reason

	return nil
}

// LockContract locks a contract (prevents further changes without re-negotiation).
func (c *Manager) LockContract(contractID, lockedBy string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	contract, ok := c.contracts[contractID]
	if !ok {
		return fmt.Errorf("contract %s not found", contractID)
	}
	if contract.Status != ContractAgreed {
		return fmt.Errorf("contract %s must be agreed before locking, current status: %s", contractID, contract.Status)
	}

	contract.Status = ContractLocked
	contract.LockedAt = time.Now()
	contract.LockedBy = lockedBy

	return nil
}

// DeprecateContract marks a contract as deprecated.
func (c *Manager) DeprecateContract(contractID, deprecatedBy string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	contract, ok := c.contracts[contractID]
	if !ok {
		return fmt.Errorf("contract %s not found", contractID)
	}
	if contract.Status == ContractDeprecated {
		return fmt.Errorf("contract %s is already deprecated", contractID)
	}

	contract.Status = ContractDeprecated
	return nil
}

// CreateProposal creates a contract modification proposal.
func (c *Manager) CreateProposal(contractID, projectID, proposedBy, proposedByName, proposalType, proposedSchema, reasoning string) (*ContractProposal, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.contracts[contractID]; !exists {
		return nil, fmt.Errorf("contract %s not found", contractID)
	}

	c.nextProposalID++
	proposalID := fmt.Sprintf("cp-%d", c.nextProposalID)

	proposal := &ContractProposal{
		ID:             proposalID,
		ContractID:     contractID,
		ProjectID:      projectID,
		ProposedBy:     proposedBy,
		ProposedByName: proposedByName,
		Type:           proposalType,
		ProposedSchema: proposedSchema,
		Reasoning:      reasoning,
		Status:         "pending",
		CreatedAt:      time.Now(),
	}
	c.proposals[proposalID] = proposal
	return proposal, nil
}

// AgreeToProposal marks a proposal as agreed by a member.
func (c *Manager) AgreeToProposal(proposalID, memberID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	proposal, ok := c.proposals[proposalID]
	if !ok {
		return fmt.Errorf("proposal %s not found", proposalID)
	}
	if proposal.Status != "pending" {
		return fmt.Errorf("proposal %s is already %s", proposalID, proposal.Status)
	}

	for _, id := range proposal.AgreedBy {
		if id == memberID {
			return fmt.Errorf("member %s already agreed to proposal %s", memberID, proposalID)
		}
	}

	proposal.AgreedBy = append(proposal.AgreedBy, memberID)

	if len(proposal.AgreedBy) >= 2 {
		proposal.Status = "agreed"
		proposal.ResolvedAt = time.Now()

		// Apply the proposal to the contract
		if err := c.applyProposalLocked(proposal); err != nil {
			return err
		}
	}

	return nil
}

// RejectProposal rejects a proposal.
func (c *Manager) RejectProposal(proposalID, rejectedBy, reason string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	proposal, ok := c.proposals[proposalID]
	if !ok {
		return fmt.Errorf("proposal %s not found", proposalID)
	}
	if proposal.Status != "pending" {
		return fmt.Errorf("proposal %s is already %s", proposalID, proposal.Status)
	}

	proposal.Status = "rejected"
	proposal.ResolvedAt = time.Now()
	_ = reason // stored for future use

	return nil
}

// applyProposalLocked applies an agreed proposal to the contract (caller holds lock).
func (c *Manager) applyProposalLocked(proposal *ContractProposal) error {
	contract, ok := c.contracts[proposal.ContractID]
	if !ok {
		return fmt.Errorf("contract %s not found", proposal.ContractID)
	}

	switch proposal.Type {
	case "modify_schema":
		contract.Schema = proposal.ProposedSchema
		contract.Version++
		contract.PreviousVersion = fmt.Sprintf("v%d", contract.Version-1)
		contract.BreakingChange = true // schema changes are potentially breaking
		contract.Status = ContractProposed // requires re-agreement
	case "deprecate":
		contract.Status = ContractDeprecated
	}
	contract.AgreedBy = nil // reset agreements, requires re-negotiation
	contract.AgreedAt = time.Time{}

	return nil
}

// GetProposals returns all contract proposals.
func (c *Manager) GetProposals() []*ContractProposal {
	c.mu.RLock()
	defer c.mu.RUnlock()

	proposals := make([]*ContractProposal, 0, len(c.proposals))
	for _, p := range c.proposals {
		proposals = append(proposals, p)
	}
	sort.Slice(proposals, func(i, j int) bool {
		return proposals[i].CreatedAt.After(proposals[j].CreatedAt)
	})
	return proposals
}

// GetPendingProposals returns pending proposals.
func (c *Manager) GetPendingProposals() []*ContractProposal {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var result []*ContractProposal
	for _, p := range c.proposals {
		if p.Status == "pending" {
			result = append(result, p)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

// GetContractsForModule returns all contracts (proposed, agreed, locked) for a module.
func (c *Manager) GetContractsForModule(moduleID string) []*Contract {
	return c.GetContractsByModule(moduleID)
}

// Stats returns contract manager statistics.
type Stats struct {
	ContractCount    int `json:"contract_count"`
	ProposedCount    int `json:"proposed_count"`
	AgreedCount      int `json:"agreed_count"`
	LockedCount      int `json:"locked_count"`
	RejectedCount    int `json:"rejected_count"`
	DeprecatedCount  int `json:"deprecated_count"`
	ProposalCount    int `json:"proposal_count"`
	PendingProposals int `json:"pending_proposals"`
}

// Stats returns contract manager statistics.
func (c *Manager) Stats() Stats {
	c.mu.RLock()
	defer c.mu.RUnlock()

	stats := Stats{}
	for _, con := range c.contracts {
		stats.ContractCount++
		switch con.Status {
		case ContractProposed:
			stats.ProposedCount++
		case ContractAgreed:
			stats.AgreedCount++
		case ContractLocked:
			stats.LockedCount++
		case ContractRejected:
			stats.RejectedCount++
		case ContractDeprecated:
			stats.DeprecatedCount++
		}
	}
	for _, p := range c.proposals {
		stats.ProposalCount++
		if p.Status == "pending" {
			stats.PendingProposals++
		}
	}
	return stats
}
