//go:build unix

package cli

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestManagedNomadJobLogsAndNodeUseTLSAndACL(t *testing.T) {
	dir := t.TempDir()
	ca := nomadTestCertificate(t, dir, "ca", nil, nil, 1)
	server := nomadTestCertificate(t, dir, "server", ca.Leaf, ca.PrivateKey, 2)
	nomadTestCertificate(t, dir, "cli", ca.Leaf, ca.PrivateKey, 3)
	const token = "04b49fa9-6f69-47c8-a95a-ff3bae202092"
	tokenFile := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenFile, []byte(token+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := (nomadSecurity{TLSDir: dir, TokenFile: tokenFile}).save(dir); err != nil {
		t.Fatal(err)
	}
	security, err := readNomadSecurity(dir)
	if err != nil {
		t.Fatal(err)
	}
	client, err := security.client(localNomad)
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()

	pool := x509.NewCertPool()
	pool.AddCert(ca.Leaf)
	const id = "00000000-1111-2222-3333-444444444444"
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Nomad-Token") != token || r.Host != "127.0.0.1:4646" ||
			len(r.TLS.PeerCertificates) != 1 || r.TLS.PeerCertificates[0].Subject.CommonName != "cli" {
			t.Error("request did not authenticate as the managed Nomad client")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var body string
		switch r.URL.Path {
		case "/v1/job/secure-job":
			body = `{"ID":"secure-job","Version":1}`
		case "/v1/job/secure-job/allocations":
			body = `[{"ID":"` + id + `","JobVersion":1,"TaskStates":{"check":{}}}]`
		case "/v1/client/fs/logs/" + id:
			if r.URL.Query().Get("task") != "check" {
				t.Error("unexpected log task")
			}
			body = "secure task output\n"
		case "/v1/nodes":
			body = `[{"ID":"` + id + `","Status":"ready"}]`
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{server}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert}
	srv.StartTLS()
	defer srv.Close()
	client.Transport.(*secureNomadTransport).DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}

	for _, follow := range []bool{false, true} {
		body, err := openNomadJobLog(t.Context(), client, security.address(), nomadLogOptions{job: "secure-job", follow: follow})
		if err != nil {
			t.Fatalf("follow=%t: %v", follow, err)
		}
		data, err := io.ReadAll(body)
		body.Close()
		if err != nil || string(data) != "secure task output\n" {
			t.Fatalf("follow=%t: output %q, %v", follow, data, err)
		}
	}
	res, err := nomadNodeOperation(t.Context(), client, "ls", "")
	if err != nil || len(res.Nodes) != 1 || res.Nodes[0].ID != id {
		t.Fatalf("secure node list: %+v, %v", res, err)
	}
}
