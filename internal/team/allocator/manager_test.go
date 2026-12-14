package allocator

import (
	"testing"
)

func TestAllocatorAddMember(t *testing.T) {
	a := NewAllocator()

	member := &TeamMemberProfile{
		ID:          "m-1",
		Name:        "Alice",
		EzhilanID:   "ezh-alice",
		Skills: []MemberSkill{
			{Skill: "go", Level: SkillAdvanced, Years: 3.0},
			{Skill: "react", Level: SkillIntermediate, Years: 2.0},
		},
		CurrentLoad: 1,
		MaxLoad:     3,
		Availability: 0.8,
		Status:      "online",
	}
	a.AddMember(member)

	got, ok := a.GetMember("m-1")
	if !ok {
		t.Fatal("expected to find member m-1")
	}
	if got.Name != "Alice" {
		t.Errorf("expected name Alice, got %s", got.Name)
	}
	if len(got.Skills) != 2 {
		t.Errorf("expected 2 skills, got %d", len(got.Skills))
	}
}

func TestAllocatorGetAllMembers(t *testing.T) {
	a := NewAllocator()

	a.AddMember(&TeamMemberProfile{ID: "m-1", Name: "Zara", Skills: nil, CurrentLoad: 0, MaxLoad: 3, Availability: 1.0, Status: "online"})
	a.AddMember(&TeamMemberProfile{ID: "m-2", Name: "Alice", Skills: nil, CurrentLoad: 0, MaxLoad: 3, Availability: 1.0, Status: "online"})

	members := a.GetAllMembers()
	if len(members) != 2 {
		t.Errorf("expected 2 members, got %d", len(members))
	}
	if members[0].Name != "Alice" {
		t.Errorf("expected first member to be Alice (sorted), got %s", members[0].Name)
	}
}

func TestAllocatorAddModule(t *testing.T) {
	a := NewAllocator()

	mod := &ModuleRequirement{
		ModuleID:       "mod-1",
		ModuleName:     "Auth Service",
		Type:           "backend",
		RequiredSkills: []string{"go", "jwt"},
		Complexity:     3,
		EstimatedHours: 20,
		Dependencies:   []string{},
		Status:         "unassigned",
	}
	a.AddModule(mod)

	got, ok := a.GetModule("mod-1")
	if !ok {
		t.Fatal("expected to find module mod-1")
	}
	if got.ModuleName != "Auth Service" {
		t.Errorf("expected name Auth Service, got %s", got.ModuleName)
	}
}

func TestAllocatorAllocate(t *testing.T) {
	a := NewAllocator()

	// Add a member with Go skills
	a.AddMember(&TeamMemberProfile{
		ID:          "m-1",
		Name:        "Alice",
		EzhilanID:   "ezh-alice",
		Skills: []MemberSkill{
			{Skill: "go", Level: SkillAdvanced, Years: 3.0},
			{Skill: "jwt", Level: SkillIntermediate, Years: 1.0},
		},
		CurrentLoad: 0,
		MaxLoad:     3,
		Availability: 0.9,
		Status:      "online",
	})

	// Add a module requiring Go
	a.AddModule(&ModuleRequirement{
		ModuleID:       "mod-1",
		ModuleName:     "Auth Service",
		Type:           "backend",
		RequiredSkills: []string{"go", "jwt"},
		Complexity:     3,
		EstimatedHours: 20,
		Dependencies:   []string{},
		Status:         "unassigned",
	})

	result := a.Allocate()
	if result.TotalModules != 1 {
		t.Errorf("expected 1 total module, got %d", result.TotalModules)
	}
	if result.UnassignedCount != 1 {
		t.Errorf("expected 1 unassigned, got %d", result.UnassignedCount)
	}
	if len(result.Suggestions) != 1 {
		t.Errorf("expected 1 suggestion, got %d", len(result.Suggestions))
	}
	if result.Suggestions[0].SuggestedMemberID != "m-1" {
		t.Errorf("expected suggested member m-1, got %s", result.Suggestions[0].SuggestedMemberID)
	}
	if result.Suggestions[0].Confidence < 0.5 {
		t.Errorf("expected confidence > 0.5, got %f", result.Suggestions[0].Confidence)
	}
	if !result.Suggestions[0].DependencyReady {
		t.Error("expected dependencies to be ready (no dependencies)")
	}
}

