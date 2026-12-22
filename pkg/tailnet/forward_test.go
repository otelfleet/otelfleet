package tailnet

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"log/slog"
	"net"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func listenLoopback(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { ln.Close() })
	return ln
}

func serveEcho(t *testing.T, ln net.Listener) {
	t.Helper()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				io.Copy(c, c)
			}()
		}
	}()
}

func roundTrip(t *testing.T, c net.Conn, msg string) {
	t.Helper()
	require.NoError(t, c.SetDeadline(time.Now().Add(5*time.Second)))
	_, err := c.Write([]byte(msg))
	require.NoError(t, err)
	buf := make([]byte, len(msg))
	_, err = io.ReadFull(c, buf)
	require.NoError(t, err)
	assert.Equal(t, msg, string(buf))
}

func TestForward(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	t.Run("round trips bytes", func(t *testing.T) {
		backend := listenLoopback(t)
		serveEcho(t, backend)
		front := listenLoopback(t)
		f := Forward(front, backend.Addr().String(), logger)
		defer f.Close()

		c, err := net.Dial("tcp", front.Addr().String())
		require.NoError(t, err)
		defer c.Close()

		roundTrip(t, c, "foo")
		roundTrip(t, c, "bar")
	})

	t.Run("unspecified listen address reaches loopback", func(t *testing.T) {
		backend := listenLoopback(t)
		serveEcho(t, backend)
		_, port, err := net.SplitHostPort(backend.Addr().String())
		require.NoError(t, err)
		front := listenLoopback(t)
		f := Forward(front, "0.0.0.0:"+port, logger)
		defer f.Close()

		c, err := net.Dial("tcp", front.Addr().String())
		require.NoError(t, err)
		defer c.Close()

		roundTrip(t, c, "foo")
	})

	t.Run("tls front terminates and drops plaintext clients", func(t *testing.T) {
		cert, certPEM := selfSigned(t, "127.0.0.1")
		pool := x509.NewCertPool()
		require.True(t, pool.AppendCertsFromPEM(certPEM))
		backend := listenLoopback(t)
		serveEcho(t, backend)
		front := tls.NewListener(listenLoopback(t), &tls.Config{Certificates: []tls.Certificate{cert}})
		f := Forward(front, backend.Addr().String(), logger)
		defer f.Close()

		plain, err := net.Dial("tcp", front.Addr().String())
		require.NoError(t, err)
		defer plain.Close()
		_, err = plain.Write([]byte("GET / HTTP/1.1\r\n\r\n"))
		require.NoError(t, err)
		require.NoError(t, plain.SetReadDeadline(time.Now().Add(5*time.Second)))
		_, err = io.ReadAll(plain)
		assert.NotErrorIs(t, err, os.ErrDeadlineExceeded)

		c, err := tls.Dial("tcp", front.Addr().String(), &tls.Config{RootCAs: pool})
		require.NoError(t, err)
		defer c.Close()
		roundTrip(t, c, "foo")
	})

	t.Run("passthrough reaches a tls backend", func(t *testing.T) {
		cert, certPEM := selfSigned(t, "127.0.0.1")
		pool := x509.NewCertPool()
		require.True(t, pool.AppendCertsFromPEM(certPEM))
		backend := tls.NewListener(listenLoopback(t), &tls.Config{Certificates: []tls.Certificate{cert}})
		serveEcho(t, backend)
		front := listenLoopback(t)
		f := Forward(front, backend.Addr().String(), logger)
		defer f.Close()

		c, err := tls.Dial("tcp", front.Addr().String(), &tls.Config{RootCAs: pool})
		require.NoError(t, err)
		defer c.Close()

		roundTrip(t, c, "foo")
	})

	t.Run("unreachable backend closes the client and keeps accepting", func(t *testing.T) {
		backend := listenLoopback(t)
		backendAddr := backend.Addr().String()
		require.NoError(t, backend.Close())
		front := listenLoopback(t)
		f := Forward(front, backendAddr, logger)
		defer f.Close()

		c, err := net.Dial("tcp", front.Addr().String())
		require.NoError(t, err)
		defer c.Close()
		require.NoError(t, c.SetReadDeadline(time.Now().Add(5*time.Second)))
		_, err = io.ReadAll(c)
		assert.NotErrorIs(t, err, os.ErrDeadlineExceeded)

		revived, err := net.Listen("tcp", backendAddr)
		require.NoError(t, err)
		defer revived.Close()
		serveEcho(t, revived)

		c2, err := net.Dial("tcp", front.Addr().String())
		require.NoError(t, err)
		defer c2.Close()
		roundTrip(t, c2, "foo")
	})

	t.Run("close waits for connections to end", func(t *testing.T) {
		backend := listenLoopback(t)
		serveEcho(t, backend)
		front := listenLoopback(t)
		f := Forward(front, backend.Addr().String(), logger)

		c, err := net.Dial("tcp", front.Addr().String())
		require.NoError(t, err)
		defer c.Close()
		roundTrip(t, c, "foo")

		require.NoError(t, f.Close())

		require.NoError(t, c.SetReadDeadline(time.Now().Add(5*time.Second)))
		_, err = c.Read(make([]byte, 1))
		assert.ErrorIs(t, err, io.EOF)
		_, err = net.DialTimeout("tcp", front.Addr().String(), time.Second)
		assert.Error(t, err)
	})
}
