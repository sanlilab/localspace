package contract

import "time"

// LogRun is one earlier run of a unit whose log was kept when it started again.
type LogRun struct {
	// ID names the run by its start time, such as 20261126T213412Z.
	ID        string    `json:"id"`
	StartedAt time.Time `json:"startedAt"`
	// EndedAt is when the log was kept, which is when the next run started.
	EndedAt time.Time `json:"endedAt"`
	Size    int64     `json:"size"`
}
