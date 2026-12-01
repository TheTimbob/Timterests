package sections_test

import (
	"errors"
	"testing"

	"timterests/internal/sections"
	"timterests/internal/storage/storagetest"
)

func TestIsPublic(t *testing.T) {
	s := sections.Settings{"articles": sections.Admin, "letters": sections.Public}

	for name, want := range map[string]bool{
		"articles": false,
		"letters":  true,
		"projects": false,
		"home":     true,
	} {
		if got := s.IsPublic(name); got != want {
			t.Errorf("IsPublic(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestFromContextOutsideARequest(t *testing.T) {
	if sections.FromContext(t.Context()).IsPublic("articles") {
		t.Error("expected sections to be hidden outside a request")
	}
}

func TestStoreGet(t *testing.T) {
	t.Run("missing file hides every section", func(t *testing.T) {
		got := sections.NewStore(storagetest.New(t, t.TempDir())).Get(t.Context())
		for _, name := range sections.Names() {
			if got.IsPublic(name) {
				t.Errorf("expected %s to be hidden with no settings file", name)
			}
		}
	})

	t.Run("reads the stored settings", func(t *testing.T) {
		store := storagetest.New(t, t.TempDir())

		err := store.WriteFile(t.Context(), sections.Key, []byte("articles: public\n"))
		if err != nil {
			t.Fatalf("writing settings: %v", err)
		}

		if !sections.NewStore(store).Get(t.Context()).IsPublic("articles") {
			t.Error("expected articles to be public")
		}
	})

	t.Run("unreadable settings hide every section", func(t *testing.T) {
		store := storagetest.New(t, t.TempDir())

		err := store.WriteFile(t.Context(), sections.Key, []byte("not: [valid"))
		if err != nil {
			t.Fatalf("writing settings: %v", err)
		}

		got := sections.NewStore(store).Get(t.Context())
		for _, name := range sections.Names() {
			if got.IsPublic(name) {
				t.Errorf("expected %s to be hidden when the settings can't be read", name)
			}
		}
	})
}

func TestStoreSave(t *testing.T) {
	store := storagetest.New(t, t.TempDir())
	st := sections.NewStore(store)
	st.Get(t.Context())

	err := st.Save(t.Context(), sections.Settings{"articles": sections.Admin, "letters": sections.Public})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	if got := st.Get(t.Context()); got.IsPublic("articles") || !got.IsPublic("letters") {
		t.Errorf("cached %v, want articles hidden and letters public", got)
	}

	if got := sections.NewStore(store).Get(t.Context()); got.IsPublic("articles") || !got.IsPublic("letters") {
		t.Errorf("reloaded %v, want articles hidden and letters public", got)
	}

	for name, bad := range map[string]sections.Settings{
		"unknown visibility": {"articles": "secret"},
		"unknown section":    {"admin": sections.Public},
	} {
		if st.Save(t.Context(), bad) == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestStoreSaveRefusesUnloadedSettings(t *testing.T) {
	store := storagetest.New(t, t.TempDir())

	err := store.WriteFile(t.Context(), sections.Key, []byte("not: [valid"))
	if err != nil {
		t.Fatalf("writing settings: %v", err)
	}

	st := sections.NewStore(store)
	st.Get(t.Context())

	err = st.Save(t.Context(), sections.Settings{"articles": sections.Public})
	if !errors.Is(err, sections.ErrNotLoaded) {
		t.Errorf("Save = %v, want ErrNotLoaded", err)
	}
}
