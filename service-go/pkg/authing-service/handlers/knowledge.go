package handlers

import (
	"context"

	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
)

func (s *authingServer) ResolveKnowledge(ctx context.Context, in *pb.ResolveKnowledgeRequest) (*auth.KnowledgeGrant, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.ResolveKnowledge(ctx, "resolve_knowledge", in.GetInput())
}
func (s *authingServer) ResolveKnowledgeAgent(ctx context.Context, in *pb.ResolveKnowledgeAgentRequest) (*auth.KnowledgeGrant, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.ResolveKnowledge(ctx, "resolve_knowledge_agent", in.GetInput())
}
func (s *authingServer) DelegateKnowledgeTask(ctx context.Context, in *pb.DelegateKnowledgeTaskRequest) (*auth.KnowledgeGrant, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.ResolveKnowledge(ctx, "delegate_knowledge_task", in.GetInput())
}
func (s *authingServer) ResolveKnowledgeTask(ctx context.Context, in *pb.ResolveKnowledgeTaskRequest) (*auth.KnowledgeGrant, error) {
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	return m.ResolveKnowledge(ctx, "resolve_knowledge_task", in.GetInput())
}
