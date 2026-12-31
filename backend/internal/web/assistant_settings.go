package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/d-rouge/labcontroller/internal/assistant"
	"github.com/d-rouge/labcontroller/internal/assistant/services"
	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/store"
)

// AssistantOptions is what the installation provides for the assistant. Each user chooses the service and enters a key in the panel.
type AssistantOptions struct {
	// Vault is nil without an encryption key: then nobody can store a key.
	Vault    *assistant.Vault
	Limits   *assistant.Limits
	Services *services.Connector
}

// chosenService is the service of the signed-in user with their key. It is nil when their assistant is off.
type chosenService struct {
	services.Service
	model, key string
	daily      int
}

func (s *api) chosenService(ctx context.Context) (*chosenService, error) {
	settings, err := s.store.AssistantSettings(ctx, currentSession(ctx).AccountID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	service, known := services.Find(settings.Service)
	key, readable := s.openKey(ctx, settings)
	if !known || !readable {
		return nil, nil
	}
	return &chosenService{service, settings.Model, key, settings.DailyQuestions}, nil
}

func (s *api) openKey(ctx context.Context, settings store.AssistantSettings) (string, bool) {
	if s.assistant.Vault == nil {
		return "", false
	}
	key, err := s.assistant.Vault.Open(currentSession(ctx).AccountID, settings.Service, settings.SealedKey)
	return key, err == nil
}

func (s *api) assistantSettings(ctx context.Context) (contract.AssistantSettings, error) {
	view := contract.AssistantSettings{EncryptionReady: s.assistant.Vault != nil}
	for _, service := range services.All() {
		view.Services = append(view.Services, contract.AssistantServiceOption{
			Service: contract.AssistantService(service.ID), Name: service.Name, Models: service.Models,
		})
	}
	settings, err := s.store.AssistantSettings(ctx, currentSession(ctx).AccountID)
	if errors.Is(err, store.ErrNotFound) {
		return view, nil
	}
	if err != nil {
		return view, err
	}
	_, readable := s.openKey(ctx, settings)
	view.Current = &contract.AssistantCurrentService{
		Service: contract.AssistantService(settings.Service), Model: settings.Model, DailyQuestions: settings.DailyQuestions, KeyReadable: readable, UpdatedAt: settings.UpdatedAt.UTC(),
	}
	return view, nil
}

func (s *api) GetAssistantSettings(ctx context.Context, _ contract.GetAssistantSettingsRequestObject) (contract.GetAssistantSettingsResponseObject, error) {
	view, err := s.assistantSettings(ctx)
	if err != nil {
		return nil, s.storeError(ctx, err, "GetAssistantSettings", "", "service_unavailable")
	}
	return contract.GetAssistantSettings200JSONResponse(view), nil
}

func (s *api) SaveAssistantSettings(ctx context.Context, req contract.SaveAssistantSettingsRequestObject) (contract.SaveAssistantSettingsResponseObject, error) {
	const action = "SaveAssistantSettings"
	reject := func(status int, code string) error {
		s.record(ctx, action, "", code)
		return apiError{status, code}
	}
	if req.Body == nil {
		return nil, reject(http.StatusBadRequest, "invalid_request")
	}
	service, known := services.Find(string(req.Body.Service))
	if !known || !service.Accepts(req.Body.Model) || (req.Body.ApiKey != nil && !services.ValidKey(*req.Body.ApiKey)) {
		return nil, reject(http.StatusBadRequest, "invalid_request")
	}
	if s.assistant.Vault == nil {
		return nil, reject(http.StatusServiceUnavailable, "assistant_encryption_missing")
	}
	owner := currentSession(ctx).AccountID
	settings := store.AssistantSettings{Service: service.ID, Model: req.Body.Model, DailyQuestions: req.Body.DailyQuestions}
	if req.Body.ApiKey != nil {
		settings.SealedKey = s.assistant.Vault.Seal(owner, service.ID, *req.Body.ApiKey)
	}
	err := s.store.SaveAssistantSettings(ctx, owner, settings)
	if errors.Is(err, store.ErrNotFound) {
		return nil, reject(http.StatusConflict, "assistant_key_required")
	}
	if err != nil {
		return nil, s.storeError(ctx, err, action, service.ID, "service_unavailable")
	}
	s.record(ctx, action, service.ID, "succeeded")
	view, err := s.assistantSettings(ctx)
	if err != nil {
		return nil, s.storeError(ctx, err, "GetAssistantSettings", "", "service_unavailable")
	}
	return contract.SaveAssistantSettings200JSONResponse(view), nil
}

func (s *api) DeleteAssistantSettings(ctx context.Context, _ contract.DeleteAssistantSettingsRequestObject) (contract.DeleteAssistantSettingsResponseObject, error) {
	if err := s.store.DeleteAssistantSettings(ctx, currentSession(ctx).AccountID); err != nil {
		return nil, s.storeError(ctx, err, "DeleteAssistantSettings", "", "service_unavailable")
	}
	s.record(ctx, "DeleteAssistantSettings", "", "succeeded")
	return contract.DeleteAssistantSettings204Response{}, nil
}
