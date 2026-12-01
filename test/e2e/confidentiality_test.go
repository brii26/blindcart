//go:build e2e

package e2e

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/fhe"
	"github.com/brii26/blindcart/internal/keystore"
	"github.com/brii26/blindcart/internal/server"
	"github.com/brii26/blindcart/internal/wire"
	"github.com/tuneinsight/lattigo/v6/schemes/ckks"
)

const auditUser = "audit_user"

var auditTopups = []string{"987654.32", "876543.21", "765432.19"}

var auditPurchases = []struct {
	product, discount string
	quantity          int
}{
	{"P003", "HEMAT10", 7},
	{"P003", "COMBO", 13},
	{"P003", "POTONG500", 11},
	{"P003", "SETENGAH", 17},
	{"P003", "", 9},
}

var auditRoutes = []struct{ route, returns string }{
	{"GET /api/v1/balance/{user_id}", "ciphertext saldo"},
	{"GET /api/v1/catalog", "katalog publik"},
	{"GET /api/v1/transactions/{user_id}", "ciphertext tagihan dan metadata"},
	{"GET /healthz", "status server"},
	{"POST /api/v1/activate", "status akun dan ciphertext saldo"},
	{"POST /api/v1/bills/batch", "ciphertext tagihan"},
	{"POST /api/v1/topup", "ciphertext saldo"},
	{"POST /api/v1/transact", "ciphertext tagihan dan saldo"},
}

type auditExchange struct {
	Time            time.Time       `json:"time"`
	Method          string          `json:"method"`
	Path            string          `json:"path"`
	Query           string          `json:"query,omitempty"`
	Status          int             `json:"status"`
	RequestHeaders  http.Header     `json:"request_headers"`
	ResponseHeaders http.Header     `json:"response_headers"`
	RequestBytes    int             `json:"request_bytes"`
	ResponseBytes   int             `json:"response_bytes"`
	Request         json.RawMessage `json:"request,omitempty"`
	Response        json.RawMessage `json:"response,omitempty"`
}

type auditRecorder struct {
	mu        sync.Mutex
	exchanges []auditExchange
}

func (a *auditRecorder) proxy(t *testing.T, target string) *httptest.Server {
	t.Helper()
	upstream, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	forward := httputil.NewSingleHostReverseProxy(upstream)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(request))
		headers := r.Header.Clone()
		reply := httptest.NewRecorder()
		forward.ServeHTTP(reply, r)
		response := reply.Body.Bytes()
		a.mu.Lock()
		a.exchanges = append(a.exchanges, auditExchange{
			Time: time.Now().UTC(), Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Status: reply.Code,
			RequestHeaders: headers, ResponseHeaders: reply.Header().Clone(),
			RequestBytes: len(request), ResponseBytes: len(response),
			Request: bytes.TrimSpace(request), Response: bytes.TrimSpace(response),
		})
		a.mu.Unlock()
		for name, values := range reply.Header() {
			w.Header()[name] = values
		}
		w.WriteHeader(reply.Code)
		_, _ = w.Write(response)
	}))
	t.Cleanup(proxy.Close)
	return proxy
}

type auditScan struct {
	needles  []string
	secret   []byte
	chunks   map[uint64][]int
	findings []string
	bytes    map[string]int
}

func newAuditScan(values []*big.Rat, secret []byte) *auditScan {
	s := &auditScan{secret: secret, chunks: map[uint64][]int{}, bytes: map[string]int{}}
	for _, value := range values {
		s.needles = append(s.needles, auditForms(value)...)
	}
	slices.Sort(s.needles)
	s.needles = slices.Compact(s.needles)
	var offsets []int
	for offset := 0; offset+64 <= len(secret); offset += 64 {
		offsets = append(offsets, offset)
	}
	if len(secret) >= 64 {
		offsets = append(offsets, len(secret)-64)
	}
	for _, offset := range offsets {
		chunk := secret[offset : offset+64]
		distinct := map[byte]bool{}
		for _, b := range chunk {
			distinct[b] = true
		}
		// Padding-like chunks would match zeroed database pages.
		if len(distinct) >= 16 {
			key := binary.LittleEndian.Uint64(chunk)
			s.chunks[key] = append(s.chunks[key], offset)
		}
	}
	return s
}

