package mcp

import (
	"drydock/internal/domain"
	"testing"
)

func TestNormalizePolicy(t *testing.T) {
	cases := map[string]string{
		"":           PolicyReadWrite,
		"read-write": PolicyReadWrite,
		" READ-ONLY": PolicyReadOnly,
		"Deny":       PolicyDeny,
		"unknown":    PolicyReadWrite,
	}
	for raw, want := range cases {
		if got := NormalizePolicy(raw); got != want {
			t.Fatalf("NormalizePolicy(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestMCPGroupPolicy_SecurityPrecedence(t *testing.T) {
	prodDB := domain.ContainerSummary{ID: "c-db", Name: "prod-postgres", Image: "postgres:16-alpine"}
	devAPI := domain.ContainerSummary{ID: "c-api", Name: "dev-api", Image: "acme/api:latest"}
	freeApp := domain.ContainerSummary{ID: "c-free", Name: "sandbox", Image: "alpine"}

	grps := []domain.ContainerGroup{
		{ID: "g1", Name: "All", MatchPatterns: []string{"prod", "dev"}, MCPPolicy: PolicyReadWrite},
		{ID: "g2", Name: "Production DBs", MatchPatterns: []string{"postgres"}, MCPPolicy: PolicyDeny},
		{ID: "g3", Name: "Dev ReadOnly", MatchPatterns: []string{"dev-api"}, MCPPolicy: PolicyReadOnly},
		{ID: "g4", Name: "AlsoReadWrite", MatchPatterns: []string{"postgres", "dev-api"}, MCPPolicy: PolicyReadWrite},
	}

	if err := CheckContainerRead(prodDB, grps); err == nil {
		t.Fatal("SECURITY FAILURE: deny policy did not block read on prod-postgres")
	}
	if err := CheckContainerWrite(prodDB, grps); err == nil {
		t.Fatal("SECURITY FAILURE: deny policy did not block write on prod-postgres")
	}

	if err := CheckContainerRead(devAPI, grps); err != nil {
		t.Fatalf("expected read allowed on read-only group, got: %v", err)
	}
	if err := CheckContainerWrite(devAPI, grps); err == nil {
		t.Fatal("SECURITY FAILURE: read-only policy did not block write on dev-api")
	}

	if err := CheckContainerWrite(freeApp, grps); err != nil {
		t.Fatalf("expected unmatched container writable, got: %v", err)
	}

	if err := CheckGroupWrite(grps[1]); err == nil {
		t.Fatal("expected CheckGroupWrite to block deny group")
	}
	if err := CheckGroupWrite(grps[2]); err == nil {
		t.Fatal("expected CheckGroupWrite to block read-only group")
	}
	if err := CheckGroupWrite(grps[0]); err != nil {
		t.Fatalf("expected CheckGroupWrite to allow read-write group, got: %v", err)
	}
}
