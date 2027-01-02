package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestRunAndShutdownServeError(t *testing.T) {
	t.Parallel()

	s := New("127.0.0.1:0", &fakeDB{})
	lnCh := make(chan net.Listener, 1)
	s.srv.BaseContext = func(ln net.Listener) context.Context {
		lnCh <- ln
		return context.Background()
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	s.shutdownTimeout = time.Second
	go func() { done <- s.RunAndShutdown(ctx) }()

	ln := <-lnCh
	if err := ln.Close(); err != nil {
		t.Fatalf("listener Close() error: %v", err)
	}

	select {
	case err := <-done:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("RunAndShutdown() error = %v, want %v", err, net.ErrClosed)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunAndShutdown did not return after serve error")
	}
}

func TestRunAndShutdownListenError(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	s := New(ln.Addr().String(), &fakeDB{})
	s.shutdownTimeout = time.Second
	if err := s.RunAndShutdown(t.Context()); err == nil {
		t.Fatal("RunAndShutdown() error = nil, want listen error")
	}
}

func TestRunAndShutdownGraceful(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	release := make(chan struct{})
	shutdownStarted := make(chan struct{})

	s := New("127.0.0.1:0", &fakeDB{})
	s.srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		_, _ = w.Write([]byte("done"))
	})
	s.srv.RegisterOnShutdown(func() { close(shutdownStarted) })

	addrCh := make(chan net.Addr, 1)
	s.srv.BaseContext = func(ln net.Listener) context.Context {
		addrCh <- ln.Addr()
		return context.Background()
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	s.shutdownTimeout = 5 * time.Second
	go func() { done <- s.RunAndShutdown(ctx) }()

	addr := <-addrCh
	client := &http.Client{Timeout: 5 * time.Second}

	type response struct {
		code int
		body string
		err  error
	}
	respCh := make(chan response, 1)
	go func() {
		resp, err := client.Get("http://" + addr.String() + "/")
		if err != nil {
			respCh <- response{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		respCh <- response{code: resp.StatusCode, body: string(body), err: err}
	}()

	<-started
	cancel()
	<-shutdownStarted

	select {
	case err := <-done:
		t.Fatalf("RunAndShutdown returned before in-flight request finished: %v", err)
	default:
	}

	close(release)

	got := <-respCh
	if got.err != nil {
		t.Fatalf("request failed: %v", got.err)
	}
	if got.code != http.StatusOK || got.body != "done" {
		t.Errorf("response = (%d, %q), want (%d, %q)", got.code, got.body, http.StatusOK, "done")
	}
	if err := <-done; err != nil {
		t.Errorf("RunAndShutdown() error = %v, want nil", err)
	}
}

func TestRunAndShutdownTimeout(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	release := make(chan struct{})
	handlerDone := make(chan struct{})

	s := New("127.0.0.1:0", &fakeDB{})
	s.srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		close(handlerDone)
	})

	addrCh := make(chan net.Addr, 1)
	s.srv.BaseContext = func(ln net.Listener) context.Context {
		addrCh <- ln.Addr()
		return context.Background()
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	s.shutdownTimeout = 20 * time.Millisecond
	go func() { done <- s.RunAndShutdown(ctx) }()

	addr := <-addrCh
	client := &http.Client{Timeout: 5 * time.Second}
	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, err := client.Get("http://" + addr.String() + "/")
		if err != nil {
			return
		}
		_ = resp.Body.Close()
	}()

	<-started
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("RunAndShutdown() error = %v, want %v", err, context.DeadlineExceeded)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunAndShutdown did not return after shutdown timeout")
	}

	close(release)
	<-handlerDone
	<-reqDone
}
