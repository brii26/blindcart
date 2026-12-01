package e2e

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tuneinsight/lattigo/v6/schemes/ckks"

	"github.com/brii26/blindcart/internal/config"
	"github.com/brii26/blindcart/internal/fhe"
	"github.com/brii26/blindcart/internal/wire"
)

type u08Account struct {
	id        string
	params    ckks.Parameters
	encryptor *fhe.Encryptor
	decryptor *fhe.Decryptor
	activate  wire.ActivateRequest
}

type u08Case struct {
	ID, Name, Path string
	Body           string
	Status         int
	Code           wire.ErrorCode
}

type u08Outcome struct {
	Case              string         `json:"case"`
	Name              string         `json:"name"`
	Status            int            `json:"status"`
	Code              wire.ErrorCode `json:"code"`
	DatabaseUnchanged bool           `json:"database_unchanged"`
	Pass              bool           `json:"pass"`
}

func TestU08InvalidPayloads(t *testing.T) {
	result := Result{
		ID: "U08", Category: "Invalid payload and ciphertext", Profile: "P1", Started: time.Now(),
		Inputs: map[string]any{
			"accounts": []string{"alice", "u08_tamper", "u08_replay"},
			"part_b":   map[string]float64{"initial_topup": 100000, "modified_topup": 50000},
		},
		Steps: []string{
			"Activate alice, u08_tamper and u08_replay",
			"Part A: send each invalid request and compare database snapshots",
			"Part B: top up with a modified ciphertext that still loads, then decrypt the balance",
			"Part B: replay an old balance ciphertext as the top-up amount, then decrypt the balance",
		},
		Expected: "Part A returns the documented 400 or 413 code without changing the database; part B is recorded as observed",
	}
	dir, err := filepath.Abs("../../results/scenarios")
	if err != nil {
		t.Fatal(err)
	}
	actual := map[string]any{}
	t.Cleanup(func() {
		result.Pass = !t.Failed()
		result.Finished = time.Now()
		result.Actual = actual
		if err := Record(dir, result); err != nil {
			t.Error(err)
		}
	})

	env := StartEnv(t, "P1")
	profiles, _, err := config.LoadProfiles("../../config/profiles.yaml")
	if err != nil {
		t.Fatal(err)
	}
	alice := u08Fixture(t, env, profiles["P1"], "fixture_alice", "alice")
	tamper := u08Fixture(t, env, profiles["P1"], "fixture_bob", "u08_tamper")
	replay := u08Fixture(t, env, profiles["P1"], "fixture_bob", "u08_replay")

	client := &http.Client{Timeout: 30 * time.Second}
	captures := []Capture{}
	for _, account := range []u08Account{alice, tamper, replay} {
		status, response := u08Send(t, client, env.ServerURL, "/activate", u08JSON(t, account.activate))
		if status != http.StatusCreated {
			t.Fatalf("activate %s: %d %s", account.id, status, response)
		}
	}

	valid := u08Encrypt(t, alice, alice.params.MaxLevel(), 50000)
	validBytes, err := base64.StdEncoding.DecodeString(valid)
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := alice.encryptor.EncryptVector([]float64{1, 2, 0})
	if err != nil {
		t.Fatal(err)
	}
	metadataText := u08Marshal(t, metadata)
	quantity := u08Encrypt(t, alice, alice.params.MaxLevel(), 2)
	random := make([]byte, 100)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	garbage := base64.StdEncoding.EncodeToString(random)

	secondKeys, secondParams := u08Generate(t, profiles["P2"].Literal())
	otherProfile := u08Encrypt(t, u08Account{
		params: secondParams, encryptor: fhe.NewEncryptor(secondKeys.Public()),
	}, secondParams.MaxLevel(), 50000)
	unlisted, err := ckks.NewParametersFromLiteral(ckks.ParametersLiteral{
		LogN: 14, LogQ: []int{55, 40, 40}, LogP: []int{55}, LogDefaultScale: 36,
	})
	if err != nil {
		t.Fatal(err)
	}
	unlistedBytes, err := fhe.MarshalParams(unlisted)
	if err != nil {
		t.Fatal(err)
	}

	topup := func(amount string) string {
		return u08JSON(t, wire.TopupRequest{UserID: alice.id, Amount: amount})
	}
	transact := func(product, discount, q string) string {
		return u08JSON(t, wire.TransactRequest{
			UserID: alice.id, ProductCode: product, DiscountCode: discount, Quantity: q, Metadata: metadataText,
		})
	}
	activate := func(change func(*wire.ActivateRequest)) string {
		request := alice.activate
		request.UserID = "u08_new"
		change(&request)
		return u08JSON(t, request)
	}

	status, response := u08Send(t, client, env.ServerURL, "/topup", topup(valid))
	if status != http.StatusOK {
		t.Fatalf("valid top-up: %d %s", status, response)
	}

	cases := []u08Case{
		{"A1", "broken JSON", "/topup", `{`, 400, wire.CodeInvalidJSON},
		{"A2", "wrong field type", "/topup", `{"user_id":"alice","amount":123}`, 400, wire.CodeInvalidJSON},
		{"A3", "extra field", "/topup", `{"user_id":"alice","amount":"` + valid + `","extra":1}`, 400, wire.CodeInvalidJSON},
		{"A4", "missing amount", "/topup", `{"user_id":"alice"}`, 400, wire.CodeInvalidJSON},
		{"A5", "not Base64", "/topup", topup("@@@"), 400, wire.CodeInvalidBase64},
		{"A6a", "URL-safe Base64", "/topup", topup(base64.URLEncoding.EncodeToString(validBytes)), 400, wire.CodeInvalidBase64},
		{"A6b", "wrong padding", "/topup", topup("QQ"), 400, wire.CodeInvalidBase64},
		{"A7", "100 random bytes", "/topup", topup(garbage), 400, wire.CodeInvalidCiphertext},
		{"A8", "truncated ciphertext", "/topup", topup(base64.StdEncoding.EncodeToString(validBytes[:len(validBytes)/2])), 400, wire.CodeInvalidCiphertext},
		{"A9", "P2 ciphertext for a P1 account", "/topup", topup(otherProfile), 400, wire.CodeInvalidCiphertext},
		{"A10", "level below MaxLevel", "/topup", topup(u08Encrypt(t, alice, alice.params.MaxLevel()-1, 50000)), 400, wire.CodeInvalidCiphertext},
		{"A11", "broken quantity", "/transact", transact("P001", "", garbage), 400, wire.CodeInvalidCiphertext},
		{"A12", "unknown product", "/transact", transact("P999", "", quantity), 400, wire.CodeUnknownProduct},
		{"A13", "unknown discount", "/transact", transact("P001", "GRATIS", quantity), 400, wire.CodeUnknownDiscount},
		{"A14", "random public key", "/activate", activate(func(r *wire.ActivateRequest) { r.PublicKey = garbage }), 400, wire.CodeInvalidKey},
		{"A15", "parameters not allowed", "/activate", activate(func(r *wire.ActivateRequest) {
			r.Params = base64.StdEncoding.EncodeToString(unlistedBytes)
		}), 400, wire.CodeUnsupportedParams},
		{"A16", "invalid user ID", "/activate", activate(func(r *wire.ActivateRequest) { r.UserID = "A B" }), 400, wire.CodeInvalidField},
		{"A17", "body above the limit", "/topup", topup(strings.Repeat("A", 16<<20)), 413, wire.CodePayloadTooLarge},
	}

	outcomes := []u08Outcome{}
	for _, c := range cases {
		before := u08Snapshot(t, env)
		status, response := u08Send(t, client, env.ServerURL, c.Path, c.Body)
		unchanged := before == u08Snapshot(t, env)
		var failure wire.ErrorResponse
		if err := json.Unmarshal(response, &failure); err != nil {
			t.Errorf("%s: status %d without a JSON error: %v", c.ID, status, err)
		}
		pass := status == c.Status && failure.Error.Code == c.Code && unchanged
		if !pass {
			t.Errorf("%s %s: got %d %s, unchanged=%v, want %d %s", c.ID, c.Name,
				status, failure.Error.Code, unchanged, c.Status, c.Code)
		}
		outcomes = append(outcomes, u08Outcome{c.ID, c.Name, status, failure.Error.Code, unchanged, pass})
		captures = append(captures, Capture{
			Method: http.MethodPost, Path: wire.APIPrefix + c.Path, Status: status,
			Request:  map[string]any{"case": c.ID, "body_bytes": len(c.Body), "body_start": c.Body[:min(len(c.Body), 120)]},
			Response: failure,
		})
	}
	actual["part_a"] = outcomes

	u08MustTopup(t, client, env, tamper, u08Encrypt(t, tamper, tamper.params.MaxLevel(), 100000))
	initial := u08Balance(t, client, env, tamper)
	amount, err := base64.StdEncoding.DecodeString(u08Encrypt(t, tamper, tamper.params.MaxLevel(), 50000))
	if err != nil {
		t.Fatal(err)
	}
	modified := bytes.Clone(amount)
	offsets := []int{}
	for coefficient := 1; coefficient <= 4; coefficient++ {
		offset := len(modified) - 8*coefficient
		modified[offset] ^= 0xff
		offsets = append(offsets, offset)
	}
	check := fhe.CTCheck{
		Degree: 1, CheckLevel: true, Level: tamper.params.MaxLevel(),
		CheckScale: true, Scale: tamper.params.DefaultScale(),
	}
	if _, err := fhe.UnmarshalCT(tamper.params, modified, check); err != nil {
		t.Fatalf("modified ciphertext no longer loads: %v", err)
	}
	before := u08Snapshot(t, env)
	status, _ = u08Send(t, client, env.ServerURL, "/topup", u08JSON(t, wire.TopupRequest{
		UserID: tamper.id, Amount: base64.StdEncoding.EncodeToString(modified),
	}))
	changed := before != u08Snapshot(t, env)
	after := u08Balance(t, client, env, tamper)
	actual["part_b_modified"] = map[string]any{
		"modified_byte_offsets": offsets, "ciphertext_bytes": len(modified),
		"status": status, "database_changed": changed,
		"balance_before": initial, "balance_after": after,
		"reference": 150000.0, "absolute_difference": math.Abs(after - 150000),
	}

	u08MustTopup(t, client, env, replay, u08Encrypt(t, replay, replay.params.MaxLevel(), 100000))
	old := u08BalanceText(t, client, env, replay)
	first := u08Decrypt(t, replay, old)
	before = u08Snapshot(t, env)
	status, _ = u08Send(t, client, env.ServerURL, "/topup", u08JSON(t, wire.TopupRequest{UserID: replay.id, Amount: old}))
	changed = before != u08Snapshot(t, env)
	second := u08Balance(t, client, env, replay)
	actual["part_b_replay"] = map[string]any{
		"status": status, "database_changed": changed,
		"balance_before": first, "balance_after": second,
		"reference_without_replay": 100000.0, "absolute_difference": math.Abs(second - 100000),
	}
	actual["conclusion"] = "Format validation rejects payloads that cannot be loaded or have the wrong level, scale or parameters. " +
		"It is not manipulation detection: CKKS ciphertexts carry no authentication. Part B records how a modified and a replayed ciphertext were treated."

	if err := CaptureHTTP(dir, result.ID, captures); err != nil {
		t.Fatal(err)
	}
}

