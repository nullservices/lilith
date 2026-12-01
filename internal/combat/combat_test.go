package combat

import "testing"

func TestRegistryLifecycle(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(Command{ID: "berserk", Class: "barbarian", Right: 32, Enabled: true}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := r.Register(Command{ID: "howl", Class: "barbarian", Right: 45, Enabled: true}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := r.Register(Command{ID: "static", Class: "sorceress", Right: 60, Enabled: true}); err != nil {
		t.Fatalf("register: %v", err)
	}

	if _, ok := r.Lookup("berserk"); !ok {
		t.Fatal("lookup failed")
	}
	if _, ok := r.LookupByID(60); !ok {
		t.Fatal("lookup by id failed")
	}
	if len(r.All()) != 3 {
		t.Fatalf("all = %d", len(r.All()))
	}

	missing := r.CheckMissingKeyBindings(map[int]bool{32: true, 45: true})
	if len(missing) != 1 || missing[0] != 60 {
		t.Fatalf("missing = %v", missing)
	}

	l, rr := r.ResolveBuffSkills()
	if len(l) != 0 || len(rr) != 3 {
		t.Fatalf("buff skills = %v %v", l, rr)
	}

	if err := r.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}

	called := false
	if err := r.Run("static", func(c Command) error { called = true; return nil }); err != nil || !called {
		t.Fatal("run failed")
	}
}

func TestRegistryValidation(t *testing.T) {
	r := NewRegistry()
	r.Register(Command{ID: "broken"}) // no skills
	if err := r.Validate(); err == nil {
		t.Fatal("broken command passed validation")
	}
	if err := r.Register(Command{ID: ""}); err == nil {
		t.Fatal("empty id accepted")
	}
}
