package registry

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRegisterListAndPruneStale(t *testing.T) {
	dir := t.TempDir()

	now := time.Now().Truncate(time.Second)
	livePath, err := registerIn(dir, Session{
		PID:       101,
		Command:   []string{"opencode"},
		Mode:      "pty",
		Share:     "stdout,stderr,stdin",
		Addr:      "tcLIVE",
		WebURL:    "https://example.com/#tcLIVE",
		StartedAt: now.Add(-10 * time.Second),
	})
	if err != nil {
		t.Fatalf("register live: %v", err)
	}
	stalePath, err := registerIn(dir, Session{
		PID:       202,
		Command:   []string{"python3"},
		Mode:      "pty",
		Share:     "stdout,stderr",
		Addr:      "tcSTALE",
		StartedAt: now.Add(-20 * time.Second),
	})
	if err != nil {
		t.Fatalf("register stale: %v", err)
	}

	// Verify 0600 permissions on session file.
	info, err := os.Stat(livePath)
	if err != nil {
		t.Fatalf("stat livePath: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("session file mode = %o, want 0600", info.Mode().Perm())
	}

	sessions, err := listIn(dir, func(pid int) bool { return pid == 101 })
	if err != nil {
		t.Fatalf("listIn: %v", err)
	}
	if len(sessions) != 1 || sessions[0].PID != 101 || sessions[0].Addr != "tcLIVE" {
		t.Fatalf("unexpected sessions: %+v", sessions)
	}

	// Stale file should have been pruned.
	if _, err := os.Stat(stalePath); !os.IsNotExist(err) {
		t.Fatalf("expected stale session file %s to be removed", stalePath)
	}

	// Unregister removes the live file cleanly.
	Unregister(livePath)
	if _, err := os.Stat(filepath.Join(dir, "101.json")); !os.IsNotExist(err) {
		t.Fatalf("expected live session file to be removed after Unregister")
	}
}
