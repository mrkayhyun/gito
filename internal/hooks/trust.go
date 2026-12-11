package hooks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mrkayhyun/gito/internal/config"
)

// TrustEntry records that the user approved the hooks section of one
// repository at a given content hash.
type TrustEntry struct {
	Repo      string `json:"repo"`
	SHA256    string `json:"sha256"`
	TrustedAt string `json:"trusted_at"`
}

type trustFile struct {
	Entries []TrustEntry `json:"entries"`
}

// TrustPath returns the fixed trust store location,
// ~/.config/gito/trusted-hooks.json.
func TrustPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "gito", "trusted-hooks.json"), nil
}

// HooksHash returns the SHA-256 of the hooks section re-serialized with sorted
// keys, so whitespace, key order and other config fields do not matter.
func HooksHash(hooks []config.Hook) (string, error) {
	if hooks == nil {
		hooks = []config.Hook{}
	}
	raw, err := json.Marshal(hooks)
	if err != nil {
		return "", err
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return "", err
	}
	canon, err := json.Marshal(generic) // map keys are emitted sorted
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canon)
	return hex.EncodeToString(sum[:]), nil
}

// NormalizeRepo resolves symlinks and cleans a repository root so the same
// repository always maps to the same trust key.
func NormalizeRepo(repo string) (string, error) {
	abs, err := filepath.Abs(repo)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return filepath.Clean(abs), nil
}

// TrustStore is the on-disk list of approved repository hook hashes.
type TrustStore struct {
	path string
}

// NewTrustStore returns a store backed by path.
func NewTrustStore(path string) *TrustStore { return &TrustStore{path: path} }

func (s *TrustStore) read() (trustFile, error) {
	var tf trustFile
	// #nosec G304 -- path is the fixed trust store location chosen by the caller
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return tf, nil
	}
	if err != nil {
		return tf, err
	}
	if err := json.Unmarshal(data, &tf); err != nil {
		return trustFile{}, fmt.Errorf("trust store %s: %w", s.path, err)
	}
	return tf, nil
}

func (s *TrustStore) write(tf trustFile) error {
	data, err := json.MarshalIndent(tf, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite0600(s.path, append(data, '\n'))
}

// Trust records hash for repo, replacing any earlier entry for that repo.
func (s *TrustStore) Trust(repo, hash string) error {
	key, err := NormalizeRepo(repo)
	if err != nil {
		return err
	}
	tf, err := s.read()
	if err != nil {
		return err
	}
	out := tf.Entries[:0:0]
	for _, e := range tf.Entries {
		if e.Repo != key {
			out = append(out, e)
		}
	}
	out = append(out, TrustEntry{Repo: key, SHA256: hash, TrustedAt: time.Now().UTC().Format(time.RFC3339)})
	return s.write(trustFile{Entries: out})
}

// Untrust removes the entry for repo. Missing entries are not an error.
func (s *TrustStore) Untrust(repo string) error {
	key, err := NormalizeRepo(repo)
	if err != nil {
		return err
	}
	tf, err := s.read()
	if err != nil {
		return err
	}
	out := tf.Entries[:0:0]
	for _, e := range tf.Entries {
		if e.Repo != key {
			out = append(out, e)
		}
	}
	if len(out) == len(tf.Entries) {
		return nil
	}
	return s.write(trustFile{Entries: out})
}

// IsTrusted reports whether repo is approved at exactly hash. Any read error
// counts as not trusted.
func (s *TrustStore) IsTrusted(repo, hash string) bool {
	if hash == "" {
		return false
	}
	key, err := NormalizeRepo(repo)
	if err != nil {
		return false
	}
	tf, err := s.read()
	if err != nil {
		return false
	}
	for _, e := range tf.Entries {
		if e.Repo == key && e.SHA256 == hash {
			return true
		}
	}
	return false
}

// atomicWrite0600 replaces path via a temp file and rename. The temp file is
// private (0600) from creation.
func atomicWrite0600(path string, data []byte) error {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gito-trust-*.tmp") // created 0600
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
