package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A 404 must count as deleted by numeric code, not by rendered status text:
// GitHub (or a proxy in front of it) may word the reason phrase differently,
// and an error body may mention "404 Not Found" while the status is not 404.
func TestDeleteDeployKey404ByCodeNotText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Error("no hijacker")
			return
		}
		conn, bufrw, _ := hj.Hijack()
		fmt.Fprintf(bufrw, "HTTP/1.1 404 Whatever\r\nContent-Length: 2\r\n\r\n{}")
		_ = bufrw.Flush()
		_ = conn.Close()
	}))
	defer srv.Close()
	c := testClient(t, srv.Config.Handler)
	if err := c.DeleteDeployKey(context.Background(), "o/r", 42); err != nil {
		t.Fatalf("DeleteDeployKey on 404 (custom status text) = %v, want nil", err)
	}

	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"see 404 Not Found docs"}`)
	}))
	defer srv2.Close()
	c2 := testClient(t, srv2.Config.Handler)
	err := c2.DeleteDeployKey(context.Background(), "o/r", 42)
	if err == nil {
		t.Fatal("DeleteDeployKey on 403 mentioning 404 in body = nil, want error")
	}
	var se *statusError
	if !errors.As(err, &se) || se.Code != http.StatusForbidden {
		t.Errorf("DeleteDeployKey 403 err = %v, want statusError code 403", err)
	}
	if !strings.Contains(err.Error(), "403 Forbidden") {
		t.Errorf("err text %q lost the rendered status", err)
	}
}
