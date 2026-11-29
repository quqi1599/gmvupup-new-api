package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReleaseBackgroundJobsWaitForActivation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	activationFile := filepath.Join(t.TempDir(), "active")
	started := make(chan struct{})
	startReleaseBackgroundJobs(ctx, activationFile, func() { close(started) })
	select {
	case <-started:
		t.Fatal("background jobs started before activation")
	case <-time.After(50 * time.Millisecond):
	}

	if err := os.WriteFile(activationFile, []byte("active\n"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("background jobs did not start after activation")
	}
}
