package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"ratoneando/config"
	"ratoneando/history"
	"ratoneando/products"
	"ratoneando/utils/logger"
)

const batches = 40

// TestMain lets the test binary act as the API, so the tests can send it a real signal and look at
// its exit code.
func TestMain(m *testing.M) {
	if port := os.Getenv("SERVE_TEST_PORT"); port != "" {
		logger.Init()
		config.HISTORY_ENABLED = true
		config.HISTORY_DB_PATH = os.Getenv("SERVE_TEST_DB")
		history.Init()

		mux := http.NewServeMux()
		mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {})
		mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
			fmt.Println("request in progress")
			time.Sleep(700 * time.Millisecond)
			for i := 0; i < batches; i++ {
				history.Record([]products.Schema{{Source: "disco", ID: fmt.Sprint(i), Name: "Leche 1 L", Price: 1000}})
			}
			io.WriteString(w, "done")
		})
		if err := serve(mux, port); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type process struct {
	*exec.Cmd
	url    string
	db     string
	output *bytes.Buffer
}

func startServer(t *testing.T) *process {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := fmt.Sprint(listener.Addr().(*net.TCPAddr).Port)
	listener.Close()

	p := &process{
		Cmd:    exec.Command(os.Args[0]),
		url:    "http://127.0.0.1:" + port,
		db:     filepath.Join(t.TempDir(), "history.db"),
		output: &bytes.Buffer{},
	}
	p.Env = append(os.Environ(), "SERVE_TEST_PORT="+port, "SERVE_TEST_DB="+p.db)
	p.Stdout, p.Stderr = p.output, p.output
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Process.Kill() })

	for i := 0; i < 100; i++ {
		if response, err := http.Get(p.url + "/ready"); err == nil {
			response.Body.Close()
			return p
		}
		time.Sleep(50 * time.Millisecond)
	}
	p.Process.Kill()
	p.Wait()
	t.Fatalf("the server did not start:\n%s", p.output)
	return nil
}

func (p *process) stop(t *testing.T) {
	t.Helper()
	if err := p.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
}

func (p *process) expectCleanExit(t *testing.T) {
	t.Helper()
	if err := p.Wait(); err != nil {
		t.Fatalf("expected exit code 0, got %v:\n%s", err, p.output)
	}
}

func TestSigtermWhenIdleExitsWithZero(t *testing.T) {
	p := startServer(t)
	started := time.Now()
	p.stop(t)
	p.expectCleanExit(t)
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("an idle server took %s to stop", elapsed)
	}
}

func TestSigtermFinishesTheRequestAndItsReadings(t *testing.T) {
	p := startServer(t)

	type reply struct {
		body string
		err  error
	}
	replies := make(chan reply, 1)
	go func() {
		response, err := http.Get(p.url + "/slow")
		if err != nil {
			replies <- reply{err: err}
			return
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		replies <- reply{string(body), err}
	}()

	time.Sleep(200 * time.Millisecond) // the request is in progress
	p.stop(t)
	time.Sleep(100 * time.Millisecond)
	if response, err := http.Get(p.url + "/ready"); err == nil {
		response.Body.Close()
		t.Error("expected new requests to be refused while stopping")
	}

	if got := <-replies; got.err != nil || got.body != "done" {
		t.Fatalf("the request in progress was cut: %+v", got)
	}
	p.expectCleanExit(t)

	store, err := history.Open(p.db)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for i := 0; i < batches; i++ {
		// Recording the same price again is "unchanged" only if the reading was saved.
		result, err := store.Record([]history.Item{{Source: "disco", ID: fmt.Sprint(i), Name: "Leche 1 L", Price: 1000}})
		if err != nil {
			t.Fatal(err)
		}
		if result.Unchanged != 1 {
			t.Fatalf("reading %d was lost", i)
		}
	}
}

func TestServeReportsAPortInUse(t *testing.T) {
	logger.Init()
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	if err := serve(http.NewServeMux(), fmt.Sprint(listener.Addr().(*net.TCPAddr).Port)); err == nil {
		t.Fatal("expected an error")
	}
}
