package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAwaitDeferredPollsUntilFinalOutcome(t *testing.T) {
	var polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/requests" {
			w.WriteHeader(http.StatusAccepted)
			io.WriteString(w, `{"status_url":"/v1/requests/status?request_id=deferred"}`)
			return
		}
		if polls.Add(1) == 1 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := server.Client()
	initial, err := client.Post(server.URL+"/v1/requests", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	status, err := awaitDeferred(context.Background(), client, server.URL+"/v1/requests", initial)
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusOK || polls.Load() < 2 {
		t.Fatalf("final status=%d, polls=%d", status, polls.Load())
	}
}

func TestAwaitDeferredRejectsCrossOriginStatusURL(t *testing.T) {
	initial := &http.Response{
		StatusCode: http.StatusAccepted,
		Body:       io.NopCloser(strings.NewReader(`{"status_url":"http://example.invalid/status"}`)),
	}
	_, err := awaitDeferred(context.Background(), &http.Client{}, "http://127.0.0.1:8080/v1/requests", initial)
	if err == nil {
		t.Fatal("cross-origin status URL was accepted")
	}
}
