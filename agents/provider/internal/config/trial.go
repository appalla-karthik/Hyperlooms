package config

import (
	"context"
	"time"
)

// Trial is an in-memory grant from this PC's console. It is never loaded from agent.json.
type Trial struct {
	NativeDigits bool
	// AcceptLease serializes hosted pickup with a local pause or emergency stop.
	AcceptLease     func() bool
	Consent         context.Context
	Circle          string
	NodeID          string
	GPUUUID         string
	Model           string
	Driver, Runtime string
	VRAMBytes       uint64
	Deadline        time.Time
	Done            func()
}

// Bind stops this single offer without disconnecting the provider session.
func (g Trial) Bind(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithDeadline(parent, g.Deadline)
	if g.Consent == nil {
		return ctx, cancel
	}
	detach := context.AfterFunc(g.Consent, cancel)
	if g.Consent.Err() != nil {
		cancel()
	}
	return ctx, func() { detach(); cancel() }
}
