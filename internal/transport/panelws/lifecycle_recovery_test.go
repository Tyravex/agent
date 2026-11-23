package panelws

import "testing"

func TestLifecycleRecoveryIncludesOldExecutors(t *testing.T) {
	c := &Client{}
	old := &Session{}
	c.lifecycle.sessions = map[*Session]struct{}{old: {}}
	if !c.lifecycleIdle() {
		t.Fatal("idle client blocked")
	}
	old.commandState.active = true
	if c.lifecycleIdle() {
		t.Fatal("active disconnected executor ignored")
	}
	old.commandState.active = false
	if !c.lifecycleIdle() {
		t.Fatal("finished executor blocked")
	}
}
