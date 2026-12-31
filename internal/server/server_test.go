package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orchard-suite/muster/internal/provider"
	"github.com/orchard-suite/muster/internal/provider/github"
	"github.com/orchard-suite/muster/internal/provider/gitlab"
	"github.com/orchard-suite/muster/internal/state"
	"github.com/orchard-suite/muster/internal/telemetry"
	"github.com/orchard-suite/muster/internal/tender"
	"github.com/orchard-suite/platformkit/v3/device"
	"github.com/orchard-suite/platformkit/v3/device/devicetest"
	"github.com/orchard-suite/platformkit/v3/guard"
	"github.com/orchard-suite/platformkit/v3/guard/guardtest"
)

// everyRoute is the port with every route on, and the deliveries it let in.
func everyRoute(t *testing.T) (*guard.Port, *[]provider.Delivery) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	tel, err := telemetry.Setup(context.Background(), "", "", "test", log)
	if err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	gh, err := github.New(github.Config{WebhookSecret: "s3cret"}, store, http.DefaultClient, log)
	if err != nil {
		t.Fatal(err)
	}
	gl, err := gitlab.New(gitlab.Config{URL: "https://git.example.com", WebhookSecret: "s3cret", Allowed: []string{"acme"}}, store, http.DefaultClient, log)
	if err != nil {
		t.Fatal(err)
	}
	ca := devicetest.New(t)
	door, err := device.New(device.Config{Audience: "https://muster.example.com", Roots: ca.Roots, HTTP: ca.Server.Client()}, log)
	if err != nil {
		t.Fatal(err)
	}
	var got []provider.Delivery
	port, err := New(Options{Version: "test", Forges: []Forge{gh, gl}, Devices: door, Tender: tender.Options{Store: store, Every: time.Minute, Tel: tel, Log: log}, Tel: tel, Log: log,
		Delivered: func(_ context.Context, _ provider.Kind, d provider.Delivery) { got = append(got, d) }})
	if err != nil {
		t.Fatal(err)
	}
	return port, &got
}

func TestEveryPortIsShut(t *testing.T) {
	port, _ := everyRoute(t)
	guardtest.Shut(t, port)
}

func TestOnlyTheForgesDeliveryIsTaken(t *testing.T) {
	port, got := everyRoute(t)
	for _, c := range []struct {
		token string
		want  int
	}{{"", http.StatusUnauthorized}, {"guess", http.StatusUnauthorized}, {"s3cret", http.StatusAccepted}} {
		r := httptest.NewRequest(http.MethodPost, "/api/webhooks/gitlab", strings.NewReader(`{"project":{"path_with_namespace":"acme/api"}}`))
		if c.token != "" {
			r.Header.Set("X-Gitlab-Token", c.token)
		}
		w := httptest.NewRecorder()
		port.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("token %q answered %d, want %d", c.token, w.Code, c.want)
		}
	}
	if len(*got) != 1 {
		t.Errorf("%d deliveries were let in, want the forge's one", len(*got))
	}
}