func TestAllocatorAllocateNoMembers(t *testing.T) {
	a := NewAllocator()

	a.AddModule(&ModuleRequirement{
		ModuleID:       "mod-1",
		ModuleName:     "Test",
		Type:           "backend",
		RequiredSkills: []string{"go"},
		Complexity:     2,
		EstimatedHours: 10,
		Dependencies:   []string{},
		Status:         "unassigned",
	})

	result := a.Allocate()
	if len(result.Suggestions) != 0 {
		t.Errorf("expected 0 suggestions with no members, got %d", len(result.Suggestions))
	}
	if len(result.Unallocatable) != 1 {
		t.Errorf("expected 1 unallocatable, got %d", len(result.Unallocatable))
	}
}

func TestAllocatorAllocateMemberAtMaxLoad(t *testing.T) {
	a := NewAllocator()

	// Member at max load
	a.AddMember(&TeamMemberProfile{
		ID:          "m-1",
		Name:        "Alice",
		EzhilanID:   "ezh-alice",
		Skills: []MemberSkill{
			{Skill: "go", Level: SkillExpert, Years: 5.0},
		},
		CurrentLoad: 3,
		MaxLoad:     3,
		Availability: 1.0,
		Status:      "online",
	})

	a.AddModule(&ModuleRequirement{
		ModuleID:       "mod-1",
		ModuleName:     "Test",
		Type:           "backend",
		RequiredSkills: []string{"go"},
		Complexity:     2,
		EstimatedHours: 10,
		Dependencies:   []string{},
		Status:         "unassigned",
	})

	result := a.Allocate()
	if len(result.Suggestions) != 0 {
		t.Errorf("expected 0 suggestions when member at max load, got %d", len(result.Suggestions))
	}
}

func TestAllocatorDependencyBlocking(t *testing.T) {
	a := NewAllocator()

	a.AddMember(&TeamMemberProfile{
		ID:          "m-1",
		Name:        "Alice",
		EzhilanID:   "ezh-alice",
		Skills: []MemberSkill{
			{Skill: "go", Level: SkillExpert, Years: 5.0},
		},
		CurrentLoad: 0,
		MaxLoad:     3,
		Availability: 1.0,
		Status:      "online",
	})

	// Module with dependency not completed
	a.AddModule(&ModuleRequirement{
		ModuleID:       "mod-1",
		ModuleName:     "Database",
		Type:           "database",
		RequiredSkills: []string{"sql"},
		Complexity:     3,
		EstimatedHours: 15,
		Dependencies:   []string{},
		Status:         "unassigned",
	})

	a.AddModule(&ModuleRequirement{
		ModuleID:       "mod-2",
		ModuleName:     "API",
		Type:           "backend",
		RequiredSkills: []string{"go"},
		Complexity:     3,
		EstimatedHours: 20,
		Dependencies:   []string{"mod-1"},
		Status:         "unassigned",
	})

	result := a.Allocate()
	// mod-1 should be allocatable (no deps), mod-2 should not (dep not completed)
	mod1Found := false
	mod2Found := false
	for _, s := range result.Suggestions {
		if s.ModuleID == "mod-1" {
			mod1Found = true
		}
		if s.ModuleID == "mod-2" {
			mod2Found = true
		}
	}
	if !mod1Found {
		t.Error("expected mod-1 to be allocatable (no dependencies)")
	}
	if mod2Found {
		t.Error("expected mod-2 to NOT be allocatable (dependency not completed)")
	}
}

