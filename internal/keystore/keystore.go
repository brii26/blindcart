package keystore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/brii26/blindcart/internal/wire"
)

const (
	FileAccount = "account.json"
	FileParams  = "params.bin"
	FileSecret  = "secret.key"
	FilePublic  = "public.key"
	FileRelin   = "relin.key"
	FileCatalog = "catalog.json"

	defaultLattigoVersion = "v6.2.0"
	lattigoModulePath     = "github.com/tuneinsight/lattigo/v6"
)

var (
	ErrInvalidUserID      = errors.New("keystore: invalid user ID")
	ErrAccountExists      = errors.New("keystore: account already exists")
	ErrAccountNotFound    = errors.New("keystore: account not found")
	ErrInvalidKind        = errors.New("keystore: invalid key artifact kind")
	ErrIncompleteImport   = errors.New("keystore: incomplete import artifacts")
	ErrInvalidKeyMaterial = errors.New("keystore: invalid key material")
)

type Account struct {
	UserID         string `json:"user_id"`
	Profile        string `json:"profile"`
	ServerURL      string `json:"server_url"`
	Activated      bool   `json:"activated"`
	FormatVersion  int    `json:"format_version"`
	LattigoVersion string `json:"lattigo_version"`
}

type KeyMaterial struct {
	Params    []byte
	SecretKey []byte
	PublicKey []byte
	RelinKey  []byte
}

// Validator checks that imported artifacts load cleanly and pk/sk form a valid pair.
type Validator interface {
	ValidateImport(mat KeyMaterial) (profile string, err error)
}

type ImportOptions struct {
	Overwrite bool
	ServerURL string
}

// DefaultDir returns BLINDCART_KEYS_DIR if set, otherwise ~/.blindcart/keys.
func DefaultDir() (string, error) {
	if dir := os.Getenv("BLINDCART_KEYS_DIR"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("keystore: resolve home directory: %w", err)
	}
	return filepath.Join(home, ".blindcart", "keys"), nil
}

// LattigoVersion reports the pinned Lattigo version from build info.
func LattigoVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return defaultLattigoVersion
	}
	for _, dep := range info.Deps {
		if dep.Path == lattigoModulePath && dep.Version != "" {
			return dep.Version
		}
	}
	return defaultLattigoVersion
}

// KindFilename maps an export artifact kind to its canonical filename.
func KindFilename(kind string) (string, error) {
	switch kind {
	case "params":
		return FileParams, nil
	case "secret":
		return FileSecret, nil
	case "public":
		return FilePublic, nil
	case "relin":
		return FileRelin, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidKind, kind)
	}
}

// AccountDir validates userID and returns the directory path for that account.
func AccountDir(root, userID string) (string, error) {
	if !wire.ValidUserID(userID) {
		return "", fmt.Errorf("%w: %q", ErrInvalidUserID, userID)
	}
	r, err := resolveRoot(root)
	if err != nil {
		return "", err
	}
	return filepath.Join(r, userID), nil
}

// Create stores a newly generated account and its key artifacts atomically.
func Create(root, userID, profile, serverURL string, mat KeyMaterial) (*Account, error) {
	r, err := resolveRoot(root)
	if err != nil {
		return nil, err
	}
	targetDir, err := AccountDir(r, userID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(profile) == "" {
		return nil, fmt.Errorf("%w: empty profile", ErrInvalidKeyMaterial)
	}
	if err := validateNonEmptyMaterial(mat); err != nil {
		return nil, err
	}
	if _, err := os.Stat(targetDir); err == nil {
		return nil, fmt.Errorf("%w: %s", ErrAccountExists, userID)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("keystore: stat account: %w", err)
	}

	acc := Account{
		UserID:         userID,
		Profile:        profile,
		ServerURL:      serverURL,
		Activated:      false,
		FormatVersion:  wire.FormatVersion,
		LattigoVersion: LattigoVersion(),
	}
	if err := writeAccountDirAtomic(r, targetDir, acc, mat, false); err != nil {
		return nil, err
	}
	return &acc, nil
}

// Load reads an existing account's metadata and binary key artifacts.
func Load(root, userID string) (*Account, *KeyMaterial, error) {
	dir, err := AccountDir(root, userID)
	if err != nil {
		return nil, nil, err
	}
	acc, err := readAccountFile(dir, userID)
	if err != nil {
		return nil, nil, err
	}
	mat := KeyMaterial{}
	for _, item := range []struct {
		name string
		dst  *[]byte
	}{
		{FileParams, &mat.Params},
		{FileSecret, &mat.SecretKey},
		{FilePublic, &mat.PublicKey},
		{FileRelin, &mat.RelinKey},
	} {
		data, err := os.ReadFile(filepath.Join(dir, item.name))
		if err != nil {
			return nil, nil, fmt.Errorf("%w: read %s: %w", ErrInvalidKeyMaterial, item.name, err)
		}
		if len(data) == 0 {
			return nil, nil, fmt.Errorf("%w: %s is empty", ErrInvalidKeyMaterial, item.name)
		}
		*item.dst = data
	}
	return &acc, &mat, nil
}

// List returns all valid accounts under root sorted by UserID.
func List(root string) ([]Account, error) {
	r, err := resolveRoot(root)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(r)
	if errors.Is(err, fs.ErrNotExist) {
		return []Account{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("keystore: list root: %w", err)
	}
	accounts := []Account{}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if !wire.ValidUserID(entry.Name()) {
			continue
		}
		acc, err := readAccountFile(filepath.Join(r, entry.Name()), entry.Name())
		if errors.Is(err, ErrAccountNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, acc)
	}
	slices.SortFunc(accounts, func(a, b Account) int {
		return strings.Compare(a.UserID, b.UserID)
	})
	return accounts, nil
}

// ExportFile reads a single key artifact for download without exposing other files.
func ExportFile(root, userID, kind string) ([]byte, string, error) {
	filename, err := KindFilename(kind)
	if err != nil {
		return nil, "", err
	}
	dir, err := AccountDir(root, userID)
	if err != nil {
		return nil, "", err
	}
	if _, err := readAccountFile(dir, userID); err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(filepath.Join(dir, filename))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, "", fmt.Errorf("%w: missing %s", ErrInvalidKeyMaterial, filename)
		}
		return nil, "", fmt.Errorf("keystore: read %s: %w", filename, err)
	}
	return data, filename, nil
}

