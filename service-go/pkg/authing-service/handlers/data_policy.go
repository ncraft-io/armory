package handlers

import (
	"context"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
)

func (s *authingServer) SaveDataPolicy(ctx context.Context, in *pb.SaveDataPolicyRequest) (*auth.DataPolicyState, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	draft := in.GetInput()
	return m.DataPolicy(ctx, "save", &auth.DataPolicyTarget{PolicyId: draft.GetPolicyId(), Revision: draft.GetRevision()}, draft)
}
func (s *authingServer) GetDataPolicy(ctx context.Context, in *pb.GetDataPolicyRequest) (*auth.DataPolicyState, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.DataPolicy(ctx, "get", in.GetInput(), nil)
}
func (s *authingServer) PublishDataPolicy(ctx context.Context, in *pb.PublishDataPolicyRequest) (*auth.DataPolicyState, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.DataPolicy(ctx, "publish", in.GetInput(), nil)
}
func (s *authingServer) DisableDataPolicy(ctx context.Context, in *pb.DisableDataPolicyRequest) (*auth.DataPolicyState, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.DataPolicy(ctx, "disable", in.GetInput(), nil)
}
func (s *authingServer) PreviewDataPolicy(ctx context.Context, in *pb.PreviewDataPolicyRequest) (*auth.DataPreview, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.PreviewDataPolicy(ctx, in.GetInput())
}
