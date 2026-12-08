// Package filelock takes a lock on a file that other processes respect:
// flock on Unix, LockFileEx on Windows. Two daemons that write one file
// (two desktop windows, or a daemon and the one an update hands over to)
// take it around the read and the write, so neither writes over what the
// other wrote in between.
//
// The lock is advisory on Unix: it keeps out only the processes that take
// it too.
package filelock

import (
	"errors"
	"os"
	"time"
)

// ErrBusy is returned by Hold when another process held the lock for
// longer than the wait.
var ErrBusy = errors.New("the file is locked by another process")

// Hold opens path, creating it with perm, and takes its lock, waiting up
// to wait for another process to let go. release lets go and closes the
// file.
func Hold(path string, perm os.FileMode, wait time.Duration) (release func(), err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, perm)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for {
		ok, err := TryLock(f)
		if err != nil {
			f.Close()
			return nil, err
		}
		if ok {
			return func() {
				Unlock(f)
				f.Close()
			}, nil
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, ErrBusy
		}
		time.Sleep(25 * time.Millisecond)
	}
}
