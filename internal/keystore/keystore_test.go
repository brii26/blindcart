package keystore

import (
	"bytes"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/brii26/blindcart/internal/wire"
)

type fakeValidator struct{}

func (fakeValidator) ValidateImport(mat KeyMaterial) (string, error) {
	profile := string(mat.Params)
	if profile != "P1" && profile != "P2" {
		return "", fmt.Errorf("unknown profile %q", profile)
	}
	skStr := string(mat.SecretKey)
	pkStr := string(mat.PublicKey)
	rlkStr := string(mat.RelinKey)
	if !strings.HasPrefix(skStr, profile+":secret:") ||
		!strings.HasPrefix(pkStr, profile+":public:") ||
		!strings.HasPrefix(rlkStr, profile+":relin:") {
		return "", errors.New("key prefix or profile mismatch")
	}
	skTag := strings.TrimPrefix(skStr, profile+":secret:")
	pkTag := strings.TrimPrefix(pkStr, profile+":public:")
	rlkTag := strings.TrimPrefix(rlkStr, profile+":relin:")
	if skTag == "" || skTag != pkTag || skTag != rlkTag {
		return "", errors.New("keypair consistency check failed")
	}
	return profile, nil
}

func sampleMaterial(profile, tag string) KeyMaterial {
	return KeyMaterial{
		Params:    []byte(profile),
		SecretKey: []byte(profile + ":secret:" + tag),
		PublicKey: []byte(profile + ":public:" + tag),
		RelinKey:  []byte(profile + ":relin:" + tag),
	}
}

func TestCreateAndLoad(t *testing.T) {
	root := t.TempDir()
	mat := sampleMaterial("P1", "alice1")

	created, err := Create(root, "alice", "P1", "http://127.0.0.1:8080", mat)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.UserID != "alice" || created.Profile != "P1" || created.Activated || created.FormatVersion != wire.FormatVersion {
		t.Fatalf("unexpected account metadata: %+v", created)
	}

	acc, loaded, err := Load(root, "alice")
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if *acc != *created {
		t.Fatalf("loaded account = %+v, want %+v", *acc, *created)
	}
	if !bytes.Equal(loaded.Params, mat.Params) ||
		!bytes.Equal(loaded.SecretKey, mat.SecretKey) ||
		!bytes.Equal(loaded.PublicKey, mat.PublicKey) ||
		!bytes.Equal(loaded.RelinKey, mat.RelinKey) {
		t.Fatalf("loaded material mismatch: %+v vs %+v", loaded, mat)
	}

	if _, err := Create(root, "alice", "P1", "http://127.0.0.1:8080", mat); !errors.Is(err, ErrAccountExists) {
		t.Fatalf("duplicate Create error = %v, want ErrAccountExists", err)
	}

	for _, badID := range []string{"", "ab", "Alice", "../escape", "user-name"} {
		if _, err := Create(root, badID, "P1", "", mat); !errors.Is(err, ErrInvalidUserID) {
			t.Fatalf("Create(%q) error = %v, want ErrInvalidUserID", badID, err)
		}
	}
}

func TestExportAndImportRoundtrip(t *testing.T) {
	root := t.TempDir()
	mat := sampleMaterial("P2", "bob1")
	if _, err := Create(root, "bob", "P2", "http://127.0.0.1:8080", mat); err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	exported := map[string][]byte{}
	wantNames := map[string]string{
		"params": FileParams,
		"secret": FileSecret,
		"public": FilePublic,
		"relin":  FileRelin,
	}
	for kind, wantName := range wantNames {
		data, filename, err := ExportFile(root, "bob", kind)
		if err != nil {
			t.Fatalf("ExportFile(%s) failed: %v", kind, err)
		}
		if filename != wantName {
			t.Fatalf("ExportFile(%s) filename = %q, want %q", kind, filename, wantName)
		}
		exported[filename] = data
	}

	if _, _, err := ExportFile(root, "bob", "unknown"); !errors.Is(err, ErrInvalidKind) {
		t.Fatalf("ExportFile(unknown) error = %v, want ErrInvalidKind", err)
	}

	if err := os.RemoveAll(filepath.Join(root, "bob")); err != nil {
		t.Fatalf("RemoveAll failed: %v", err)
	}

	imported, err := Import(root, "bob", exported, fakeValidator{}, ImportOptions{ServerURL: "http://127.0.0.1:8080"})
	if err != nil {
		t.Fatalf("Import failed: %v", err)
	}
	if imported.Profile != "P2" || imported.UserID != "bob" {
		t.Fatalf("unexpected imported account: %+v", imported)
	}

	_, reloaded, err := Load(root, "bob")
	if err != nil {
		t.Fatalf("Load after Import failed: %v", err)
	}
	if !bytes.Equal(reloaded.Params, mat.Params) ||
		!bytes.Equal(reloaded.SecretKey, mat.SecretKey) ||
		!bytes.Equal(reloaded.PublicKey, mat.PublicKey) ||
		!bytes.Equal(reloaded.RelinKey, mat.RelinKey) {
		t.Fatalf("reloaded key material mismatch after import")
	}
}

