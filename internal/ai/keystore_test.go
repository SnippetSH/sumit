package ai

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

// useStore swaps in an in-memory credential store for one test; with a
// non-nil err every call to it fails, like a machine that has none.
func useStore(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		keyring.MockInitWithError(err)
	} else {
		keyring.MockInit()
	}
	keyringDown = nil
	t.Cleanup(func() {
		keyring.MockInit()
		keyringDown = nil
	})
}

// useConfigDir points the config file at an empty temp folder.
func useConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, v := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(v, dir)
	}
	p, err := ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSetKeyUsesStore(t *testing.T) {
	useStore(t, nil)
	cfg := &Config{}
	if inFile, err := cfg.SetKey("openai", "sk-test-1"); inFile || err != nil {
		t.Fatalf("SetKey = %v, %v; want the store", inFile, err)
	}
	if cfg.KeysInFile() || cfg.KeyStore != "" {
		t.Errorf("key left in the config: %+v", cfg)
	}
	if got, err := keyring.Get(keyringService, "openai"); err != nil || got != "sk-test-1" {
		t.Errorf("store has %q, %v", got, err)
	}
	// a later run reads it back from the store
	later := &Config{Provider: "openai"}
	if got := later.APIKey(); got != "sk-test-1" {
		t.Errorf("APIKey = %q", got)
	}
	if got := later.SavedKeyProviders(); len(got) != 1 || got[0].ID != "openai" {
		t.Errorf("SavedKeyProviders = %v", got)
	}
}

func TestSetKeyFallsBackToFile(t *testing.T) {
	useStore(t, errors.New("no store here"))
	cfg := &Config{}
	inFile, err := cfg.SetKey("openai", "sk-test-2")
	if !inFile || err == nil {
		t.Fatalf("SetKey = %v, %v; want the file", inFile, err)
	}
	if cfg.Keys["openai"] != "sk-test-2" || cfg.KeyStore != keyStoreFile {
		t.Errorf("config = %+v", cfg)
	}
	if KeyStoreErr() == nil {
		t.Error("KeyStoreErr should say why the store was not used")
	}

	// A later run must read the file without touching the store: make the
	// store work again and hold a different key to prove it.
	useStore(t, nil)
	if err := keyring.Set(keyringService, "openai", "sk-from-store"); err != nil {
		t.Fatal(err)
	}
	later := &Config{Provider: "openai", Keys: map[string]string{"openai": "sk-test-2"}, KeyStore: keyStoreFile}
	if got := later.APIKey(); got != "sk-test-2" {
		t.Errorf("APIKey = %q, want the key from the file", got)
	}
}

func TestSetKeyMovesFileKeysOnceStoreWorks(t *testing.T) {
	useStore(t, nil)
	cfg := &Config{Keys: map[string]string{"claude": "sk-ant-old"}, KeyStore: keyStoreFile}
	if inFile, err := cfg.SetKey("openai", "sk-new"); inFile || err != nil {
		t.Fatalf("SetKey = %v, %v", inFile, err)
	}
	if cfg.KeysInFile() || cfg.KeyStore != "" {
		t.Errorf("keys left in the config: %+v", cfg)
	}
	for id, want := range map[string]string{"claude": "sk-ant-old", "openai": "sk-new"} {
		if got, _ := keyring.Get(keyringService, id); got != want {
			t.Errorf("store[%s] = %q, want %q", id, got, want)
		}
	}
}

func TestAPIKeyEnvOverride(t *testing.T) {
	useStore(t, nil)
	cfg := &Config{Provider: "openai"}
	cfg.SetKey("openai", "sk-saved")
	t.Setenv(EnvAPIKey, " sk-from-env ")
	if got := cfg.APIKey(); got != "sk-from-env" {
		t.Errorf("APIKey = %q, want the env key", got)
	}
	if got := cfg.SavedKey("openai"); got != "sk-saved" {
		t.Errorf("SavedKey = %q, want the saved key", got)
	}
}

