package main

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// A staged replica can serve readiness and new requests before inheriting the
// scheduled jobs. The release controller creates its marker only after the
// previous container has stopped.
func startReleaseBackgroundJobs(ctx context.Context, activationFile string, start func()) {
	if activationFile == "" {
		start()
		return
	}
	common.SysLog("release background jobs awaiting activation")
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for ctx.Err() == nil {
			info, err := os.Stat(activationFile)
			if err == nil && info.Mode().IsRegular() {
				if ctx.Err() == nil {
					start()
					common.SysLog("release background jobs activated")
				}
				return
			}
			if err == nil || !errors.Is(err, os.ErrNotExist) {
				common.SysError("release activation marker is not a readable regular file")
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
