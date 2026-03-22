package locker

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

func AcquireSingleInstance(lockDir string) (release func(), err error) {
	if lockDir == "" {
		lockDir = "."
	}
	lockPath := filepath.Join(lockDir, "passer_client_instance.lock")
	fl := flock.New(lockPath)

	locked, err := fl.TryLock()
	for attempt := 0; attempt < 12 && err == nil && !locked; attempt++ {
		TryKillPIDFromLockFile(lockPath)
		time.Sleep(350 * time.Millisecond)
		locked, err = fl.TryLock()
	}
	if err != nil {
		return nil, fmt.Errorf("instance lock: %w", err)
	}
	if !locked {
		return nil, fmt.Errorf("could not acquire instance lock after replacing previous process")
	}

	if err := os.WriteFile(lockPath, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil {
		_ = fl.Unlock()
		return nil, err
	}

	return func() {
		_ = fl.Unlock()
		_ = os.Remove(lockPath)
	}, nil
}

func TryKillPIDFromLockFile(lockPath string) {
	data, err := os.ReadFile(lockPath)
	if err != nil {
		return
	}
	pidStr := strings.TrimSpace(string(data))
	if pidStr == "" {
		return
	}
	pid, err := strconv.Atoi(pidStr)
	if err != nil || pid <= 0 || pid == os.Getpid() {
		return
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	_ = proc.Kill()
}