func u08Fixture(t *testing.T, env *Env, profile config.Profile, fixture, userID string) u08Account {
	t.Helper()
	paramsBytes := env.LoadFixture(t, fixture+"/params.bin")
	publicBytes := env.LoadFixture(t, fixture+"/public.key")
	relinBytes := env.LoadFixture(t, fixture+"/relin.key")
	params, err := fhe.UnmarshalParams(paramsBytes)
	if err != nil {
		t.Fatal(err)
	}
	public, err := fhe.UnmarshalPK(params, publicBytes)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := fhe.UnmarshalSK(params, env.LoadFixture(t, fixture+"/secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	account := u08Account{
		id: userID, params: params,
		encryptor: fhe.NewEncryptorWithLimit(fhe.PublicKeySet{Params: params, PK: public}, profile.MaxAbsValue),
		decryptor: fhe.NewDecryptor(&fhe.KeySet{Params: params, SK: secret}),
	}
	account.activate = wire.ActivateRequest{
		UserID: userID, FormatVersion: wire.FormatVersion,
		Params:    base64.StdEncoding.EncodeToString(paramsBytes),
		PublicKey: base64.StdEncoding.EncodeToString(publicBytes),
		RelinKey:  base64.StdEncoding.EncodeToString(relinBytes),
		Balance:   u08Encrypt(t, account, params.MaxLevel(), 0),
	}
	return account
}

func u08Generate(t *testing.T, literal ckks.ParametersLiteral) (*fhe.KeySet, ckks.Parameters) {
	t.Helper()
	params, err := ckks.NewParametersFromLiteral(literal)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := fhe.GenerateKeys(params)
	if err != nil {
		t.Fatal(err)
	}
	return keys, params
}

func u08Encrypt(t *testing.T, account u08Account, level int, value float64) string {
	t.Helper()
	ct, err := account.encryptor.EncryptAt([]float64{value}, level, account.params.DefaultScale())
	if err != nil {
		t.Fatal(err)
	}
	return u08Marshal(t, ct)
}

func u08Marshal(t *testing.T, value interface{ MarshalBinary() ([]byte, error) }) string {
	t.Helper()
	data, err := value.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(data)
}

func u08Decrypt(t *testing.T, account u08Account, text string) float64 {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	ct, err := fhe.UnmarshalCT(account.params, data, fhe.CTCheck{Degree: 1})
	if err != nil {
		t.Fatal(err)
	}
	value, err := account.decryptor.DecryptScalar(ct)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func u08JSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func u08Send(t *testing.T, client *http.Client, base, path, body string) (int, []byte) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, base+wire.APIPrefix+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	// Lets the server reject an oversized body before the client starts sending it.
	request.Header.Set("Expect", "100-continue")
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, data
}

func u08MustTopup(t *testing.T, client *http.Client, env *Env, account u08Account, amount string) {
	t.Helper()
	status, response := u08Send(t, client, env.ServerURL, "/topup", u08JSON(t, wire.TopupRequest{UserID: account.id, Amount: amount}))
	if status != http.StatusOK {
		t.Fatalf("top-up %s: %d %s", account.id, status, response)
	}
}

func u08BalanceText(t *testing.T, client *http.Client, env *Env, account u08Account) string {
	t.Helper()
	response, err := client.Get(env.ServerURL + wire.APIPrefix + "/balance/" + account.id)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var balance wire.BalanceResponse
	if err := json.NewDecoder(response.Body).Decode(&balance); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("balance %s: %d", account.id, response.StatusCode)
	}
	return balance.Balance
}

func u08Balance(t *testing.T, client *http.Client, env *Env, account u08Account) float64 {
	t.Helper()
	return u08Decrypt(t, account, u08BalanceText(t, client, env, account))
}

func u08Snapshot(t *testing.T, env *Env) string {
	t.Helper()
	snapshot, err := SnapshotDB(env.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}
