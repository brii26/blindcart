//go:build e2e

package e2e

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/brii26/blindcart/internal/fhe"
	"github.com/brii26/blindcart/internal/keystore"
	"github.com/brii26/blindcart/internal/wire"
)

func TestSecurityObservations(t *testing.T) {
	result := Result{
		ID:       "SEC",
		Category: "Security observations",
		Profile:  "P1,P2",
		Started:  time.Now(),
		Inputs: map[string]any{
			"replay":           "send the same 1000 topup request twice",
			"rollback":         "topup 100000, buy P001 qty 2, restore the earlier balance in the database",
			"dishonest_client": "topup 100000, then quantity ciphertexts -2 and 0 (POTONG500), both with metadata [1, 5, 0]",
			"local_client":     "export and overwrite keys with a foreign Host or Origin header",
		},
		Steps: []string{
			"Replay one topup request against the server",
			"Roll a balance back directly in the server database",
			"Send negative and zero quantities that disagree with the metadata",
			"Call the local client with headers of another website",
		},
		Expected: "Observations are recorded as they happen; none of these has a defence yet",
	}
	dir := scenariosDir(t)
	byProfile := map[string]any{}
	t.Cleanup(func() {
		result.Pass = !t.Failed()
		result.Finished = time.Now()
		result.Actual = byProfile
		if err := Record(dir, result); err != nil {
			t.Error(err)
		}
	})

	httpClient := &http.Client{Timeout: 30 * time.Second}

	for _, profile := range []string{"P1", "P2"} {
		t.Run(profile, func(t *testing.T) {
			env := StartEnv(t, profile)
			api := newLocalAPI(env.ClientURL)
			suffix := "_" + strings.ToLower(profile)

			byProfile[profile] = map[string]any{
				"replay":           observeReplay(t, env, api, httpClient, "sec_replay"+suffix, profile),
				"rollback":         observeRollback(t, env, api, "sec_rollback"+suffix, profile),
				"dishonest_client": observeDishonestClient(t, env, api, httpClient, "sec_client"+suffix, profile),
				"local_client":     observeLocalClient(t, env, api, httpClient, "sec_victim"+suffix, "sec_other"+suffix, profile),
			}
		})
	}
}

func observeReplay(t *testing.T, env *Env, api *localAPI, hc *http.Client, user, profile string) map[string]any {
	t.Helper()
	api.createAccount(t, user, profile)
	api.activate(t, user)

	body := u08JSON(t, wire.TopupRequest{UserID: user, Amount: encryptFor(t, env, user, 1000)})
	first, _ := u08Send(t, hc, env.ServerURL, "/topup", body)
	second, _ := u08Send(t, hc, env.ServerURL, "/topup", body)

	return map[string]any{
		"server_status":   []int{first, second},
		"balance_raw":     api.balance(t, user).Balance.DecryptedRaw,
		"intended_amount": "1000",
	}
}

