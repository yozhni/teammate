package index

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrIndexLocked is returned when another process holds the writer lock.
var ErrIndexLocked = errors.New("index is locked by another process")

// lockFileName is the writer lock file, stored next to the index directory.
const lockFileName = "index.lock"

// LockPath returns the path to the writer lock file for an index directory.
func LockPath(indexPath string) string {
	return filepath.Join(filepath.Dir(indexPath), lockFileName)
}

// WriterLock is an exclusive advisory lock held while writing the index.
type WriterLock struct {
	f    *os.File
	path string
}

// AcquireWriterLock acquires an exclusive lock for index/watch/restore.
// It returns ErrIndexLocked when another process already holds the lock.
func AcquireWriterLock(indexPath string) (*WriterLock, error) {
	lockPath := LockPath(indexPath)
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		return nil, fmt.Errorf("create lock dir: %w", err)
	}

	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}

	if err := lockFile(f, false); err != nil {
		lockErr := ErrIndexLocked
		if holder := readLockHolder(lockPath); holder != "" {
			lockErr = fmt.Errorf("%w (held by PID %s)", ErrIndexLocked, holder)
		}
		return nil, errors.Join(lockErr, f.Close())
	}

	// Record our PID for diagnostics; failure is non-fatal.
	if err := f.Truncate(0); err == nil {
		if _, werr := f.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0); werr != nil {
			fmt.Fprintf(os.Stderr, "Warning: write lock pid: %v\n", werr)
		}
	}

	return &WriterLock{f: f, path: lockPath}, nil
}

// Release releases the lock and removes the lock file.
func (l *WriterLock) Release() error {
	if l == nil || l.f == nil {
		return nil
	}
	unlockErr := unlockFile(l.f)
	closeErr := l.f.Close()
	l.f = nil
	removeErr := os.Remove(l.path)
	return errors.Join(unlockErr, closeErr, ignoreNotExist(removeErr))
}

// IsIndexLocked reports whether a writer currently holds the index lock.
func IsIndexLocked(indexPath string) bool {
	lockPath := LockPath(indexPath)
	f, err := os.OpenFile(lockPath, os.O_RDWR, 0o600)
	if err != nil {
		return false // no lock file yet -> not locked
	}
	locked, err := probeLock(f)
	if err != nil {
		return true // release could not be confirmed -> treat as locked
	}
	return locked
}

// probeLock tries to take the lock on f, releases it, and closes f. It reports
// whether another holder owns the lock, and returns any unlock or close error.
func probeLock(f *os.File) (bool, error) {
	if err := lockFile(f, false); err != nil {
		return true, f.Close()
	}
	return false, errors.Join(unlockFile(f), f.Close())
}

// LockHolderPID returns the PID recorded in the lock file, or "" if unknown.
func LockHolderPID(indexPath string) string {
	return readLockHolder(LockPath(indexPath))
}

// readLockHolder reads the PID stored in the lock file.
func readLockHolder(lockPath string) string {
	data, err := os.ReadFile(lockPath)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// ignoreNotExist treats a missing file as success.
func ignoreNotExist(err error) error {
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
