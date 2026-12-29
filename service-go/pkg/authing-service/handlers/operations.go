package handlers

import (
	"context"

	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
)

func (s *authingServer) QueryAudit(ctx context.Context, in *pb.QueryAuditRequest) (*auth.AuditPage, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.Audit(ctx, in.GetInput(), false)
}

func (s *authingServer) ExportAudit(ctx context.Context, in *pb.ExportAuditRequest) (*auth.AuditPage, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.Audit(ctx, in.GetInput(), true)
}

func (s *authingServer) PurgeAudit(ctx context.Context, in *pb.PurgeAuditRequest) (*auth.SecurityResult, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.PurgeAudit(ctx, in.GetInput())
}

func (s *authingServer) BatchRevokeAgents(ctx context.Context, in *pb.BatchRevokeAgentsRequest) (*auth.SecurityResult, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.BatchRevokeAgents(ctx, in.GetInput())
}