func observeRollback(t *testing.T, env *Env, api *localAPI, user, profile string) map[string]any {
	t.Helper()
	api.createAccount(t, user, profile)
	api.activate(t, user)
	api.topup(t, user, "100000")

	db, err := sql.Open("sqlite", env.DBPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	var earlier []byte
	if err := db.QueryRow("SELECT balance FROM accounts WHERE user_id = ?", user).Scan(&earlier); err != nil {
		t.Fatal(err)
	}
	api.transact(t, user, "P001", "", 2)
	spent := api.balance(t, user).Balance.DecryptedRaw
	if _, err := db.Exec("UPDATE accounts SET balance = ? WHERE user_id = ?", earlier, user); err != nil {
		t.Fatal(err)
	}

	return map[string]any{
		"balance_after_purchase_raw": spent,
		"balance_after_rollback_raw": api.balance(t, user).Balance.DecryptedRaw,
		"history_count":              len(api.transactions(t, user).Transactions),
	}
}

func observeDishonestClient(t *testing.T, env *Env, api *localAPI, hc *http.Client, user, profile string) map[string]any {
	t.Helper()
	api.createAccount(t, user, profile)
	api.activate(t, user)
	api.topup(t, user, "100000")

	send := func(discount string, quantity float64) map[string]any {
		status, body := u08Send(t, hc, env.ServerURL, "/transact", u08JSON(t, wire.TransactRequest{
			UserID:       user,
			ProductCode:  "P001",
			DiscountCode: discount,
			Quantity:     encryptFor(t, env, user, quantity),
			Metadata:     encryptFor(t, env, user, 1, 5, 0),
		}))
		if status != http.StatusCreated {
			return map[string]any{"server_status": status}
		}
		var created wire.TransactResponse
		if err := json.Unmarshal(body, &created); err != nil {
			t.Fatal(err)
		}
		observed := map[string]any{
			"server_status":     status,
			"quantity_sent":     quantity,
			"quantity_metadata": 5,
			"discount_code":     discount,
			"balance_raw":       api.balance(t, user).Balance.DecryptedRaw,
		}
		for _, item := range api.transactions(t, user).Transactions {
			if item.TransactionID == created.TransactionID {
				observed["bill_raw"] = item.Bill.DecryptedRaw
				observed["quantity_shown_in_history"] = item.Quantity
			}
		}
		return observed
	}

	return map[string]any{
		"negative_quantity": send("", -2),
		"zero_quantity":     send("POTONG500", 0),
	}
}

func observeLocalClient(t *testing.T, env *Env, api *localAPI, hc *http.Client, victim, other, profile string) map[string]any {
	t.Helper()
	const foreign = "attacker.example"
	api.createAccount(t, victim, profile)
	api.createAccount(t, other, profile)

	export, err := http.NewRequest(http.MethodGet, env.ClientURL+"/local/accounts/"+victim+"/export/secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	export.Host = foreign
	export.Header.Set("Origin", "http://"+foreign)
	exported, err := hc.Do(export)
	if err != nil {
		t.Fatal(err)
	}
	exportedBytes, err := io.Copy(io.Discard, exported.Body)
	_ = exported.Body.Close()
	if err != nil {
		t.Fatal(err)
	}

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	for field, value := range map[string]string{"user_id": victim, "overwrite": "true"} {
		if err := writer.WriteField(field, value); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"params", "secret", "public", "relin"} {
		data, name := api.exportFile(t, other, kind)
		part, err := writer.CreateFormFile(kind, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	upload, err := http.NewRequest(http.MethodPost, env.ClientURL+"/local/accounts/import", &form)
	if err != nil {
		t.Fatal(err)
	}
	upload.Header.Set("Origin", "http://"+foreign)
	upload.Header.Set("Content-Type", writer.FormDataContentType())
	imported, err := hc.Do(upload)
	if err != nil {
		t.Fatal(err)
	}
	_ = imported.Body.Close()

	_, victimKeys, err := keystore.Load(env.KeysDir, victim)
	if err != nil {
		t.Fatal(err)
	}
	_, otherKeys, err := keystore.Load(env.KeysDir, other)
	if err != nil {
		t.Fatal(err)
	}

	return map[string]any{
		"foreign_host_export_status": exported.StatusCode,
		"foreign_host_export_bytes":  exportedBytes,
		"cors_allow_origin_header":   exported.Header.Get("Access-Control-Allow-Origin"),
		"foreign_origin_import":      imported.StatusCode,
		"victim_secret_key_replaced": bytes.Equal(victimKeys.SecretKey, otherKeys.SecretKey),
	}
}

func encryptFor(t *testing.T, env *Env, user string, values ...float64) string {
	t.Helper()
	_, material, err := keystore.Load(env.KeysDir, user)
	if err != nil {
		t.Fatal(err)
	}
	params, err := fhe.UnmarshalParams(material.Params)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := fhe.UnmarshalPK(params, material.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, err := fhe.NewEncryptor(fhe.PublicKeySet{Params: params, PK: publicKey}).EncryptVector(values)
	if err != nil {
		t.Fatal(err)
	}
	data, err := fhe.MarshalCT(ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(data)
}
