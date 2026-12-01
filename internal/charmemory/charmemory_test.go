package charmemory

import (
	"path/filepath"
	"testing"
)

func TestMemoryLifecycle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sorc.json")

	var m Memory
	if err := m.Load(path); err != nil {
		t.Fatalf("load: %v", err)
	}

	m.Insert(CharmEntry{ID: "a", Slot: "inventory", ItemName: "Grand Charm"})
	m.Add(CharmEntry{ID: "b", Slot: "inventory", ItemName: "Small Charm"})
	if len(m.List()) != 2 {
		t.Fatalf("list = %d", len(m.List()))
	}

	p := m.Propose("p1", []CharmEntry{{ID: "c", Slot: "inventory", ItemName: "Skill Charm"}}, "test")
	if _, ok := m.Select("p1"); !ok {
		t.Fatal("proposal missing")
	}
	if !m.Confirm("p1") {
		t.Fatal("confirm failed")
	}
	if len(m.List()) != 3 {
		t.Fatalf("after confirm = %d", len(m.List()))
	}

	m.Change("a", func(e *CharmEntry) { e.Notes = "updated" })
	for _, e := range m.List() {
		if e.ID == "a" && e.Notes != "updated" {
			t.Fatal("change not applied")
		}
	}

	m.Delete("b")
	if len(m.List()) != 2 {
		t.Fatalf("after delete = %d", len(m.List()))
	}

	if err := m.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	var m2 Memory
	if err := m2.Load(path); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(m2.List()) != 2 {
		t.Fatalf("reloaded list = %d", len(m2.List()))
	}
	_ = p
}

func TestMemoryReject(t *testing.T) {
	var m Memory
	m.Propose("p1", []CharmEntry{{ID: "x"}}, "")
	if !m.Reject("p1") {
		t.Fatal("reject failed")
	}
	if m.Reject("p1") {
		t.Fatal("double reject succeeded")
	}
	if len(m.List()) != 0 {
		t.Fatal("rejected proposal leaked into kept set")
	}
}