func TestAllocatorMarkModuleCompletedUnblocks(t *testing.T) {
	a := NewAllocator()

	a.AddMember(&TeamMemberProfile{
		ID:          "m-1",
		Name:        "Alice",
		EzhilanID:   "ezh-alice",
		Skills: []MemberSkill{
			{Skill: "go", Level: SkillExpert, Years: 5.0},
			{Skill: "sql", Level: SkillAdvanced, Years: 3.0},
		},
		CurrentLoad: 0,
		MaxLoad:     3,
		Availability: 1.0,
		Status:      "online",
	})

	a.AddModule(&ModuleRequirement{
		ModuleID:       "mod-1",
		ModuleName:     "Database",
		Type:           "database",
		RequiredSkills: []string{"sql"},
		Complexity:     3,
		EstimatedHours: 15,
		Dependencies:   []string{},
		Status:         "unassigned",
	})
	a.AddModule(&ModuleRequirement{
		ModuleID:       "mod-2",
		ModuleName:     "API",
		Type:           "backend",
		RequiredSkills: []string{"go"},
		Complexity:     3,
		EstimatedHours: 20,
		Dependencies:   []string{"mod-1"},
		Status:         "unassigned",
	})

	// Initially mod-2 should be blocked
	result1 := a.Allocate()
	mod2Found := false
	for _, s := range result1.Suggestions {
		if s.ModuleID == "mod-2" {
			mod2Found = true
		}
	}
	if mod2Found {
		t.Error("expected mod-2 to be blocked initially")
	}

	// Complete mod-1
	if err := a.MarkModuleCompleted("mod-1"); err != nil {
		t.Fatalf("mark completed: %v", err)
	}

	// Now mod-2 should be allocatable
	result2 := a.Allocate()
	mod2Found = false
	for _, s := range result2.Suggestions {
		if s.ModuleID == "mod-2" {
			mod2Found = true
			if !s.DependencyReady {
				t.Error("expected mod-2 dependencies to be ready after completing mod-1")
			}
		}
	}
	if !mod2Found {
		t.Error("expected mod-2 to be allocatable after completing mod-1")
	}
}

func TestAllocatorUpdateMemberLoad(t *testing.T) {
	a := NewAllocator()

	a.AddMember(&TeamMemberProfile{
		ID:          "m-1",
		Name:        "Alice",
		EzhilanID:   "ezh-alice",
		Skills:      nil,
		CurrentLoad: 0,
		MaxLoad:     3,
		Availability: 1.0,
		Status:      "online",
	})

	if err := a.UpdateMemberLoad("m-1", 2); err != nil {
		t.Fatalf("update load: %v", err)
	}

	member, ok := a.GetMember("m-1")
	if !ok {
		t.Fatal("expected to find member")
	}
	if member.CurrentLoad != 2 {
		t.Errorf("expected current load 2, got %d", member.CurrentLoad)
	}
}

func TestAllocatorUpdateMemberAvailability(t *testing.T) {
	a := NewAllocator()

	a.AddMember(&TeamMemberProfile{
		ID:          "m-1",
		Name:        "Alice",
		EzhilanID:   "ezh-alice",
		Skills:      nil,
		CurrentLoad: 0,
		MaxLoad:     3,
		Availability: 1.0,
		Status:      "online",
	})

	if err := a.UpdateMemberAvailability("m-1", 0.5); err != nil {
		t.Fatalf("update availability: %v", err)
	}

	member, ok := a.GetMember("m-1")
	if !ok {
		t.Fatal("expected to find member")
	}
	if member.Availability != 0.5 {
		t.Errorf("expected availability 0.5, got %f", member.Availability)
	}
}