func TestImportRejectsMismatchedSK(t *testing.T) {
	root := t.TempDir()
	files := map[string][]byte{
		FileParams: []byte("P1"),
		FileSecret: []byte("P1:secret:other_user"),
		FilePublic: []byte("P1:public:alice1"),
		FileRelin:  []byte("P1:relin:alice1"),
	}
	if _, err := Import(root, "alice", files, fakeValidator{}, ImportOptions{}); !errors.Is(err, ErrInvalidKeyMaterial) {
		t.Fatalf("Import with mismatched sk error = %v, want ErrInvalidKeyMaterial", err)
	}
	assertNoAccountOrTempDirs(t, root, "alice")
}

func TestImportRejectsMissingOrCorruptFiles(t *testing.T) {
	root := t.TempDir()

	// Missing relin.key.
	missing := map[string][]byte{
		FileParams: []byte("P1"),
		FileSecret: []byte("P1:secret:a"),
		FilePublic: []byte("P1:public:a"),
	}
	if _, err := Import(root, "alice", missing, fakeValidator{}, ImportOptions{}); !errors.Is(err, ErrIncompleteImport) {
		t.Fatalf("Import missing file error = %v, want ErrIncompleteImport", err)
	}
	assertNoAccountOrTempDirs(t, root, "alice")

	// Empty file.
	empty := map[string][]byte{
		FileParams: []byte("P1"),
		FileSecret: []byte{},
		FilePublic: []byte("P1:public:a"),
		FileRelin:  []byte("P1:relin:a"),
	}
	if _, err := Import(root, "alice", empty, fakeValidator{}, ImportOptions{}); !errors.Is(err, ErrIncompleteImport) {
		t.Fatalf("Import empty file error = %v, want ErrIncompleteImport", err)
	}
	assertNoAccountOrTempDirs(t, root, "alice")

	// Corrupt params.
	corrupt := map[string][]byte{
		FileParams: []byte("BAD_PARAMS"),
		FileSecret: []byte("P1:secret:a"),
		FilePublic: []byte("P1:public:a"),
		FileRelin:  []byte("P1:relin:a"),
	}
	if _, err := Import(root, "alice", corrupt, fakeValidator{}, ImportOptions{}); !errors.Is(err, ErrInvalidKeyMaterial) {
		t.Fatalf("Import corrupt params error = %v, want ErrInvalidKeyMaterial", err)
	}
	assertNoAccountOrTempDirs(t, root, "alice")
}

