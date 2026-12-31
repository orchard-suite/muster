// Package server is Muster's one port: its health, the forges' webhooks, and
// the device door. platformkit's guard stands in front of it and refuses
// every route that is not on the public list below.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/orchard-suite/muster/internal/provider"
	"github.com/orchard-suite/muster/internal/telemetry"
	"github.com/orchard-suite/muster/internal/tender"
	"github.com/orchard-suite/platformkit/v3/device"
	"github.com/orchard-suite/platformkit/v3/guard"
)

// webhookLimit is the largest webhook body read.
const webhookLimit = 25 << 20

// webhookPath is where a forge posts, with its kind after it.
const webhookPath = "/api/webhooks/"

// Forge is a provider that sends webhooks.
type Forge interface {
	Kind() provider.Kind
	provider.Webhooks
}

// Options are what the port serves.
type Options struct {
	Version string
	// AddressHeader is the header the proxy in front writes the caller's
	// address to; empty takes the connection's own.
	AddressHeader string
	Forges        []Forge
	// Delivered hears each delivery whose sender was checked.
	Delivered func(context.Context, provider.Kind, provider.Delivery)
	// Devices is the device door; nil keeps it shut.
	Devices *device.Door
	Tender  tender.Options
	Tel     *telemetry.Telemetry
	Log     *slog.Logger
}

// New builds the port.
func New(o Options) (*guard.Port, error) {
	mux := guard.NewMux()
	public := []guard.Door{{Pattern: "GET /healthz", Why: "the cluster asks whether the process runs"}}
	mux.Handle("GET /healthz", o.Tel.Middleware("/healthz", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "version": o.Version})
	})))
	for _, f := range o.Forges {
		route := webhookPath + string(f.Kind())
		mux.Handle("POST "+route, o.Tel.Middleware(route, o.webhook(f)))
		public = append(public, guard.Door{Pattern: "POST " + route, Why: "a forge signs its delivery in a header of its own", Keyed: true})
	}
	if o.Devices != nil {
		tender.Routes(mux, o.Devices, o.Tender)
	}
	return guard.New(mux, guard.Config{Service: telemetry.Service, Kind: guard.Machines, Public: public, AddressHeader: o.AddressHeader}, o.Log)
}

func (o Options) webhook(f Forge) http.Handler {
	kind := f.Kind()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proof := f.Proof(r.Header)
		if proof == "" {
			o.Tel.Webhook(r.Context(), string(kind), "rejected")
			http.Error(w, "not signed", http.StatusUnauthorized)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, webhookLimit))
		if err != nil {
			http.Error(w, "unreadable", http.StatusBadRequest)
			return
		}
		d, err := f.Webhook(r.Context(), r.Header, body)
		if err != nil {
			o.Tel.Webhook(r.Context(), string(kind), "rejected")
			o.Log.WarnContext(r.Context(), "webhook rejected", "provider", kind, "error", err)
			if errors.Is(err, provider.ErrSender) {
				guard.UnknownKey(r, proof)
				http.Error(w, "rejected", http.StatusUnauthorized)
				return
			}
			http.Error(w, "rejected", http.StatusBadRequest)
			return
		}
		o.Delivered(context.WithoutCancel(r.Context()), kind, d)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("OK"))
	})
}