// auditForms lists the textual forms of an amount. Forms shorter than 6 characters are too ambiguous.
func auditForms(value *big.Rat) []string {
	fixed := value.FloatString(2)
	whole, cents, _ := strings.Cut(fixed, ".")
	var grouped []string
	for end := len(whole); end > 0; end -= 3 {
		grouped = append([]string{whole[max(0, end-3):end]}, grouped...)
	}
	forms := []string{
		ratDecimal(value), fixed, whole,
		strings.ReplaceAll(ratDecimal(value), ".", ""), whole + cents,
		whole + "," + cents, strings.Join(grouped, ".") + "," + cents,
	}
	return slices.DeleteFunc(forms, func(form string) bool { return len(form) < 6 })
}

func (s *auditScan) plaintext(where string, data []byte) {
	s.bytes["plaintext"] += len(data)
	for _, needle := range s.needles {
		if bytes.Contains(data, []byte(needle)) {
			s.findings = append(s.findings, fmt.Sprintf("%s berisi nilai sensitif %s", where, needle))
		}
	}
}

func (s *auditScan) secretKey(where string, data []byte) {
	s.bytes["sk"] += len(data)
	for i := 0; i+64 <= len(data); i++ {
		for _, offset := range s.chunks[binary.LittleEndian.Uint64(data[i:])] {
			if bytes.Equal(data[i:i+64], s.secret[offset:offset+64]) {
				s.findings = append(s.findings, fmt.Sprintf("%s berisi potongan secret key (offset %d)", where, offset))
				return
			}
		}
	}
}

func auditStrict(data []byte, dst any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst)
}

type auditChecker struct {
	scan    *auditScan
	params  ckks.Parameters
	catalog wire.CatalogResponse
}

func (c *auditChecker) ciphertext(where, value string) {
	data, err := wire.DecodeB64Strict(value)
	if err == nil {
		_, err = fhe.UnmarshalCT(c.params, data, fhe.CTCheck{Degree: 1})
		c.scan.secretKey(where, data)
	}
	if err != nil {
		c.scan.findings = append(c.scan.findings, fmt.Sprintf("%s bukan ciphertext: %v", where, err))
	}
}

func (c *auditChecker) exchange(index int, x auditExchange) {
	where := fmt.Sprintf("traffic #%d %s %s", index+1, x.Method, x.Path)
	fail := func(format string, args ...any) {
		c.scan.findings = append(c.scan.findings, where+": "+fmt.Sprintf(format, args...))
	}
	decode := func(data []byte, dst any) {
		if err := auditStrict(data, dst); err != nil {
			fail("body di luar kontrak: %v", err)
		}
	}
	expect := func(field, got, want string) {
		if got != want {
			fail("%s = %q, seharusnya %q", field, got, want)
		}
	}
	noBody := func() {
		if len(x.Request) != 0 {
			fail("request GET punya body")
		}
	}
	if x.Status >= 300 {
		fail("status %d", x.Status)
		return
	}
	if x.Query != "" {
		fail("query string tidak diharapkan")
	}

	switch x.Method + " " + strings.TrimSuffix(x.Path, "/"+auditUser) {
	case "GET " + wire.APIPrefix + "/catalog":
		noBody()
		var response wire.CatalogResponse
		decode(x.Response, &response)
		if !reflect.DeepEqual(response, c.catalog) {
			fail("katalog berbeda dari data publik")
		}
	case "POST " + wire.APIPrefix + "/activate":
		var request wire.ActivateRequest
		var response wire.ActivateResponse
		decode(x.Request, &request)
		decode(x.Response, &response)
		expect("user_id", request.UserID, auditUser)
		expect("user_id", response.UserID, auditUser)
		expect("status", response.Status, wire.StatusActive)
		for _, key := range []string{request.Params, request.PublicKey, request.RelinKey} {
			data, err := wire.DecodeB64Strict(key)
			if err != nil {
				fail("kunci bukan Base64: %v", err)
			}
			c.scan.secretKey(where, data)
		}
		c.ciphertext(where+" request.balance", request.Balance)
		c.ciphertext(where+" response.balance", response.Balance)
	case "GET " + wire.APIPrefix + "/balance":
		noBody()
		var response wire.BalanceResponse
		decode(x.Response, &response)
		expect("user_id", response.UserID, auditUser)
		c.ciphertext(where+" response.balance", response.Balance)
	case "POST " + wire.APIPrefix + "/topup":
		var request wire.TopupRequest
		var response wire.BalanceResponse
		decode(x.Request, &request)
		decode(x.Response, &response)
		expect("user_id", request.UserID, auditUser)
		expect("user_id", response.UserID, auditUser)
		c.ciphertext(where+" request.amount", request.Amount)
		c.ciphertext(where+" response.balance", response.Balance)
	case "POST " + wire.APIPrefix + "/transact":
		var request wire.TransactRequest
		var response wire.TransactResponse
		decode(x.Request, &request)
		decode(x.Response, &response)
		expect("user_id", request.UserID, auditUser)
		if !slices.ContainsFunc(c.catalog.Products, func(p wire.Product) bool { return p.Code == request.ProductCode }) {
			fail("product_code tidak dikenal")
		}
		if !slices.ContainsFunc(c.catalog.Discounts, func(d wire.Discount) bool { return d.Code == request.DiscountCode }) {
			fail("discount_code tidak dikenal")
		}
		c.ciphertext(where+" request.quantity", request.Quantity)
		c.ciphertext(where+" request.metadata", request.Metadata)
		c.ciphertext(where+" response.bill", response.Bill)
		c.ciphertext(where+" response.balance", response.Balance)
	case "GET " + wire.APIPrefix + "/transactions":
		noBody()
		var response wire.TransactionsResponse
		decode(x.Response, &response)
		expect("user_id", response.UserID, auditUser)
		if len(response.Transactions) != len(auditPurchases) {
			fail("%d transaksi, seharusnya %d", len(response.Transactions), len(auditPurchases))
		}
		for _, transaction := range response.Transactions {
			c.ciphertext(where+" metadata", transaction.Metadata)
			c.ciphertext(where+" bill", transaction.Bill)
		}
	default:
		fail("endpoint di luar alur")
	}
}

