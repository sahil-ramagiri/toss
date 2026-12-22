package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Session describes a locally running toss share process.
type Session struct {
	PID       int       `json:"pid"`
	Command   []string  `json:"command"`
	Mode      string    `json:"mode"`
	Share     string    `json:"share"`
	Addr      string    `json:"addr"`
	WebURL    string    `json:"web_url,omitempty"`
	StartedAt time.Time `json:"started_at"`
}

// Dir returns the per-user directory used to store active toss session files.
func Dir() string {
	if runtimeDir := os.Getenv("XDG_RUNTIME_DIR"); runtimeDir != "" {
		return filepath.Join(runtimeDir, "toss")
	}
	if uid := os.Getuid(); uid >= 0 {
		return filepath.Join(os.TempDir(), fmt.Sprintf("toss-%d", uid))
	}
	return filepath.Join(os.TempDir(), "toss")
}

// Register writes a session record for the current process and returns its file path.
func Register(s Session) (string, error) {
	return registerIn(Dir(), s)
}

func registerIn(dir string, s Session) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if s.PID == 0 {
		s.PID = os.Getpid()
	}
	if s.StartedAt.IsZero() {
		s.StartedAt = time.Now()
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return "", err
	}

	target := filepath.Join(dir, fmt.Sprintf("%d.json", s.PID))
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return target, nil
}

// Unregister removes a previously registered session file.
func Unregister(path string) {
	if path != "" {
		_ = os.Remove(path)
	}
}

// RemoveByPID removes the session file for a given PID from the default registry dir.
func RemoveByPID(pid int) {
	if pid > 0 {
		_ = os.Remove(filepath.Join(Dir(), fmt.Sprintf("%d.json", pid)))
	}
}

// IsAlive reports whether a process with the given PID is still running.
func IsAlive(pid int) bool {
	return processAlive(pid)
}

// Stop sends a graceful termination signal (SIGTERM on Unix) to the given PID.
func Stop(pid int) error {
	return stopProcess(pid)
}

// Kill forcefully terminates (SIGKILL on Unix) the given PID and removes its session file.
func Kill(pid int) error {
	err := killProcess(pid)
	RemoveByPID(pid)
	return err
}

// List returns all currently active toss sessions, pruning stale entries for dead PIDs.
func List() ([]Session, error) {
	return listIn(Dir(), processAlive)
}

func listIn(dir string, alive func(int) bool) ([]Session, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var sessions []Session
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var s Session
		if err := json.Unmarshal(data, &s); err != nil || s.PID <= 0 {
			_ = os.Remove(path)
			continue
		}
		if !alive(s.PID) {
			_ = os.Remove(path)
			continue
		}
		sessions = append(sessions, s)
	}

	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].StartedAt.Before(sessions[j].StartedAt)
	})
	return sessions, nil
}
