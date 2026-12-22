package tailnet

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
)

type Forwarder struct {
	ln     net.Listener
	target string
	logger *slog.Logger

	acceptDone chan struct{}
	wg         sync.WaitGroup

	mu     sync.Mutex
	closed bool
	conns  map[net.Conn]struct{}
}

func Forward(ln net.Listener, listenAddr string, logger *slog.Logger) *Forwarder {
	f := &Forwarder{
		ln:         ln,
		target:     dialAddr(listenAddr),
		logger:     logger,
		acceptDone: make(chan struct{}),
		conns:      map[net.Conn]struct{}{},
	}
	go f.acceptLoop()
	return f
}

func dialAddr(listenAddr string) string {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return listenAddr
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func (f *Forwarder) Close() error {
	err := f.ln.Close()
	<-f.acceptDone

	f.mu.Lock()
	f.closed = true
	for c := range f.conns {
		c.Close()
	}
	f.mu.Unlock()

	f.wg.Wait()
	return err
}

func (f *Forwarder) acceptLoop() {
	defer close(f.acceptDone)
	for {
		client, err := f.ln.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				f.logger.With("err", err, "target", f.target).Error("tailnet listener stopped accepting connections")
			}
			return
		}
		if !f.track(client) {
			client.Close()
			return
		}
		f.wg.Add(1)
		go f.handle(client)
	}
}

func (f *Forwarder) track(c net.Conn) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return false
	}
	f.conns[c] = struct{}{}
	return true
}

func (f *Forwarder) untrack(c net.Conn) {
	f.mu.Lock()
	delete(f.conns, c)
	f.mu.Unlock()
}

func (f *Forwarder) handle(client net.Conn) {
	defer f.wg.Done()
	defer f.untrack(client)
	defer client.Close()

	backend, err := net.Dial("tcp", f.target)
	if err != nil {
		f.logger.With("err", err, "target", f.target).Warn("failed to reach local listener for tailnet connection")
		return
	}
	if !f.track(backend) {
		backend.Close()
		return
	}
	defer f.untrack(backend)
	defer backend.Close()

	var pipes sync.WaitGroup
	pipes.Add(2)
	go func() {
		defer pipes.Done()
		pipe(backend, client)
	}()
	go func() {
		defer pipes.Done()
		pipe(client, backend)
	}()
	pipes.Wait()
}

func pipe(dst, src net.Conn) {
	// Half-close only after a clean EOF so the peer can finish its response; any error closes both sides.
	_, err := io.Copy(dst, src)
	if cw, ok := dst.(interface{ CloseWrite() error }); ok && err == nil {
		cw.CloseWrite()
		return
	}
	dst.Close()
	src.Close()
}
