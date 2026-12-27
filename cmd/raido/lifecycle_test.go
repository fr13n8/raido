package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"
	pb "github.com/fr13n8/raido/proto/service"
	"github.com/fr13n8/raido/proto/service/serviceconnect"
	"google.golang.org/protobuf/proto"
)

func TestResolveAgentID(t *testing.T) {
	agents := map[string]*pb.Agent{"AXVZSE": {}, "AXVZSX": {}, "BETAAA": {}}
	for _, tc := range []struct{ prefix, want string }{
		{"AXVZSE", "AXVZSE"}, {"bet", "BETAAA"}, {"AXVZS", ""}, {"unknown", ""}, {"", ""},
	} {
		got, err := resolveAgentID(agents, tc.prefix)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("resolve %q = %q, %v", tc.prefix, got, err)
		}
	}
}

func TestTunnelCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "control.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	previous := serviceAddr
	serviceAddr = "unix://" + path
	t.Cleanup(func() { serviceAddr = previous })

	type call struct {
		procedure string
		msg       proto.Message
	}
	calls := make(chan call, 1)
	intercept := connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if req.Spec().Procedure == serviceconnect.RaidoServiceAgentListProcedure {
				return connect.NewResponse(&pb.AgentListResponse{Agents: map[string]*pb.Agent{"AXVZSE": {}, "ABCDEF": {}}}), nil
			}
			calls <- call{req.Spec().Procedure, req.Any().(proto.Message)}
			return connect.NewResponse(&pb.Empty{}), nil
		}
	})
	_, handler := serviceconnect.NewRaidoServiceHandler(serviceconnect.UnimplementedRaidoServiceHandler{}, connect.WithInterceptors(intercept))
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	srv := &http.Server{Handler: handler, Protocols: protocols}
	defer srv.Close()
	go srv.Serve(listener)

	for _, tc := range []struct {
		args      []string
		procedure string
		want      proto.Message
	}{
		{[]string{"stop", "axv"}, serviceconnect.RaidoServiceTunnelStopProcedure, &pb.AgentRequest{AgentId: "AXVZSE"}},
		{[]string{"start", "axv"}, serviceconnect.RaidoServiceTunnelStartProcedure, &pb.TunnelStartRequest{AgentId: "AXVZSE"}},
		{[]string{"restart", "axv"}, serviceconnect.RaidoServiceTunnelRestartProcedure, &pb.AgentRequest{AgentId: "AXVZSE"}},
		{[]string{"route", "add", "axv", "10.2.0.0/24", "fd00::/64"}, serviceconnect.RaidoServiceTunnelAddRouteProcedure, &pb.TunnelRouteRequest{AgentId: "AXVZSE", Routes: []string{"10.2.0.0/24", "fd00::/64"}}},
		{[]string{"route", "remove", "axv", "10.2.0.0/24"}, serviceconnect.RaidoServiceTunnelRemoveRouteProcedure, &pb.TunnelRouteRequest{AgentId: "AXVZSE", Routes: []string{"10.2.0.0/24"}}},
		{[]string{"remove", "a"}, "", nil},
		{[]string{"remove", "axv"}, serviceconnect.RaidoServiceTunnelRemoveProcedure, &pb.AgentRequest{AgentId: "AXVZSE"}},
	} {
		cmd, args, err := tunnelCmd.Find(tc.args)
		if err != nil {
			t.Fatal(err)
		}
		old := cmd.Context()
		cmd.SetContext(t.Context())
		cmd.SetOut(io.Discard)
		t.Cleanup(func() { cmd.SetContext(old); cmd.SetOut(nil) })
		if err := tunnelCmd.PersistentPreRunE(cmd, args); err != nil {
			t.Fatal(err)
		}
		if err := cmd.ValidateArgs(args); err != nil {
			t.Fatal(err)
		}
		err = cmd.RunE(cmd, args)
		if tc.want == nil {
			if err == nil || len(calls) > 0 {
				t.Fatalf("ambiguous ID %v triggered a command", tc.args)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		select {
		case got := <-calls:
			if got.procedure != tc.procedure || !proto.Equal(got.msg, tc.want) {
				t.Fatalf("%v: got %s %v, want %s %v", tc.args, got.procedure, got.msg, tc.procedure, tc.want)
			}
		default:
			t.Fatalf("no request for %v", tc.args)
		}
	}
}