// Import validates and stores an imported 4-file keyset atomically.
func Import(root, userID string, files map[string][]byte, validator Validator, opts ImportOptions) (*Account, error) {
	r, err := resolveRoot(root)
	if err != nil {
		return nil, err
	}
	targetDir, err := AccountDir(r, userID)
	if err != nil {
		return nil, err
	}
	exists := false
	if _, err := os.Stat(targetDir); err == nil {
		exists = true
		if !opts.Overwrite {
			return nil, fmt.Errorf("%w: %s", ErrAccountExists, userID)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("keystore: stat account: %w", err)
	}

	mat, err := extractImportMaterial(files)
	if err != nil {
		return nil, err
	}
	if validator == nil {
		return nil, fmt.Errorf("%w: validator is nil", ErrInvalidKeyMaterial)
	}
	profile, err := validator.ValidateImport(mat)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidKeyMaterial, err)
	}
	if strings.TrimSpace(profile) == "" {
		return nil, fmt.Errorf("%w: validator returned empty profile", ErrInvalidKeyMaterial)
	}

	acc := Account{
		UserID:         userID,
		Profile:        profile,
		ServerURL:      opts.ServerURL,
		Activated:      false,
		FormatVersion:  wire.FormatVersion,
		LattigoVersion: LattigoVersion(),
	}
	if err := writeAccountDirAtomic(r, targetDir, acc, mat, exists && opts.Overwrite); err != nil {
		return nil, err
	}
	return &acc, nil
}

// MarkActivated sets Activated=true on an existing account atomically.
func MarkActivated(root, userID, serverURL string) error {
	dir, err := AccountDir(root, userID)
	if err != nil {
		return err
	}
	acc, err := readAccountFile(dir, userID)
	if err != nil {
		return err
	}
	acc.Activated = true
	if serverURL != "" {
		acc.ServerURL = serverURL
	}
	data, err := marshalJSON(acc)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, FileAccount), data, 0o644)
}

// SaveCatalog caches the public catalog inside the account directory.
func SaveCatalog(root, userID string, cat wire.CatalogResponse) error {
	dir, err := AccountDir(root, userID)
	if err != nil {
		return err
	}
	if _, err := readAccountFile(dir, userID); err != nil {
		return err
	}
	data, err := marshalJSON(cat)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, FileCatalog), data, 0o644)
}

// LoadCatalog reads the cached catalog from the account directory.
func LoadCatalog(root, userID string) (wire.CatalogResponse, error) {
	dir, err := AccountDir(root, userID)
	if err != nil {
		return wire.CatalogResponse{}, err
	}
	if _, err := readAccountFile(dir, userID); err != nil {
		return wire.CatalogResponse{}, err
	}
	data, err := os.ReadFile(filepath.Join(dir, FileCatalog))
	if err != nil {
		return wire.CatalogResponse{}, fmt.Errorf("keystore: read %s: %w", FileCatalog, err)
	}
	var cat wire.CatalogResponse
	if err := json.Unmarshal(data, &cat); err != nil {
		return wire.CatalogResponse{}, fmt.Errorf("keystore: decode %s: %w", FileCatalog, err)
	}
	return cat, nil
}

func resolveRoot(root string) (string, error) {
	if root != "" {
		return root, nil
	}
	return DefaultDir()
}

func validateNonEmptyMaterial(mat KeyMaterial) error {
	for _, item := range []struct {
		name string
		data []byte
	}{
		{FileParams, mat.Params},
		{FileSecret, mat.SecretKey},
		{FilePublic, mat.PublicKey},
		{FileRelin, mat.RelinKey},
	} {
		if len(item.data) == 0 {
			return fmt.Errorf("%w: %s is empty", ErrInvalidKeyMaterial, item.name)
		}
	}
	return nil
}

