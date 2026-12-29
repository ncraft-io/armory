package handlers

import (
	"context"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
)

func (s *authingServer) BeginStepUp(ctx context.Context, in *pb.BeginStepUpRequest) (*auth.StepUpChallenge, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.BeginStepUp(ctx, in.GetInput())
}

func (s *authingServer) VerifyStepUp(ctx context.Context, in *pb.VerifyStepUpRequest) (*auth.StepUpProof, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.VerifyStepUp(ctx, in.GetInput())
}

func (s *authingServer) PreviewAgentAccess(ctx context.Context, in *pb.PreviewAgentAccessRequest) (*auth.AgentDirectory, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.AgentAccess(ctx, in.GetInput(), false)
}

func (s *authingServer) SetAgentAccess(ctx context.Context, in *pb.SetAgentAccessRequest) (*auth.AgentDirectory, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.AgentAccess(ctx, in.GetInput(), true)
}

func (s *authingServer) ListMyAgents(ctx context.Context, in *pb.ListMyAgentsRequest) (*auth.AgentDirectory, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.ListMyAgents(ctx)
}

func (s *authingServer) IssueAgent(ctx context.Context, in *pb.IssueAgentRequest) (*auth.IssuedAgent, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.IssueAgent(ctx, in.GetInput(), false)
}

func (s *authingServer) RotateAgent(ctx context.Context, in *pb.RotateAgentRequest) (*auth.IssuedAgent, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.IssueAgent(ctx, in.GetInput(), true)
}

func (s *authingServer) RevokeAgent(ctx context.Context, in *pb.RevokeAgentRequest) (*core.Null, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return &core.Null{}, m.RevokeAgent(ctx, in.GetInput())
}

func (s *authingServer) RevokeAllCredentials(ctx context.Context, in *pb.RevokeAllCredentialsRequest) (*core.Null, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return &core.Null{}, m.RevokeAllCredentials(ctx)
}

func (s *authingServer) ProbeAgent(ctx context.Context, in *pb.ProbeAgentRequest) (*auth.AgentProbe, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.ProbeAgent(ctx, in.GetInput())
}
