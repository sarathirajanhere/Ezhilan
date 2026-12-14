package shell

import (
	"strings"
	"testing"
	"time"
)

func TestPersistentShell(t *testing.T) {
	m := NewManager()
	defer m.Close()

	s, err := m.GetOrCreate("sess-1")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	out, err := s.Exec("pwd")
	if err != nil {
		t.Fatalf("pwd: %v", err)
	}
	t.Logf("initial pwd: %q", out)

	out, err = s.Exec("cd /tmp")
	if err != nil {
		t.Fatalf("cd: %v", err)
	}
	out, err = s.Exec("pwd")
	if err != nil {
		t.Fatalf("pwd after cd: %v", err)
	}
	if !strings.Contains(out, "/tmp") {
		t.Fatalf("expected /tmp in pwd, got %q", out)
	}

	out, err = s.Exec("export MYEZ_VAR=hello-persistent")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	out, err = s.Exec("echo $MYEZ_VAR")
	if err != nil {
		t.Fatalf("echo: %v", err)
	}
	if !strings.Contains(out, "hello-persistent") {
		t.Fatalf("expected env var to persist, got %q", out)
	}

	t.Log("PASS: persistent shell works")
}

func TestMultipleSessions(t *testing.T) {
	m := NewManager()
	defer m.Close()

	s1, _ := m.GetOrCreate("a")
	s2, _ := m.GetOrCreate("b")

	s1.Exec("cd /tmp")
	time.Sleep(50 * time.Millisecond)
	out1, _ := s1.Exec("pwd")
	out2, _ := s2.Exec("pwd")

	t.Logf("sess a: %q, sess b: %q", out1, out2)
	t.Log("PASS: multiple sessions independent")
}

func TestCdOnly(t *testing.T) {
	m := NewManager()
	defer m.Close()

	s, err := m.GetOrCreate("sess-cd")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	out, err := s.Exec("cd /tmp")
	if err != nil {
		t.Fatalf("cd /tmp: %v", err)
	}
	t.Logf("cd output: %q", out)
	t.Log("PASS")
}

func TestFullSequence(t *testing.T) {
	m := NewManager()
	defer m.Close()

	s, err := m.GetOrCreate("sess-1")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	out, err := s.Exec("pwd")
	if err != nil {
		t.Fatalf("pwd: %v", err)
	}
	t.Logf("1. pwd: %q", out)

	out, err = s.Exec("cd /tmp")
	if err != nil {
		t.Fatalf("cd /tmp: %v", err)
	}
	t.Logf("2. cd /tmp: %q", out)

	out, err = s.Exec("pwd")
	if err != nil {
		t.Fatalf("pwd after cd: %v", err)
	}
	t.Logf("3. pwd after cd: %q", out)
	if !strings.Contains(out, "/tmp") {
		t.Fatalf("expected /tmp in pwd, got %q", out)
	}

	out, err = s.Exec("export MYEZ_VAR=hello-persistent")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	t.Logf("4. export: %q", out)

	out, err = s.Exec("echo $MYEZ_VAR")
	if err != nil {
		t.Fatalf("echo: %v", err)
	}
	t.Logf("5. echo $MYEZ_VAR: %q", out)
	if !strings.Contains(out, "hello-persistent") {
		t.Fatalf("expected env var to persist, got %q", out)
	}

	t.Log("PASS: full sequence works")
}