func TestImportOverwritePolicy(t *testing.T) {
	root := t.TempDir()
	orig := sampleMaterial("P1", "orig")
	if _, err := Create(root, "alice", "P1", "http://127.0.0.1:8080", orig); err != nil {
		t.Fatal(err)
	}

	next := sampleMaterial("P2", "next")
	nextFiles := map[string][]byte{
		"params": next.Params,
		"secret": next.SecretKey,
		"public": next.PublicKey,
		"relin":  next.RelinKey,
	}

	if _, err := Import(root, "alice", nextFiles, fakeValidator{}, ImportOptions{Overwrite: false}); !errors.Is(err, ErrAccountExists) {
		t.Fatalf("Import without overwrite error = %v, want ErrAccountExists", err)
	}

	// Failed validation even with Overwrite=true must preserve original files.
	badFiles := map[string][]byte{
		"params": []byte("P2"),
		"secret": []byte("P2:secret:wrong"),
		"public": next.PublicKey,
		"relin":  next.RelinKey,
	}
	if _, err := Import(root, "alice", badFiles, fakeValidator{}, ImportOptions{Overwrite: true}); !errors.Is(err, ErrInvalidKeyMaterial) {
		t.Fatalf("bad overwrite error = %v, want ErrInvalidKeyMaterial", err)
	}
	_, loadedOrig, err := Load(root, "alice")
	if err != nil || !bytes.Equal(loadedOrig.SecretKey, orig.SecretKey) {
		t.Fatalf("original account corrupted after failed overwrite: err=%v", err)
	}

	if _, err := Import(root, "alice", nextFiles, fakeValidator{}, ImportOptions{Overwrite: true, ServerURL: "http://127.0.0.1:9090"}); err != nil {
		t.Fatalf("Import with overwrite failed: %v", err)
	}
	acc, loadedNext, err := Load(root, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if acc.Profile != "P2" || acc.ServerURL != "http://127.0.0.1:9090" || !bytes.Equal(loadedNext.SecretKey, next.SecretKey) {
		t.Fatalf("unexpected account after overwrite: %+v", acc)
	}
}

func TestMarkActivatedAndList(t *testing.T) {
	root := filepath.Join(t.TempDir(), "nested-keys")
	emptyList, err := List(root)
	if err != nil {
		t.Fatalf("List missing root failed: %v", err)
	}
	if len(emptyList) != 0 {
		t.Fatalf("List missing root = %d, want 0", len(emptyList))
	}

	if _, err := Create(root, "charlie", "P1", "", sampleMaterial("P1", "c")); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(root, "alice", "P2", "", sampleMaterial("P2", "a")); err != nil {
		t.Fatal(err)
	}
	if err := MarkActivated(root, "alice", "http://127.0.0.1:8080"); err != nil {
		t.Fatalf("MarkActivated failed: %v", err)
	}

	list, err := List(root)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != 2 || list[0].UserID != "alice" || list[1].UserID != "charlie" {
		t.Fatalf("unexpected sorted list: %+v", list)
	}
	if !list[0].Activated || list[0].ServerURL != "http://127.0.0.1:8080" || list[1].Activated {
		t.Fatalf("unexpected activation flags: %+v", list)
	}
}

func TestCatalogPersistence(t *testing.T) {
	root := t.TempDir()
	if _, err := Create(root, "alice", "P1", "", sampleMaterial("P1", "a")); err != nil {
		t.Fatal(err)
	}
	cat := wire.CatalogResponse{
		Products:  []wire.Product{{ID: 1, Code: "P001", Name: "Kopi", Price: 12500}},
		Discounts: []wire.Discount{{ID: 0, Code: "", Name: "Tanpa diskon", Percent: 0, Fixed: 0}},
	}
	if err := SaveCatalog(root, "alice", cat); err != nil {
		t.Fatalf("SaveCatalog failed: %v", err)
	}
	loaded, err := LoadCatalog(root, "alice")
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	if len(loaded.Products) != 1 || loaded.Products[0].Code != "P001" || len(loaded.Discounts) != 1 {
		t.Fatalf("unexpected catalog: %+v", loaded)
	}
}

func TestSecretKeyPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits are not enforced on Windows")
	}
	root := t.TempDir()
	mat := sampleMaterial("P1", "perm")
	if _, err := Create(root, "alice", "P1", "", mat); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(root, "alice", FileSecret))
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("Create secret.key mode = %o, want 0600", mode)
	}

	files := map[string][]byte{
		FileParams: mat.Params,
		FileSecret: mat.SecretKey,
		FilePublic: mat.PublicKey,
		FileRelin:  mat.RelinKey,
	}
	if _, err := Import(root, "bob", files, fakeValidator{}, ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(filepath.Join(root, "bob", FileSecret))
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("Import secret.key mode = %o, want 0600", mode)
	}
}

func TestKeystoreHasNoNetworkImports(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if path == "net" || strings.HasPrefix(path, "net/") {
				t.Errorf("%s imports forbidden network package %q", name, path)
			}
		}
	}
}

func assertNoAccountOrTempDirs(t *testing.T, root, userID string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, userID)); !os.IsNotExist(err) {
		t.Fatalf("expected %s directory not to exist, got err=%v", userID, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".stage-") || strings.HasPrefix(e.Name(), ".backup-") {
			t.Fatalf("leftover temp dir %q in %s", e.Name(), root)
		}
	}
}
