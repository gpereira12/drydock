package extensions

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRegistryDefaultsAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drydock", "extensions.json")
	store := NewStore(path)

	list, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 official extensions, got %d", len(list))
	}
	for _, ext := range list {
		if ext.Enabled {
			t.Fatalf("expected extension %q to be disabled by default", ext.ID)
		}
	}
	if store.IsEnabled(ExtDockwatch) || store.IsEnabled(ExtWorktrees) {
		t.Fatal("expected IsEnabled to be false by default")
	}

	updated, err := store.SetEnabled(ExtDockwatch, true)
	if err != nil {
		t.Fatalf("SetEnabled(dockwatch, true) error = %v", err)
	}
	if !updated[0].Enabled || updated[1].Enabled {
		t.Fatalf("unexpected catalog state after enabling dockwatch: %+v", updated)
	}
	if !store.IsEnabled(ExtDockwatch) || store.IsEnabled(ExtWorktrees) {
		t.Fatal("expected IsEnabled(dockwatch) == true and worktrees == false")
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat(%s) error = %v", path, err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected file permissions 0600, got %o", perm)
	}

	// Reopen from disk to verify persistence.
	reopened := NewStore(path)
	ids, err := reopened.EnabledIDs()
	if err != nil {
		t.Fatalf("EnabledIDs() error = %v", err)
	}
	if !reflect.DeepEqual(ids, []string{ExtDockwatch}) {
		t.Fatalf("EnabledIDs() = %v, want [%s]", ids, ExtDockwatch)
	}
}

func TestRegistrySetEnabledIDsAndErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "extensions.json")
	store := NewStore(path)

	if _, err := store.SetEnabled("unknown-ext", true); err == nil {
		t.Fatal("expected error for unknown extension")
	}
	if store.IsEnabled("unknown-ext") {
		t.Fatal("expected unknown extension to report false")
	}

	if err := store.SetEnabledIDs([]string{ExtWorktrees, "not-real", ExtDockwatch}); err != nil {
		t.Fatalf("SetEnabledIDs() error = %v", err)
	}
	ids, err := store.EnabledIDs()
	if err != nil {
		t.Fatalf("EnabledIDs() error = %v", err)
	}
	want := []string{ExtDockwatch, ExtWorktrees}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("EnabledIDs() = %v, want %v", ids, want)
	}

	if err := store.SetEnabledIDs(nil); err != nil {
		t.Fatalf("SetEnabledIDs(nil) error = %v", err)
	}
	ids, err = store.EnabledIDs()
	if err != nil {
		t.Fatalf("EnabledIDs() after clear error = %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("expected 0 enabled IDs after clear, got %v", ids)
	}
}

func TestRegistryCorruptJSONAndDefaultStore(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	def := NewDefaultStore()
	if def == nil {
		t.Fatal("NewDefaultStore() returned nil")
	}

	badPath := filepath.Join(t.TempDir(), "extensions.json")
	if err := os.WriteFile(badPath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(badPath)
	if _, err := store.List(); err == nil {
		t.Fatal("expected error on corrupt JSON")
	}
	if store.IsEnabled(ExtDockwatch) {
		t.Fatal("expected IsEnabled to return false on corrupt JSON")
	}
}