func TestDeleteKey(t *testing.T) {
	useStore(t, nil)
	cfg := &Config{Provider: "openai"}
	cfg.SetKey("openai", "sk-gone")
	if err := cfg.DeleteKey("openai"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.DeleteKey("claude"); err != nil {
		t.Errorf("deleting a key that is not there: %v", err)
	}
	if _, err := keyring.Get(keyringService, "openai"); !errors.Is(err, keyring.ErrNotFound) {
		t.Errorf("key still in the store: %v", err)
	}
	if got := (&Config{Provider: "openai"}).APIKey(); got != "" {
		t.Errorf("APIKey after delete = %q", got)
	}

	// keys kept in the file are removed there
	file := &Config{Keys: map[string]string{"openai": "sk-file"}, KeyStore: keyStoreFile}
	if err := file.DeleteKey("openai"); err != nil || file.KeysInFile() {
		t.Errorf("DeleteKey (file) = %v, config %+v", err, file)
	}
}

// writeConfig writes raw JSON as the config file.
func writeConfig(t *testing.T, path, raw string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
}

// readConfig reads the config file back as it is on disk.
func readConfig(t *testing.T, path string) Config {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLoadConfigMovesKeysToStore(t *testing.T) {
	useStore(t, nil)
	path := useConfigDir(t)
	// one key in today's format, one in the oldest single-key format
	writeConfig(t, path, `{"provider":"openai","keys":{"openai":"sk-old","openrouter":""},"api_key":"sk-ant-legacy","effort":"high"}`)

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.APIKey(); got != "sk-old" {
		t.Errorf("APIKey = %q", got)
	}
	onDisk := readConfig(t, path)
	if len(onDisk.Keys) != 0 || onDisk.LegacyAPIKey != "" || onDisk.KeyStore != "" {
		t.Errorf("keys still in the file: %+v", onDisk)
	}
	if onDisk.Provider != "openai" || onDisk.Effort != "high" {
		t.Errorf("other settings changed: %+v", onDisk)
	}
	for id, want := range map[string]string{"openai": "sk-old", "claude": "sk-ant-legacy"} {
		if got, _ := keyring.Get(keyringService, id); got != want {
			t.Errorf("store[%s] = %q, want %q", id, got, want)
		}
	}
	if _, err := keyring.Get(keyringService, "openrouter"); !errors.Is(err, keyring.ErrNotFound) {
		t.Errorf("an empty key was stored: %v", err)
	}
}

func TestLoadConfigKeepsKeysWithoutStore(t *testing.T) {
	useStore(t, errors.New("no store here"))
	path := useConfigDir(t)
	writeConfig(t, path, `{"provider":"openai","keys":{"openai":"sk-old"}}`)

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.APIKey(); got != "sk-old" {
		t.Errorf("APIKey = %q", got)
	}
	onDisk := readConfig(t, path)
	if onDisk.Keys["openai"] != "sk-old" || onDisk.KeyStore != keyStoreFile {
		t.Errorf("file = %+v, want the key kept and key_store=file", onDisk)
	}

	// The next run must not try the store again: it would work now, and
	// would take the key out of the file if it were tried.
	useStore(t, nil)
	if _, err := LoadConfig(); err != nil {
		t.Fatal(err)
	}
	if onDisk := readConfig(t, path); onDisk.Keys["openai"] != "sk-old" {
		t.Errorf("second load moved the key: %+v", onDisk)
	}
	if _, err := keyring.Get(keyringService, "openai"); !errors.Is(err, keyring.ErrNotFound) {
		t.Errorf("second load used the store: %v", err)
	}
}

func TestKeyringCallTimeout(t *testing.T) {
	useStore(t, nil)
	old := keyringTimeout
	keyringTimeout = 20 * time.Millisecond
	t.Cleanup(func() { keyringTimeout = old })

	release := make(chan struct{})
	defer close(release)
	_, err := keyringCall(func() (string, error) {
		<-release // a store that never answers
		return "late", nil
	})
	if !errors.Is(err, errKeyringTimeout) {
		t.Fatalf("err = %v, want a timeout", err)
	}
	// after one timeout the store is not waited on again in this run
	start := time.Now()
	if _, err := keyringGet("openai"); !errors.Is(err, errKeyringTimeout) {
		t.Errorf("next call: %v", err)
	}
	if time.Since(start) > 10*time.Millisecond {
		t.Error("next call waited on the store again")
	}

	// a missing entry is an answer, not a failure of the store
	useStore(t, nil)
	if _, err := keyringGet("openai"); !errors.Is(err, keyring.ErrNotFound) {
		t.Errorf("missing key: %v", err)
	}
	if KeyStoreErr() != nil {
		t.Errorf("a missing key marked the store as down: %v", KeyStoreErr())
	}
}
