package service

import (
	"context"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/repository"
)

type auditService struct {
	auditRepo repository.AuditRepository
}

// NewAuditService constructs an AuditService.
func NewAuditService(auditRepo repository.AuditRepository) AuditService {
	return &auditService{auditRepo: auditRepo}
}

// Record persists an audit event without interrupting the primary request flow on storage failure.
func (s *auditService) Record(ctx context.Context, entry *domain.AuditLog) {
	if s.auditRepo == nil || entry == nil {
		return
	}
	if err := s.auditRepo.Record(ctx, entry); err != nil {
		logger.Error("Audit log persistence failed", "AUDIT_RECORD_ERROR", map[string]interface{}{
			"accion":  entry.Accion,
			"entidad": entry.Entidad,
			"error":   err.Error(),
		})
	}
}

func (s *auditService) ListLogs(ctx context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, error) {
	return s.auditRepo.List(ctx, filter)
}
