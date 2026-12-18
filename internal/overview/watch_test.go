package overview

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStopLetsTheFolderBeDeleted(t *testing.T) {
	r := &Reader{Dir: filepath.Join(t.TempDir(), "sessions")}
	done := make(chan struct{})
	go func() {
		r.Watch(func() {})
		close(done)
	}()
	// AUDIT_0034: depends on timing; a slow machine can fail it (see docs/audit.md)
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(r.Dir); err != nil {
		t.Fatalf("Watch didn't create the folder: %v", err)
	}

	r.Stop()
	if err := os.RemoveAll(r.Dir); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Watch didn't return after Stop")
	}
	if _, err := os.Stat(r.Dir); !os.IsNotExist(err) {
		t.Errorf("folder recreated after Stop (stat: %v)", err)
	}
}
