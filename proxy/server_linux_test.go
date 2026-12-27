package proxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/fr13n8/raido/agent"
	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/transport"
	"github.com/fr13n8/raido/proxy/transport/quic"
	"github.com/fr13n8/raido/proxy/transport/tcp"
	"github.com/fr13n8/raido/utils/certs"
)

func TestAgentLifecycle(t *testing.T) {
	token := protocol.Token{1}
	path := t.TempDir() + "/token"
	if err := os.WriteFile(path, []byte(hex.EncodeToString(token[:])), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(protocol.TokenFileEnv, path)
	serverTLS, err := certs.NewSelfSignedCertManager("localhost", t.TempDir()).GetTLSConfig()
	if err != nil {
		t.Fatal(err)
	}
	serverTLS.NextProtos = []string{protocol.Name}
	serverTLS.VerifyConnection = protocol.VerifyVersion
	cert, err := x509.ParseCertificate(serverTLS.Certificates[0].Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	clientTLS := &tls.Config{RootCAs: roots, ServerName: "localhost", NextProtos: []string{protocol.Name}, VerifyConnection: protocol.VerifyVersion}
	for _, pair := range []struct {
		name           string
		server, client transport.Transport
	}{
		{"tcp", tcp.NewTCPTransport(serverTLS), tcp.NewTCPTransport(clientTLS)},
		{"quic", quic.NewQUICTransport(serverTLS), quic.NewQUICTransport(clientTLS)},
	} {
		t.Run(pair.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			manager := agent.NewAgentManager()
			srv, err := NewServer(ctx, pair.server, "127.0.0.1:0", manager)
			if err != nil {
				t.Fatal(err)
			}
			stopped := make(chan error, 1)
			go func() { stopped <- srv.Listen(ctx) }()
			for _, remove := range []bool{true, false} {
				agentCtx, stop := context.WithCancel(ctx)
				done := make(chan error, 1)
				dialer := NewDialer(pair.client, srv.listener.Addr().String(), token)
				go func() { done <- dialer.Run(agentCtx) }()
				var id string
				for id == "" {
					select {
					case err := <-done:
						stop()
						t.Fatalf("agent stopped before registration: %v", err)
					case <-ctx.Done():
						stop()
						t.Fatal(ctx.Err())
					case <-time.After(time.Millisecond):
						for key := range manager.GetAllAgents() {
							id = key
						}
					}
				}
				if remove {
					if err := manager.RemoveAgent(id); err != nil {
						stop()
						t.Fatal(err)
					}
				} else {
					stop()
				}
				select {
				case err := <-done:
					stop()
					if err != nil || ctx.Err() != nil {
						t.Fatalf("agent exit: %v (context %v)", err, ctx.Err())
					}
				case <-ctx.Done():
					stop()
					t.Fatal(ctx.Err())
				}
				for manager.GetAgent(id) != nil {
					select {
					case <-ctx.Done():
						t.Fatal("disconnected agent still listed")
					case <-time.After(time.Millisecond):
					}
				}
			}
			cancel()
			if err := <-stopped; err != nil {
				t.Fatal(err)
			}
		})
	}
}
