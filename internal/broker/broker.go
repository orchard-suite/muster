// Package broker puts what the forges tell Muster onto the estate's broker,
// as CloudEvents, after the webhook door checked who sent it. An event is
// saved with the state first and sent from there, so a broker that is down
// loses nothing and never holds up a webhook's answer.
package broker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/orchard-suite/muster/internal/provider"
	"github.com/orchard-suite/muster/internal/state"
	"github.com/orchard-suite/muster/internal/telemetry"
	"github.com/orchard-suite/platformkit/v3/events"
)

// RepositoryPushed is the event for one branch or tag that moved. Its
// subject is the repository as host/owner/name, and its data is a
// provider.Push.
const RepositoryPushed = "muster.repository.pushed"

// keep is how long an event waits for the broker. Past it the event is old
// news: every reader's own clock has read the forge since.
const keep = 24 * time.Hour

// The wait after a send that failed, doubled each time up to the longest.
const (
	firstWait   = 2 * time.Second
	longestWait = 5 * time.Minute
)

// sendLimit is how long one send may take.
const sendLimit = 30 * time.Second

// Outbox saves events and sends them in the order they came.
type Outbox struct {
	store  *state.Store
	sender events.Sender
	source string
	tel    *telemetry.Telemetry
	log    *slog.Logger
	wake   chan struct{}
	wait   time.Duration
}

// New makes an outbox whose events name source, Muster's own address.
func New(store *state.Store, sender events.Sender, source string, tel *telemetry.Telemetry, log *slog.Logger) *Outbox {
	return &Outbox{store: store, sender: sender, source: source, tel: tel, log: log, wake: make(chan struct{}, 1), wait: firstWait}
}

// Pushed saves a push for the broker. A push that cannot be saved is logged
// and left to the readers' own clocks: the webhook is answered either way.
func (o *Outbox) Pushed(ctx context.Context, kind provider.Kind, delivery string, p provider.Push) {
	id := string(kind) + ":" + delivery
	if delivery == "" {
		id = fmt.Sprintf("%s:%s@%s%s@%s", kind, p.Repository, p.Branch, p.Tag, p.Commit)
	}
	now := time.Now()
	e, err := events.New(id, o.source, RepositoryPushed, p.Repository, now, events.Suite{Actor: "system:" + string(kind), Authority: "system:muster", Cause: "webhook " + id, Effects: []string{p.Repository}}, p)
	if err == nil {
		var body []byte
		if body, err = json.Marshal(e); err == nil {
			err = o.store.PutEvent(ctx, id, body, now)
		}
	}
	if err != nil {
		o.tel.Event(ctx, "unsaved")
		o.log.ErrorContext(ctx, "push not saved for the broker", "repo", p.Repository, "delivery", delivery, "error", err)
		return
	}
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

// Run sends what is saved until ctx ends, what an earlier run left first.
func (o *Outbox) Run(ctx context.Context) {
	wait := o.wait
	for ctx.Err() == nil {
		sent, err := o.sendNext(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			o.tel.Event(ctx, "failed")
			o.log.WarnContext(ctx, "event not sent; it is tried again", "wait", wait.String(), "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
			wait = min(wait*2, longestWait)
			continue
		}
		wait = o.wait
		if sent {
			continue
		}
		select {
		case <-ctx.Done():
		case <-o.wake:
		}
	}
}

// sendNext sends the oldest saved event and forgets it; false when none waits.
func (o *Outbox) sendNext(ctx context.Context) (bool, error) {
	dropped, err := o.store.DropEvents(ctx, time.Now().Add(-keep))
	if err != nil {
		return false, err
	}
	for range dropped {
		o.tel.Event(ctx, "expired")
	}
	if dropped > 0 {
		o.log.WarnContext(ctx, "events the broker never took are old news; dropped", "events", dropped)
	}
	id, body, err := o.store.NextEvent(ctx)
	if err != nil || id == "" {
		return false, err
	}
	e, err := events.Parse(body)
	if err != nil {
		// One that cannot be read never will be, and must not hold up the rest.
		o.log.ErrorContext(ctx, "saved event unreadable; dropped", "id", id, "error", err)
		return true, o.store.ForgetEvent(ctx, id)
	}
	limited, cancel := context.WithTimeout(ctx, sendLimit)
	defer cancel()
	if err := o.sender.Send(limited, e); err != nil {
		return false, err
	}
	o.tel.Event(ctx, "sent")
	o.log.InfoContext(ctx, "event sent to the broker", "type", e.Type, "id", e.ID, "subject", e.Subject, "waited", time.Since(e.Time).Round(time.Millisecond).String())
	return true, o.store.ForgetEvent(ctx, id)
}
