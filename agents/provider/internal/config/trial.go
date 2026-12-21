package config

import "time"

// Trial is an in-memory grant from this PC's console. It is never loaded from agent.json.
type Trial struct {
	Circle          string
	NodeID          string
	GPUUUID         string
	Model           string
	Driver, Runtime string
	VRAMBytes       uint64
	Deadline        time.Time
	Done            func()
}
