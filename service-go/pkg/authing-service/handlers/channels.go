package handlers

import (
	"context"

	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
)

func (s *authingServer) SendCode(ctx context.Context, in *pb.SendCodeRequest) (*auth.AuthenticationStep, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.SendCode(ctx, in.GetInput())
}
func (s *authingServer) BeginSecurityFactor(ctx context.Context, in *pb.BeginSecurityFactorRequest) (*auth.AuthenticationStep, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.BeginSecurityFactor(ctx, in.GetInput())
}
func (s *authingServer) IssueRecoveryCodes(ctx context.Context, in *pb.IssueRecoveryCodesRequest) (*auth.RecoveryCodes, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.IssueRecoveryCodes(ctx, in.GetInput())
}
func (s *authingServer) ApproveRecovery(ctx context.Context, in *pb.ApproveRecoveryRequest) (*auth.RecoveryCodes, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.ApproveRecovery(ctx, in.GetInput())
}
