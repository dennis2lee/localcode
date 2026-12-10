package appctl_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"localcode/internal/appctl"
	"localcode/internal/appctl/appctltest"
)

// Review A13. A connect of a window already this conversation's decides
// which target to close under the manager's lock: read after it, the
// kept connection's target races a disconnect that closes it (-race
// reports it; a double close was the result).
func TestAConnectRacesNoDisconnect(t *testing.T) {
	back := appctltest.New()
	m := appctl.NewManager(back)
	m.SetListen("127.0.0.1", true)
	back.Add(appctl.Window{Handle: 1, PID: 1, Exe: "notepad.exe", Title: "n"})
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				m.CloseAll()
			}
		}
	}()
	for range 3000 {
		back.Touch(time.Now())
		_, _ = m.Connect(context.Background(), "s1", appctltest.Token(1), nil)
	}
	close(stop)
	wg.Wait()
}
