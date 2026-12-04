package ai

import (
	"errors"
	"os"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
)

// API keys are kept in the OS credential store (Windows Credential Manager,
// macOS Keychain, the Secret Service on Linux), not in the config file. Where
// there is no such store (a server, WSL, a container) they stay in the config
// file, and Config.KeyStore records that so later runs don't try the store.

const (
	// keyringService is the name sumit's entries have in the store; the
	// provider ID is the account.
	keyringService = "sumit"

	// keyStoreFile is the Config.KeyStore value for "keys are in the config file".
	keyStoreFile = "file"

	// EnvAPIKey, when set, is used as the active provider's key instead of the
	// saved one (for CI and containers).
	EnvAPIKey = "SUMIT_API_KEY"
)

// keyringTimeout bounds one call to the store. A locked keychain asks the
// user to unlock it, so this leaves time to answer.
var keyringTimeout = 30 * time.Second

var errKeyringTimeout = errors.New("it did not answer in time")

// keyringDown is why the store stopped being used in this run: after one
// failure or timeout sumit does not wait on it again.
var keyringDown error

// KeyStoreErr reports why the OS credential store could not be used in this
// run, or nil if it worked (or was not needed).
func KeyStoreErr() error { return keyringDown }

// keyringCall runs one store operation with a timeout. A missing entry
// (keyring.ErrNotFound) is an answer, not a failure of the store.
func keyringCall[T any](f func() (T, error)) (T, error) {
	var zero T
	if keyringDown != nil {
		return zero, keyringDown
	}
	type result struct {
		v   T
		err error
	}
	ch := make(chan result, 1)
	go func() {
		v, err := f()
		ch <- result{v, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil && !errors.Is(r.err, keyring.ErrNotFound) {
			keyringDown = r.err
		}
		return r.v, r.err
	case <-time.After(keyringTimeout):
		keyringDown = errKeyringTimeout
		return zero, errKeyringTimeout
	}
}

func keyringGet(id string) (string, error) {
	return keyringCall(func() (string, error) { return keyring.Get(keyringService, id) })
}

func keyringSet(id, key string) error {
	_, err := keyringCall(func() (struct{}, error) { return struct{}{}, keyring.Set(keyringService, id, key) })
	return err
}

func keyringDelete(id string) error {
	_, err := keyringCall(func() (struct{}, error) { return struct{}{}, keyring.Delete(keyringService, id) })
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// APIKey is the key to use for the active provider: SUMIT_API_KEY when set,
// otherwise the saved one ("" when none).
func (c *Config) APIKey() string {
	if k := strings.TrimSpace(os.Getenv(EnvAPIKey)); k != "" {
		return k
	}
	return c.SavedKey(c.ActiveProvider().ID)
}

// SavedKey returns the key saved for a provider, or "" when there is none.
func (c *Config) SavedKey(id string) string {
	if k, ok := c.keyCache[id]; ok {
		return k
	}
	k := c.Keys[id]
	if k == "" && c.KeyStore != keyStoreFile {
		k, _ = keyringGet(id)
	}
	c.cacheKey(id, k)
	return k
}

// SavedKeyProviders lists the providers that have a saved key.
func (c *Config) SavedKeyProviders() []*Provider {
	var out []*Provider
	for i := range Providers {
		if p := &Providers[i]; !p.IsCLI() && c.SavedKey(p.ID) != "" {
			out = append(out, p)
		}
	}
	return out
}

// KeysInFile reports whether the keys are kept in the config file, which is
// the case only where the OS credential store cannot be used.
func (c *Config) KeysInFile() bool { return len(c.Keys) > 0 }

// SetKey saves a provider's key in the OS credential store. If the store
// cannot be used, the key is kept in the config file instead: inFile is then
// true and storeErr says why. The caller saves the config either way.
func (c *Config) SetKey(id, key string) (inFile bool, storeErr error) {
	if c.Keys == nil {
		c.Keys = map[string]string{}
	}
	c.Keys[id] = key
	c.cacheKey(id, key)
	if err := c.moveKeysToStore(); err != nil {
		return true, err
	}
	return false, nil
}

// DeleteKey removes a provider's saved key from the OS credential store and
// the config file. The caller saves the config.
func (c *Config) DeleteKey(id string) error {
	delete(c.Keys, id)
	c.cacheKey(id, "")
	if c.KeyStore == keyStoreFile {
		return nil
	}
	return keyringDelete(id)
}

// moveKeysToStore moves every key in c.Keys into the OS credential store.
// The keys leave c.Keys only once all of them are stored; if the store fails,
// they all stay and KeyStore says they live in the config file.
func (c *Config) moveKeysToStore() error {
	for id, key := range c.Keys {
		if err := keyringSet(id, key); err != nil {
			c.KeyStore = keyStoreFile
			return err
		}
	}
	clear(c.Keys)
	c.KeyStore = ""
	return nil
}

func (c *Config) cacheKey(id, key string) {
	if c.keyCache == nil {
		c.keyCache = map[string]string{}
	}
	c.keyCache[id] = key
}
