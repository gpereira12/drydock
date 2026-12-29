package services

import (
	"drydock/internal/docker"
	"drydock/internal/domain"
	"drydock/internal/updater"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// ExportConfig exports theme, locale, and custom groups into a JSON bundle via the Save dialog.
func (s *DrydockService) ExportConfig(theme, locale string) (string, error) {
	if s.saveFile == nil {
		return "", errors.New("save dialog unavailable")
	}
	target, err := s.saveFile("drydock-config.json")
	if err != nil || target == "" {
		return "", err
	}
	grps, err := s.groups.List()
	if err != nil {
		return "", err
	}
	extIDs, err := s.extensionStore().EnabledIDs()
	if err != nil {
		return "", err
	}
	bundle := domain.ConfigBundle{
		Version:           updater.Version,
		Theme:             theme,
		Locale:            locale,
		Groups:            grps,
		EnabledExtensions: extIDs,
	}
	data, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return "", err
	}
	return target, nil
}

// ImportConfig loads a JSON settings bundle via the Open dialog and persists its groups.
func (s *DrydockService) ImportConfig() (domain.ConfigBundle, error) {
	if s.openFile == nil {
		return domain.ConfigBundle{}, errors.New("open dialog unavailable")
	}
	source, err := s.openFile()
	if err != nil || source == "" {
		return domain.ConfigBundle{}, err
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return domain.ConfigBundle{}, err
	}
	var bundle domain.ConfigBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return domain.ConfigBundle{}, fmt.Errorf("invalid drydock config JSON: %w", err)
	}
	for _, g := range bundle.Groups {
		if _, err := s.groups.Save(g); err != nil {
			return domain.ConfigBundle{}, err
		}
	}
	if bundle.EnabledExtensions != nil {
		if err := s.extensionStore().SetEnabledIDs(bundle.EnabledExtensions); err != nil {
			return domain.ConfigBundle{}, err
		}
	}
	return bundle, nil
}

// ListContexts discovers Docker/Colima/Podman contexts and saved SSH remote hosts.
func (s *DrydockService) ListContexts() []domain.DockerContextInfo {
	active := ""
	if s.dockerEng != nil {
		active = s.dockerEng.Endpoint()
	}
	return docker.ListContexts(active)
}

// SwitchContext switches the active Docker Engine endpoint.
func (s *DrydockService) SwitchContext(host string) error {
	if s.dockerEng == nil {
		return errors.New("docker engine unavailable")
	}
	s.dockerEng.SwitchEndpoint(host)
	return nil
}

// SaveRemoteHost validates and persists an SSH remote host, returning refreshed contexts.
func (s *DrydockService) SaveRemoteHost(name, host, remoteSocket string) ([]domain.DockerContextInfo, error) {
	if _, err := docker.SaveRemoteHost(name, host, remoteSocket); err != nil {
		return nil, err
	}
	return s.ListContexts(), nil
}

// DeleteRemoteHost deletes a saved SSH remote host, returning refreshed contexts.
func (s *DrydockService) DeleteRemoteHost(host string) ([]domain.DockerContextInfo, error) {
	if _, err := docker.DeleteRemoteHost(host); err != nil {
		return nil, err
	}
	return s.ListContexts(), nil
}
