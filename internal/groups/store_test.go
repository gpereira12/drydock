package groups

import (
	"drydock/internal/domain"
	"path/filepath"
	"testing"
)

func TestStoreSaveListDelete(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "groups.json"))

	list, err := store.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("initial List() = (%v, %v), want empty", list, err)
	}

	saved, err := store.Save(domain.ContainerGroup{
		Name:          "Acme",
		MatchPatterns: []string{"acme", "broker"},
	})
	if err != nil || len(saved) != 1 || saved[0].ID != "acme" {
		t.Fatalf("Save() = (%+v, %v)", saved, err)
	}

	updated, err := store.Save(domain.ContainerGroup{
		ID:             "acme",
		Name:           "Acme Core",
		ContainerNames: []string{"docker-user-api-1"},
	})
	if err != nil || len(updated) != 1 || updated[0].Name != "Acme Core" {
		t.Fatalf("Save(update) = (%+v, %v)", updated, err)
	}

	afterDel, err := store.Delete("acme")
	if err != nil || len(afterDel) != 0 {
		t.Fatalf("Delete() = (%+v, %v)", afterDel, err)
	}
}

func TestMatchesContainer(t *testing.T) {
	g := domain.ContainerGroup{
		Name:           "Acme",
		MatchPatterns:  []string{"acme", "broker"},
		ContainerNames: []string{"custom-worker"},
	}

	if !MatchesContainer(g, domain.ContainerSummary{Name: "docker-broker-service-1", Image: "acme/broker:latest"}) {
		t.Fatal("expected pattern match on image/name")
	}
	if !MatchesContainer(g, domain.ContainerSummary{Name: "custom-worker", Image: "alpine"}) {
		t.Fatal("expected exact container name match")
	}
	if MatchesContainer(g, domain.ContainerSummary{Name: "redis-local", Image: "redis:7"}) {
		t.Fatal("did not expect redis-local to match Acme group")
	}
}