func extractImportMaterial(files map[string][]byte) (KeyMaterial, error) {
	lookup := func(filename, kind string) ([]byte, error) {
		if data, ok := files[filename]; ok {
			if len(data) == 0 {
				return nil, fmt.Errorf("%w: %s is empty", ErrIncompleteImport, filename)
			}
			return data, nil
		}
		if data, ok := files[kind]; ok {
			if len(data) == 0 {
				return nil, fmt.Errorf("%w: %s is empty", ErrIncompleteImport, filename)
			}
			return data, nil
		}
		return nil, fmt.Errorf("%w: missing %s", ErrIncompleteImport, filename)
	}
	var mat KeyMaterial
	var err error
	if mat.Params, err = lookup(FileParams, "params"); err != nil {
		return KeyMaterial{}, err
	}
	if mat.SecretKey, err = lookup(FileSecret, "secret"); err != nil {
		return KeyMaterial{}, err
	}
	if mat.PublicKey, err = lookup(FilePublic, "public"); err != nil {
		return KeyMaterial{}, err
	}
	if mat.RelinKey, err = lookup(FileRelin, "relin"); err != nil {
		return KeyMaterial{}, err
	}
	return mat, nil
}

func readAccountFile(dir, expectedUserID string) (Account, error) {
	data, err := os.ReadFile(filepath.Join(dir, FileAccount))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Account{}, fmt.Errorf("%w: %s", ErrAccountNotFound, expectedUserID)
		}
		return Account{}, fmt.Errorf("keystore: read %s: %w", FileAccount, err)
	}
	var acc Account
	if err := json.Unmarshal(data, &acc); err != nil {
		return Account{}, fmt.Errorf("keystore: decode %s: %w", FileAccount, err)
	}
	if acc.UserID != expectedUserID {
		return Account{}, fmt.Errorf("keystore: account.json user_id %q does not match directory %q", acc.UserID, expectedUserID)
	}
	if acc.FormatVersion != wire.FormatVersion {
		return Account{}, fmt.Errorf("keystore: unsupported format_version %d", acc.FormatVersion)
	}
	return acc, nil
}

func writeAccountDirAtomic(root, targetDir string, acc Account, mat KeyMaterial, overwrite bool) error {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("keystore: mkdir root: %w", err)
	}
	stageDir, err := os.MkdirTemp(root, ".stage-*")
	if err != nil {
		return fmt.Errorf("keystore: create stage dir: %w", err)
	}
	cleanStage := true
	defer func() {
		if cleanStage {
			_ = os.RemoveAll(stageDir)
		}
	}()
	if err := os.Chmod(stageDir, 0o700); err != nil {
		return fmt.Errorf("keystore: chmod stage dir: %w", err)
	}

	accBytes, err := marshalJSON(acc)
	if err != nil {
		return err
	}
	artifacts := []struct {
		name string
		data []byte
		perm fs.FileMode
	}{
		{FileAccount, accBytes, 0o644},
		{FileParams, mat.Params, 0o644},
		{FileSecret, mat.SecretKey, 0o600},
		{FilePublic, mat.PublicKey, 0o644},
		{FileRelin, mat.RelinKey, 0o644},
	}
	for _, a := range artifacts {
		if err := writeFileAtomic(filepath.Join(stageDir, a.name), a.data, a.perm); err != nil {
			return err
		}
	}

	if overwrite {
		backupParent, err := os.MkdirTemp(root, ".backup-*")
		if err != nil {
			return fmt.Errorf("keystore: create backup dir: %w", err)
		}
		backupTarget := filepath.Join(backupParent, "old")
		if err := os.Rename(targetDir, backupTarget); err != nil {
			_ = os.RemoveAll(backupParent)
			return fmt.Errorf("keystore: backup existing account: %w", err)
		}
		if err := os.Rename(stageDir, targetDir); err != nil {
			_ = os.Rename(backupTarget, targetDir)
			_ = os.RemoveAll(backupParent)
			return fmt.Errorf("keystore: replace account dir: %w", err)
		}
		cleanStage = false
		_ = os.RemoveAll(backupParent)
		return nil
	}

	if err := os.Rename(stageDir, targetDir); err != nil {
		return fmt.Errorf("keystore: commit account dir: %w", err)
	}
	cleanStage = false
	return nil
}

func writeFileAtomic(path string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("keystore: temp file %s: %w", filepath.Base(path), err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("keystore: chmod %s: %w", filepath.Base(path), err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("keystore: write %s: %w", filepath.Base(path), err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("keystore: sync %s: %w", filepath.Base(path), err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("keystore: close %s: %w", filepath.Base(path), err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("keystore: rename %s: %w", filepath.Base(path), err)
	}
	cleanup = false
	return nil
}

func marshalJSON(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("keystore: encode json: %w", err)
	}
	return append(data, '\n'), nil
}
