package main

import (
	"context"
	"errors"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"ratoneando/history"
	"ratoneando/utils/logger"
)

// The host stops a replaced deployment with SIGTERM and, after its draining time, with SIGKILL.
// These two add up to 13 seconds, so the draining time has to be higher than that: 15 seconds.
const (
	// Longer than the 8 seconds a search waits for a store that does not answer.
	requestsTimeout = 10 * time.Second
	historyTimeout  = 3 * time.Second
)

// serve runs the API until it fails or the process is asked to stop. When asked to stop it finishes
// the requests in progress, writes the queued price history and returns nil, so the process exits
// with code 0. A second signal stops it right away.
func serve(handler http.Handler, port string) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	server := &http.Server{Addr: ":" + port, Handler: handler}

	failed := make(chan error, 1)
	go func() {
		logger.Log("Starting server on port " + port)
		failed <- server.ListenAndServe()
	}()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		stop()
	}

	logger.Log("Shutting down")

	requests, cancelRequests := context.WithTimeout(context.Background(), requestsTimeout)
	defer cancelRequests()
	if err := server.Shutdown(requests); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.LogWarn("Some requests did not finish in time: " + err.Error())
	}

	pending, cancelPending := context.WithTimeout(context.Background(), historyTimeout)
	defer cancelPending()
	if err := history.Close(pending); err != nil {
		logger.LogError("Price history did not close cleanly: " + err.Error())
	}

	logger.Log("Server stopped")
	return nil
}
