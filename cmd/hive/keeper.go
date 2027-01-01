package main

// Is the keeper alive, and who hears that it is not. A pid file alone cannot
// tell: after a reboot its pid can belong to any process. So a keeper holds
// keeper.lock while it runs, and the kernel drops that lock however it dies.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// keeperStoppedKind is the queued notice of a keeper that stopped.
const keeperStoppedKind = "keeper_stopped"

func pidPath(project string) string { return filepath.Join(projectDir(project), "keeper.pid") }

func keeperLockPath(project string) string { return filepath.Join(projectDir(project), "keeper.lock") }

// keeperPID returns the pid of the live keeper, or 0.
func keeperPID(project string) int {
	b, err := os.ReadFile(pidPath(project))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 || syscall.Kill(pid, 0) != nil {
		return 0
	}
	lock, err := os.Open(keeperLockPath(project))
	if errors.Is(err, os.ErrNotExist) { // a keeper of an older hive holds no lock
		if isKeeperProcess(pid) {
			return pid
		}
		return 0
	}
	if err != nil {
		return pid
	}
	defer func() { _ = lock.Close() }() // also releases a lock taken here
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) == nil {
		return 0
	}
	return pid
}

// isKeeperProcess reports whether pid runs `... keeper ...`. When ps cannot
// tell, it says yes: a second keeper would dispatch every cell twice.
func isKeeperProcess(pid int) bool {
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "args=").Output()
	return err != nil || slices.Contains(strings.Fields(string(out)), "keeper")
}

// claimKeeper makes this process the project's keeper: it takes keeper.lock
// and writes keeper.pid. release undoes both.
func claimKeeper(project string, pid int) (release func(), err error) {
	unlock, err := lockProject(project)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if existing := keeperPID(project); existing != 0 {
		return nil, fmt.Errorf("a keeper is already running for %s (pid %d)", project, existing)
	}
	lock, err := os.OpenFile(keeperLockPath(project), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	// keeperPID in another command holds the lock shared for a moment.
	for try := 0; ; try++ {
		if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			break
		}
		if try == 100 {
			_ = lock.Close()
			return nil, fmt.Errorf("a keeper is already running for %s (%s is locked: %w)", project, keeperLockPath(project), err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.WriteFile(pidPath(project), []byte(strconv.Itoa(pid)), 0o644); err != nil {
		_ = lock.Close()
		return nil, err
	}
	return func() {
		_ = os.Remove(pidPath(project))
		_ = lock.Close()
	}, nil
}

// warnKeeperDown writes a warning to w when no keeper runs; effect says what
// that means for the command. A hive with no bees is down (hive down), and a
// keeper alone would have no bee to send a cell to, so the way on is hive up.
func warnKeeperDown(w io.Writer, st *State, effect string) {
	switch {
	case keeperPID(st.Project) != 0:
	case len(st.Bees) == 0:
		fmt.Fprintf(w, "hive: warning: the hive is not up, so %s; run `hive up`\n", effect)
	default:
		fmt.Fprintf(w, "hive: warning: the keeper is not running, so %s; run `hive up --keeper-only` (log: %s)\n", effect, keeperLogPath(st.Project))
	}
}

// reportKeeperStop tells the queen that nothing is dispatched any more. A
// queued notice waits on disk, so it also reaches her after a restart of Herdr
// or the machine; the next keeper removes it. A stop by signal (cause nil: a
// shutdown, but also a planned restart) is only queued, never typed into her
// chat. After hive down the state has no bees, so nobody is told.
func reportKeeperStop(h Host, cfg *Config, cause error) {
	why := "signal"
	if cause != nil {
		why = oneLine(cause.Error())
	}
	msg := fmt.Sprintf("[hive] the keeper stopped (%s): no cell is dispatched or checked until `hive up --keeper-only`", why)
	st, err := View(cfg.Project)
	switch {
	case cause == nil:
		if err == nil && ompQueen(cfg, st) != nil {
			if seen, _, _ := consumerState(cfg.Project, st.Bees["queen"].Pane, time.Now()); seen {
				err = enqueueNotice(cfg.Project, keeperStoppedKind, msg, time.Now())
			}
		}
	case err != nil: // the state itself may be what broke
		err = h.AgentPrompt(cfg.Project+queenSuffix, msg)
	default:
		err = notifyQueen(h, cfg, st, keeperStoppedKind, msg)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hive keeper: could not tell the queen that it stopped:", err)
	}
}

// dropKeeperStopped removes the notices of earlier stops: a keeper runs again.
func dropKeeperStopped(project string) {
	for _, p := range noticeFiles(project, true) {
		if n, ok := readNotice(p); ok && n.Kind == keeperStoppedKind {
			_ = os.Remove(p)
		}
	}
}
