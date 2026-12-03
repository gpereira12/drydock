package mcp

import (
	"drydock/internal/domain"
	"testing"
)

func TestMCPGroupPolicy_SecurityPrecedence(t *testing.T) {
	prodDB := domain.ContainerSummary{
		ID:    "c-db",
		Name:  "prod-postgres",
		Image: "postgres:16-alpine",
	}
	devAPI := domain.ContainerSummary{
		ID:    "c-api",
		Name:  "dev-api",
		Image: "acme/api:latest",
	}

	grps := []domain.ContainerGroup{
		{ID: "g1", Name: "All", MatchPatterns: []string{"prod", "dev"}, MCPPolicy: PolicyReadWrite},
		{ID: "g2", Name: "Production DBs", MatchPatterns: []string{"postgres"}, MCPPolicy: PolicyDeny},
		{ID: "g3", Name: "Dev ReadOnly", MatchPatterns: []string{"dev-api"}, MCPPolicy: PolicyReadOnly},
	}

	// prodDB matches both "All" (read-write) and "Production DBs" (deny).
	// Precedence MUST be deny > read-only > read-write.
	if err := CheckContainerRead(prodDB, grps); err == nil {
		t.Fatal("SECURITY FAILURE: deny policy did not block read on prod-postgres")
	}
	if err := CheckContainerWrite(prodDB, grps); err == nil {
		t.Fatal("SECURITY FAILURE: deny policy did not block write on prod-postgres")
	}

	// devAPI matches "All" (read-write) and "Dev ReadOnly" (read-only).
	// Read must be allowed, write must be blocked.
	if err := CheckContainerRead(devAPI, grps); err != nil {
		t.Fatalf("expected read allowed on read-only group, got: %v", err)
	}
	if err := CheckContainerWrite(devAPI, grps); err == nil {
		t.Fatal("SECURITY FAILURE: read-only policy did not block write on dev-api")
	}

	// Group-level write checks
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
