package tailnet

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/ntfy"
	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
)

func TestPrivateTailnet(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	t.Setenv("TS_NO_LOGS_NO_SUPPORT", "true")
	c := &testcontrol.Server{
		DERPMap:        integration.RunDERPAndSTUN(t, t.Logf, "127.0.0.1"),
		DNSConfig:      &tailcfg.DNSConfig{Proxied: true},
		MagicDNSDomain: "sortie.test",
		Logf:           t.Logf,
	}
	c.HTTPTestServer = httptest.NewUnstartedServer(c)
	c.HTTPTestServer.Start()
	t.Cleanup(c.HTTPTestServer.Close)
	start := func(host string) *tsnet.Server {
		s := &tsnet.Server{Hostname: host, Dir: t.TempDir(), ControlURL: c.HTTPTestServer.URL, Ephemeral: true, AuthKey: "test-only"}
		t.Cleanup(func() { s.Close() })
		if _, err := s.Up(ctx); err != nil {
			t.Fatal(err)
		}
		return s
	}
	topic := "sortie-guest"
	guest := start(topic)
	lc, err := guest.LocalClient()
	if err != nil {
		t.Fatal(err)
	}
	st, err := lc.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	name := strings.TrimSuffix(st.Self.DNSName, ".")
	const port = backend.TailnetPort
	const addr = "tcFIXTURE0123456789abcdef"
	host := ipn.HostPort(fmt.Sprintf("%s:%d", name, port))
	cfg := &ipn.ServeConfig{
		TCP: map[uint16]*ipn.TCPPortHandler{port: {HTTP: true}},
		Web: map[ipn.HostPort]*ipn.WebServerConfig{
			host: {Handlers: map[string]*ipn.HTTPHandler{"/": {Text: "tailcat=" + addr}}},
		},
	}
	if err := lc.SetServeConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	launcher := start("launcher")
	client := launcher.HTTPClient()
	client.Timeout = 3 * time.Second
	r := backend.TailnetRendezvous{HTTP: client, Timing: ntfy.Default()}
	got, err := r.WaitAddress(ctx, topic, 20*time.Second, func() error { return nil })
	if err != nil || got != addr {
		t.Fatalf("Serve lookup failed: %v", err)
	}
}
