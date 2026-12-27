package proxy

import (
	"context"
	"errors"
	"fmt"

	"github.com/fr13n8/raido/proxy/protocol"
	"github.com/fr13n8/raido/proxy/transport"
)

func register(ctx context.Context, conn transport.StreamConn, token protocol.Token, routes func() ([]string, error)) error {
	ctx, cancel := context.WithTimeout(ctx, protocol.HandshakeTimeout)
	defer cancel()
	stream, err := conn.AcceptStream(ctx)
	if err != nil {
		return err
	}
	defer stream.Close()
	deadline, _ := ctx.Deadline()
	if err := stream.SetDeadline(deadline); err != nil {
		return err
	}
	req, err := protocol.ReadRequest(stream)
	if err != nil {
		return err
	}
	if req.Command != protocol.GetRoutes {
		return errors.New("expected registration request")
	}
	if err := token.Write(stream); err != nil {
		return err
	}
	addrs, err := routes()
	if err != nil {
		return err
	}
	if err := protocol.WriteRoutes(stream, protocol.Routes{Name: GetUserAndHostname(), Routes: addrs}); err != nil {
		return err
	}
	if err := protocol.ReadResponse(stream); err != nil {
		return fmt.Errorf("proxy registration failed: %w", err)
	}
	return nil
}

func requestRoutes(ctx context.Context, conn transport.StreamConn, token protocol.Token) (protocol.Routes, error) {
	ctx, cancel := context.WithTimeout(ctx, protocol.HandshakeTimeout)
	defer cancel()
	stream, err := conn.OpenStream(ctx)
	if err != nil {
		return protocol.Routes{}, err
	}
	defer stream.Close()
	deadline, _ := ctx.Deadline()
	if err := stream.SetDeadline(deadline); err != nil {
		return protocol.Routes{}, err
	}
	if err := protocol.WriteRequest(stream, protocol.Request{Command: protocol.GetRoutes}); err != nil {
		return protocol.Routes{}, err
	}
	if err := token.Verify(stream); err != nil {
		return protocol.Routes{}, err
	}
	info, err := protocol.ReadRoutes(stream)
	if err != nil {
		return protocol.Routes{}, err
	}
	return info, protocol.WriteResponse(stream, true)
}