func TestAllocatorStats(t *testing.T) {
	a := NewAllocator()

	a.AddMember(&TeamMemberProfile{ID: "m-1", Name: "Alice", Skills: nil, CurrentLoad: 0, MaxLoad: 3, Availability: 1.0, Status: "online"})

	a.AddModule(&ModuleRequirement{ModuleID: "mod-1", ModuleName: "A", Type: "backend", RequiredSkills: nil, Complexity: 2, EstimatedHours: 10, Dependencies: nil, Status: "completed"})
	a.AddModule(&ModuleRequirement{ModuleID: "mod-2", ModuleName: "B", Type: "backend", RequiredSkills: nil, Complexity: 3, EstimatedHours: 15, Dependencies: nil, Status: "unassigned"})
	a.AddModule(&ModuleRequirement{ModuleID: "mod-3", ModuleName: "C", Type: "backend", RequiredSkills: nil, Complexity: 3, EstimatedHours: 15, Dependencies: []string{"mod-1"}, Status: "unassigned"})

	stats := a.Stats()
	if stats.MemberCount != 1 {
		t.Errorf("expected 1 member, got %d", stats.MemberCount)
	}
	if stats.ModuleCount != 3 {
		t.Errorf("expected 3 modules, got %d", stats.ModuleCount)
	}
	if stats.CompletedCount != 1 {
		t.Errorf("expected 1 completed, got %d", stats.CompletedCount)
	}
	if stats.UnassignedCount != 2 {
		t.Errorf("expected 2 unassigned, got %d", stats.UnassignedCount)
	}
	if stats.ReadyCount != 2 {
		t.Errorf("expected 2 ready (mod-2 and mod-3), got %d", stats.ReadyCount)
	}
	if stats.BlockedCount != 0 {
		t.Errorf("expected 0 blocked (mod-1 is completed), got %d", stats.BlockedCount)
	}
}

func TestAllocatorOfflineMemberSkipped(t *testing.T) {
	a := NewAllocator()

	a.AddMember(&TeamMemberProfile{
		ID:          "m-1",
		Name:        "Offline Alice",
		EzhilanID:   "ezh-alice",
		Skills: []MemberSkill{
			{Skill: "go", Level: SkillExpert, Years: 5.0},
		},
		CurrentLoad: 0,
		MaxLoad:     3,
		Availability: 1.0,
		Status:      "offline",
	})

	a.AddModule(&ModuleRequirement{
		ModuleID:       "mod-1",
		ModuleName:     "Test",
		Type:           "backend",
		RequiredSkills: []string{"go"},
		Complexity:     2,
		EstimatedHours: 10,
		Dependencies:   []string{},
		Status:         "unassigned",
	})

	result := a.Allocate()
	if len(result.Suggestions) != 0 {
		t.Errorf("expected 0 suggestions when only member is offline, got %d", len(result.Suggestions))
	}
}

func TestAllocatorPriorityAssignment(t *testing.T) {
	a := NewAllocator()

	a.AddMember(&TeamMemberProfile{
		ID:          "m-1",
		Name:        "Alice",
		EzhilanID:   "ezh-alice",
		Skills: []MemberSkill{
			{Skill: "go", Level: SkillExpert, Years: 5.0},
		},
		CurrentLoad: 0,
		MaxLoad:     3,
		Availability: 1.0,
		Status:      "online",
	})

	// Low complexity module
	a.AddModule(&ModuleRequirement{
		ModuleID:       "mod-1",
		ModuleName:     "Simple Task",
		Type:           "backend",
		RequiredSkills: []string{"go"},
		Complexity:     1,
		EstimatedHours: 5,
		Dependencies:   []string{},
		Status:         "unassigned",
	})

	// High complexity module
	a.AddModule(&ModuleRequirement{
		ModuleID:       "mod-2",
		ModuleName:     "Complex Task",
		Type:           "backend",
		RequiredSkills: []string{"go"},
		Complexity:     5,
		EstimatedHours: 40,
		Dependencies:   []string{},
		Status:         "unassigned",
	})

	result := a.Allocate()
	if len(result.Suggestions) != 2 {
		t.Errorf("expected 2 suggestions, got %d", len(result.Suggestions))
	}
	// High complexity should come first
	if result.Suggestions[0].ModuleName != "Complex Task" {
		t.Errorf("expected first suggestion to be Complex Task, got %s", result.Suggestions[0].ModuleName)
	}
	if result.Suggestions[0].Priority != "high" {
		t.Errorf("expected priority high, got %s", result.Suggestions[0].Priority)
	}
	if result.Suggestions[1].Priority != "low" {
		t.Errorf("expected priority low, got %s", result.Suggestions[1].Priority)
	}
}
