package unplug

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestForwardLargeBody(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		w.Write(body)
	}))
	defer backend.Close()
	target, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewServer(forwarder(target, (&net.Dialer{}).DialContext))
	defer front.Close()
	client := front.Client()
	client.Timeout = 5 * time.Second
	for _, n := range []int{512, 1400, 65536, 1 << 20} {
		body := bytes.Repeat([]byte("x"), n)
		resp, err := client.Post(front.URL, "application/octet-stream", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("%d bytes: %v", n, err)
		}
		got, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || !bytes.Equal(got, body) {
			t.Fatalf("sent %d bytes, got %d (%s, %v)", n, len(got), resp.Status, err)
		}
	}
}