// auditRedact hides ciphertexts and random identifiers so the text search only sees readable data.
func auditRedact(value any) any {
	switch value := value.(type) {
	case map[string]any:
		for key, item := range value {
			switch key {
			case "params", "public_key", "relin_key", "balance", "amount", "quantity", "metadata", "bill", "transaction_id", "created_at":
				if _, ok := item.(string); ok {
					value[key] = "-"
					continue
				}
			}
			value[key] = auditRedact(item)
		}
	case []any:
		for i := range value {
			value[i] = auditRedact(value[i])
		}
	}
	return value
}

func auditReadable(t *testing.T, x auditExchange) []byte {
	t.Helper()
	parts := []any{x.Method, x.Path, x.Query, x.RequestHeaders, x.ResponseHeaders}
	for _, body := range []json.RawMessage{x.Request, x.Response} {
		if len(body) == 0 {
			continue
		}
		var value any
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
		parts = append(parts, auditRedact(value))
	}
	data, err := json.Marshal(parts)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func auditDatabase(t *testing.T, path string, checker *auditChecker) map[string]int {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	columns := map[string]string{
		"accounts":       "user_id profile format_version params public_key relin_key balance created_at updated_at",
		"schema_version": "version",
		"transactions":   "transaction_id user_id product_code discount_code metadata bill created_at",
	}
	var tables []string
	names, err := db.Query("SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	for names.Next() {
		var name string
		if err := names.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := names.Err(); err != nil {
		t.Fatal(err)
	}

	counts := map[string]int{}
	for _, table := range tables {
		want, known := columns[table]
		if !known {
			checker.scan.findings = append(checker.scan.findings, "tabel tidak dikenal: "+table)
		}
		rows, err := db.Query(`SELECT * FROM "` + table + `"`)
		if err != nil {
			t.Fatal(err)
		}
		got, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		if known && strings.Join(got, " ") != want {
			checker.scan.findings = append(checker.scan.findings, fmt.Sprintf("kolom %s berubah: %v", table, got))
		}
		for rows.Next() {
			values := make([]any, len(got))
			pointers := make([]any, len(got))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := rows.Scan(pointers...); err != nil {
				t.Fatal(err)
			}
			counts[table]++
			for i, value := range values {
				where := "database " + table + "." + got[i]
				if blob, ok := value.([]byte); ok {
					checker.scan.secretKey(where, blob)
					if slices.Contains([]string{"balance", "metadata", "bill"}, got[i]) {
						if _, err := fhe.UnmarshalCT(checker.params, blob, fhe.CTCheck{Degree: 1}); err != nil {
							checker.scan.findings = append(checker.scan.findings, fmt.Sprintf("%s bukan ciphertext: %v", where, err))
						}
					}
					continue
				}
				if !slices.Contains([]string{"transaction_id", "created_at", "updated_at"}, got[i]) {
					checker.scan.plaintext(where, []byte(fmt.Sprint(value)))
				}
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	return counts
}

func auditSources(t *testing.T, root string, scan *auditScan) {
	t.Helper()
	source, err := os.ReadFile(filepath.Join(root, "internal", "server", "server.go"))
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`HandleFunc\("([A-Z]+) (?:"\+wire\.APIPrefix\+")?([^"]+)"`)
	var found []string
	for _, match := range pattern.FindAllStringSubmatch(string(source), -1) {
		path := match[2]
		if path != "/healthz" {
			path = wire.APIPrefix + path
		}
		found = append(found, match[1]+" "+path)
	}
	slices.Sort(found)
	var want []string
	for _, route := range auditRoutes {
		want = append(want, route.route)
	}
	if !slices.Equal(found, want) {
		scan.findings = append(scan.findings, fmt.Sprintf("daftar route berubah: %v", found))
	}

	crypto := reflect.TypeOf((*server.Crypto)(nil)).Elem()
	for i := range crypto.NumMethod() {
		if strings.Contains(crypto.Method(i).Name, "Decrypt") {
			scan.findings = append(scan.findings, "interface server.Crypto punya method dekripsi")
		}
	}
	files := []string{filepath.Join(root, "internal", "fhe", "servercrypto.go")}
	for _, dir := range []string{"internal/server", "internal/store", "cmd/server"} {
		matches, err := filepath.Glob(filepath.Join(root, dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, matches...)
	}
	forbidden := regexp.MustCompile(`Decrypt|SecretKey|UnmarshalSK`)
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if match := forbidden.Find(data); match != nil {
			scan.findings = append(scan.findings, fmt.Sprintf("%s memakai %s", filepath.Base(file), match))
		}
	}
}

func TestAuditScannerDetectsLeaks(t *testing.T) {
	secret := make([]byte, 256)
	for i := range secret {
		secret[i] = byte(i)
	}
	scan := newAuditScan([]*big.Rat{parseRat(t, "149628.15")}, secret)
	for _, leak := range []string{`{"bill":149628.15}`, "total=14962815", "Rp149.628,15"} {
		before := len(scan.findings)
		scan.plaintext("contoh", []byte(leak))
		if len(scan.findings) == before {
			t.Errorf("plaintext %q tidak terdeteksi", leak)
		}
	}
	before := len(scan.findings)
	scan.secretKey("contoh", append([]byte("awalan"), secret[70:200]...))
	if len(scan.findings) == before {
		t.Error("potongan secret key tidak terdeteksi")
	}
	clean := len(scan.findings)
	scan.plaintext("contoh", []byte("tidak ada nilai"))
	scan.secretKey("contoh", make([]byte, 256))
	if len(scan.findings) != clean {
		t.Errorf("temuan palsu: %v", scan.findings[clean:])
	}
}

func TestConfidentialityAudit(t *testing.T) {
	env := StartEnv(t, "P1")
	recorder := &auditRecorder{}
	env.ServerURL = recorder.proxy(t, env.ServerURL).URL
	env.RestartClient(t)

	products, err := catalog.Load("../../data/catalog.json", "../../data/discounts.json")
	if err != nil {
		t.Fatal(err)
	}
	public := products.Response()

	api := newLocalAPI(env.ClientURL)
	api.createAccount(t, auditUser, "P1")
	api.activate(t, auditUser)

	var sensitive []*big.Rat
	balance := new(big.Rat)
	for _, amount := range auditTopups {
		api.topup(t, auditUser, amount)
		value := parseRat(t, amount)
		balance.Add(balance, value)
		sensitive = append(sensitive, value, new(big.Rat).Set(balance))
	}
	for _, purchase := range auditPurchases {
		api.transact(t, auditUser, purchase.product, purchase.discount, purchase.quantity)
		p := slices.IndexFunc(public.Products, func(p wire.Product) bool { return p.Code == purchase.product })
		d := slices.IndexFunc(public.Discounts, func(d wire.Discount) bool { return d.Code == purchase.discount })
		if p < 0 || d < 0 {
			t.Fatalf("data uji tidak ada di katalog: %+v", purchase)
		}
		bill := calcBillRat(t, public.Products[p], purchase.quantity, public.Discounts[d])
		balance.Sub(balance, bill)
		sensitive = append(sensitive, bill, new(big.Rat).Set(balance))
	}
	final := api.balance(t, auditUser)
	absErr, _ := computeErrors(t, balance, final.Balance.DecryptedRaw)
	if ok, tolerance := withinTol(balance, absErr); !ok {
		t.Fatalf("saldo akhir meleset %v, toleransi %v", absErr, tolerance)
	}
	if got := len(api.transactions(t, auditUser).Transactions); got != len(auditPurchases) {
		t.Fatalf("%d transaksi, seharusnya %d", got, len(auditPurchases))
	}

	_, material, err := keystore.Load(env.KeysDir, auditUser)
	if err != nil {
		t.Fatal(err)
	}
	params, err := fhe.UnmarshalParams(material.Params)
	if err != nil {
		t.Fatal(err)
	}
	env.Stop()

	scan := newAuditScan(sensitive, material.SecretKey)
	checker := &auditChecker{scan: scan, params: params, catalog: public}
	counts := map[string]int{}
	for i, x := range recorder.exchanges {
		counts[x.Method+" "+strings.TrimSuffix(x.Path, "/"+auditUser)]++
		checker.exchange(i, x)
		where := fmt.Sprintf("traffic #%d %s %s", i+1, x.Method, x.Path)
		scan.plaintext(where, auditReadable(t, x))
		scan.secretKey(where, x.Request)
		scan.secretKey(where, x.Response)
	}
	for route, want := range map[string]int{
		"POST /api/v1/activate": 1, "POST /api/v1/topup": len(auditTopups),
		"POST /api/v1/transact": len(auditPurchases), "GET /api/v1/balance": 1, "GET /api/v1/transactions": 1,
	} {
		if counts[route] != want {
			scan.findings = append(scan.findings, fmt.Sprintf("%s terekam %d kali, seharusnya %d", route, counts[route], want))
		}
	}

	var files []string
	serverDir := filepath.Dir(env.DBPath)
	err = filepath.WalkDir(serverDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == env.KeysDir {
			return fs.SkipDir
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name := filepath.Base(path)
		files = append(files, name)
		scan.plaintext("berkas server "+name, data)
		scan.secretKey("berkas server "+name, data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := auditDatabase(t, env.DBPath, checker)
	if rows["accounts"] != 1 || rows["transactions"] != len(auditPurchases) {
		scan.findings = append(scan.findings, fmt.Sprintf("isi database tidak sesuai alur: %v", rows))
	}

	serverLog := env.server.log.String()
	allowed := []string{"method", "path", "status", "duration", "user_id", "request_bytes", "response_bytes"}
	attribute := regexp.MustCompile(`(\w+)=`)
	requests := 0
	for _, line := range strings.Split(serverLog, "\n") {
		if !strings.Contains(line, "http request") {
			continue
		}
		requests++
		for _, match := range attribute.FindAllStringSubmatch(line, -1) {
			if !slices.Contains(allowed, match[1]) {
				scan.findings = append(scan.findings, "atribut log tidak dikenal: "+match[1])
			}
		}
	}
	if requests < len(recorder.exchanges) {
		scan.findings = append(scan.findings, "log server tidak lengkap")
	}
	timestamps := regexp.MustCompile(`(?m)^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d |duration=\S+`)
	scan.plaintext("log server", timestamps.ReplaceAll([]byte(serverLog), nil))
	scan.secretKey("log server", []byte(serverLog))

	auditSources(t, env.root, scan)

	for _, finding := range scan.findings {
		t.Error(finding)
	}
	report := auditReport{
		scan: scan, exchanges: recorder.exchanges, counts: counts, rows: rows,
		files: files, logLines: requests, values: len(sensitive),
	}
	if err := report.write(filepath.Join(env.root, "results")); err != nil {
		t.Fatal(err)
	}
}
