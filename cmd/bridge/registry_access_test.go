package main

import (
	m "example.com/tunnelconsole/internal/model"
	"os"
	"path/filepath"
	"testing"
)

// Executed twice in real systemd mount namespaces by the CI integration test.
func TestRegistrySandbox(t *testing.T) {
	dir := os.Getenv("REGISTRY_SANDBOX_FIXTURE")
	if dir == "" { t.Skip("requires isolated systemd fixture") }
	allowed := os.Getenv("REGISTRY_SANDBOX_WRITABLE") == "yes"
	checks, activations := 0, 0
	s := store{filepath.Join(dir, "endpoint/config/credentials.toml"), filepath.Join(dir, "state"),
		func(pair, string) error { checks++; return nil },
		func() error { activations++; return nil }}
	old, err := s.load()
	if err != nil { t.Fatal(err) }
	result := s.commit(req(old, "create", "sandbox-test", ""))
	now, err := s.load()
	if err != nil { t.Fatal(err) }
	if !allowed {
		if result != m.RegistryReadOnly || checks != 0 || activations != 0 || now.fingerprint() != old.fingerprint() {
			t.Fatal("read-only registry must fail before validation, writes or activation", result)
		}
	} else {
		if result != nil || checks != 1 || activations != 1 || now.fingerprint() == old.fingerprint() {
			t.Fatal("atomic registry replacement failed", result)
		}
		if err := s.commit(req(now, "rename", "sandbox-test", "sandbox-renamed")); err != nil {
			t.Fatal("edit failed", err)
		}
		if checks != 2 || activations != 2 { t.Fatal("edit activation count") }
		st, err := os.Stat(s.path)
		if err != nil || st.Mode().Perm() != 0640 { t.Fatal("registry permissions changed") }
	}
	if _, err := os.Lstat(s.file("pending")); !os.IsNotExist(err) { t.Fatal("unexpected journal") }
}
