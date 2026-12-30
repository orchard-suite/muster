package broker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/orchard-suite/muster/internal/provider"
	"github.com/orchard-suite/muster/internal/provider/providertest"
	"github.com/orchard-suite/muster/internal/telemetry"
	"github.com/orchard-suite/platformkit/v3/events"
)

// down refuses the first sends, as a broker that is away does.
type down struct {
	refuse int
	got    chan events.Event
}

func (d *down) Send(_ context.Context, e events.Event) error {
	if d.refuse > 0 {
		d.refuse--
		return errors.New("the broker is away")
	}
	d.got <- e
	return nil
}

func TestAPushReachesTheBrokerInOrderThoughItWasAway(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	tel, err := telemetry.Setup(t.Context(), "", "", "test", log)
	if err != nil {
		t.Fatal(err)
	}
	store := providertest.Store(t)
	broker := &down{refuse: 2, got: make(chan events.Event, 4)}
	// The first process saves two pushes and stops before it sends one.
	first := New(store, broker, "https://muster.example.com", tel, log)
	first.Pushed(t.Context(), provider.GitHub, "d1", provider.Push{Repository: "github.com/acme/shop", Branch: "main", Commit: "c1"})
	first.Pushed(t.Context(), provider.GitHub, "d2", provider.Push{Repository: "github.com/acme/shop", Tag: "v1.2.0", Commit: "c2"})

	next := New(store, broker, "https://muster.example.com", tel, log)
	next.wait = time.Millisecond
	ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
	defer stop()
	go next.Run(ctx)
	for _, want := range []struct{ id, branch, tag string }{{"github:d1", "main", ""}, {"github:d2", "", "v1.2.0"}} {
		select {
		case e := <-broker.got:
			var p provider.Push
			if err := e.Decode(&p); err != nil || e.ID != want.id || e.Type != RepositoryPushed || e.Subject != "github.com/acme/shop" || p.Branch != want.branch || p.Tag != want.tag {
				t.Fatalf("event %+v with %+v, %v; want %+v", e, p, err, want)
			}
		case <-ctx.Done():
			t.Fatal("a saved push never reached the broker")
		}
	}
}
