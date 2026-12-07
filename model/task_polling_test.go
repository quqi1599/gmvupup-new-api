package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTaskPollingUsesTerminalStatusNotProgress(t *testing.T) {
	truncateTables(t)
	tasks := []Task{
		{TaskID: "full-but-pending", Status: TaskStatusInProgress, Progress: "100%", SubmitTime: 10},
		{TaskID: "recent", Status: TaskStatusInProgress, Progress: "10%", SubmitTime: 30},
		{TaskID: "success", Status: TaskStatusSuccess, Progress: "10%", SubmitTime: 10},
		{TaskID: "failure", Status: TaskStatusFailure, Progress: "100%", SubmitTime: 10},
	}
	require.NoError(t, DB.Create(&tasks).Error)

	timedOut := GetTimedOutUnfinishedTasks(20, 10)
	require.Len(t, timedOut, 1)
	require.Equal(t, "full-but-pending", timedOut[0].TaskID)
	unfinished := GetAllUnFinishSyncTasks(10)
	require.Len(t, unfinished, 2)
	require.Equal(t, "full-but-pending", unfinished[0].TaskID)
	require.Equal(t, "recent", unfinished[1].TaskID)
}
