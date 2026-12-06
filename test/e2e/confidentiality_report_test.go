//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/brii26/blindcart/internal/wire"
)

type auditReport struct {
	scan         *auditScan
	exchanges    []auditExchange
	counts, rows map[string]int
	files        []string
	logLines     int
	values       int
}

var auditExamples = []struct{ name, route string }{
	{"activate", "POST /api/v1/activate"},
	{"topup", "POST /api/v1/topup"},
	{"transact", "POST /api/v1/transact"},
	{"balance", "GET /api/v1/balance"},
	{"transactions", "GET /api/v1/transactions"},
}

func (r auditReport) write(results string) error {
	dir := filepath.Join(results, "confidentiality")
	examples := filepath.Join(dir, "examples")
	if err := os.MkdirAll(examples, 0o755); err != nil {
		return err
	}
	var traffic strings.Builder
	for _, x := range r.exchanges {
		line, err := json.Marshal(x)
		if err != nil {
			return err
		}
		traffic.Write(line)
		traffic.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(dir, "traffic.jsonl"), []byte(traffic.String()), 0o600); err != nil {
		return err
	}

	result := "LULUS (tidak ada temuan)"
	if len(r.scan.findings) > 0 {
		result = fmt.Sprintf("GAGAL (%d temuan)", len(r.scan.findings))
	}
	var md strings.Builder
	fmt.Fprintf(&md, "# Audit batas kerahasiaan\n\n**Hasil: %s.** Dijalankan %s, profil P1.\n\n", result, time.Now().Format("2006-01-02"))
	md.WriteString("Dokumen ini dibuat otomatis oleh `test/e2e/confidentiality_test.go`. Ulangi dengan:\n\n")
	md.WriteString("```bash\ngo test -count=1 -tags e2e -run 'Audit|Confidentiality' ./test/e2e/\n```\n\n")

	md.WriteString("## Metodologi\n\n")
	fmt.Fprintf(&md, "1. Alur lewat klien lokal: Activate, %d Topup, %d Transact, CheckBalance, GetTransact.\n", len(auditTopups), len(auditPurchases))
	md.WriteString("2. Seluruh traffic klien ke server direkam proxy (`httputil.ReverseProxy`) ke `results/confidentiality/traffic.jsonl` (tidak di-commit karena besar).\n")
	md.WriteString("3. Setiap body harus cocok persis dengan kontrak (field tak dikenal ditolak) dan setiap field sensitif harus bisa dimuat sebagai ciphertext.\n")
	fmt.Fprintf(&md, "4. %d nilai sensitif (topup, tagihan, saldo) dicari dalam %d bentuk teks, misalnya `149628.15`, `14962815`, `149.628,15`. Jumlah barang terlalu pendek untuk dicari sebagai teks, jadi dijamin oleh pemeriksaan nomor 3.\n", r.values, len(r.scan.needles))
	md.WriteString("5. Byte `secret.key` dan setiap potongan 64 byte-nya dicari di traffic (termasuk hasil decode Base64), berkas server, isi database, dan log.\n")
	md.WriteString("6. Kode server diperiksa: daftar route, interface kripto, dan tidak adanya pemakaian dekripsi atau secret key.\n")
	md.WriteString("7. `TestAuditScannerDetectsLeaks` membuktikan pemindai menemukan kebocoran yang sengaja ditanam.\n\n")
	fmt.Fprintf(&md, "Data uji: topup %s; belanja ", strings.Join(auditTopups, ", "))
	var purchases []string
	for _, p := range auditPurchases {
		discount := p.discount
		if discount == "" {
			discount = "tanpa diskon"
		}
		purchases = append(purchases, fmt.Sprintf("%s x %d (%s)", p.product, p.quantity, discount))
	}
	md.WriteString(strings.Join(purchases, ", ") + ".\n\n")

	md.WriteString("## Hasil scan\n\n| Sumber | Yang diperiksa | Plaintext sensitif | Jejak secret key |\n| --- | --- | --- | --- |\n")
	count := func(prefix, kind string) int {
		n := 0
		for _, finding := range r.scan.findings {
			isKey := strings.Contains(finding, "secret key")
			if strings.HasPrefix(finding, prefix) && isKey == (kind == "sk") {
				n++
			}
		}
		return n
	}
	for _, source := range []struct{ name, detail, prefix string }{
		{"Traffic", fmt.Sprintf("%d pasang request dan response", len(r.exchanges)), "traffic"},
		{"Database", fmt.Sprintf("%d akun, %d transaksi", r.rows["accounts"], r.rows["transactions"]), "database"},
		{"Berkas server", strings.Join(r.files, ", "), "berkas server"},
		{"Log server", fmt.Sprintf("%d baris request", r.logLines), "log server"},
	} {
		fmt.Fprintf(&md, "| %s | %s | %d | %d |\n", source.name, source.detail, count(source.prefix, "plaintext"), count(source.prefix, "sk"))
	}
	if len(r.scan.findings) > 0 {
		md.WriteString("\nTemuan:\n\n")
		for _, finding := range r.scan.findings {
			md.WriteString("- " + finding + "\n")
		}
	}

	md.WriteString("\n## Route server\n\nTidak ada route yang menerima ciphertext lalu mengembalikan plaintext.\n\n| Route | Mengembalikan |\n| --- | --- |\n")
	for _, route := range auditRoutes {
		fmt.Fprintf(&md, "| `%s` | %s |\n", route.route, route.returns)
	}
	md.WriteString("\n`POST /api/v1/bills/batch` tidak ikut alur traffic audit ini, yang hanya menjalankan lima layanan wajib. Yang diperiksa hanya route dan kodenya.\n")

	first := func(route string) (auditExchange, bool) {
		i := slices.IndexFunc(r.exchanges, func(x auditExchange) bool {
			return x.Method+" "+strings.TrimSuffix(x.Path, "/"+auditUser) == route
		})
		if i < 0 {
			return auditExchange{}, false
		}
		return r.exchanges[i], true
	}
	transact, ok := first("POST /api/v1/transact")
	var sent wire.TransactRequest
	var received wire.TransactResponse
	if ok {
		if err := json.Unmarshal(transact.Request, &sent); err != nil {
			return err
		}
		if err := json.Unmarshal(transact.Response, &received); err != nil {
			return err
		}
	}
	md.WriteString("\n## Data sensitif dan data terbuka\n\n| Data sensitif | Bentuk di server |\n| --- | --- |\n")
	for _, name := range []string{"Saldo", "Nominal topup", "Jumlah barang", "Total tagihan", "Metadata transaksi"} {
		fmt.Fprintf(&md, "| %s | ciphertext |\n", name)
	}
	md.WriteString("| Secret key | tidak pernah dikirim |\n\n| Data terbuka | Contoh dari traffic |\n| --- | --- |\n")
	fmt.Fprintf(&md, "| `user_id` | `%s` |\n| `product_code` | `%s` |\n| `discount_code` | `%s` |\n| `transaction_id` | `%s` |\n", sent.UserID, sent.ProductCode, sent.DiscountCode, received.TransactionID)
	if history, ok := first("GET /api/v1/transactions"); ok {
		var response wire.TransactionsResponse
		if err := json.Unmarshal(history.Response, &response); err != nil {
			return err
		}
		if len(response.Transactions) > 0 {
			fmt.Fprintf(&md, "| `created_at` | `%s` |\n", response.Transactions[0].CreatedAt.Format(time.RFC3339Nano))
		}
		fmt.Fprintf(&md, "| Jumlah transaksi | %d |\n", len(response.Transactions))
	}
	fmt.Fprintf(&md, "| Waktu akses | `%s` |\n| Ukuran pesan | Transact: %d byte dikirim, %d byte diterima |\n", transact.Time.Format(time.RFC3339), transact.RequestBytes, transact.ResponseBytes)
	md.WriteString("\nKarena harga dan kode produk terbuka, server tahu barang apa yang dibeli, tetapi tidak tahu jumlah, tagihan, maupun saldo.\n")

	md.WriteString("\n## Contoh JSON per layanan\n\nNilai Base64 dipotong. Berkas yang sama ada di `results/confidentiality/examples/`.\n")
	md.WriteString("\nAwalan semua ciphertext sama karena itu header serialisasi Lattigo (metadata seperti scale), bukan nilai yang dienkripsi.\n")
	for _, example := range auditExamples {
		x, ok := first(example.route)
		if !ok {
			continue
		}
		value := map[string]any{"method": x.Method, "path": x.Path, "status": x.Status}
		for key, body := range map[string]json.RawMessage{"request": x.Request, "response": x.Response} {
			if len(body) == 0 {
				continue
			}
			var decoded any
			if err := json.Unmarshal(body, &decoded); err != nil {
				return err
			}
			if object, ok := decoded.(map[string]any); ok {
				if list, ok := object["transactions"].([]any); ok && len(list) > 1 {
					object["transactions"] = list[:1]
				}
			}
			abbreviate(decoded)
			value[key] = decoded
		}
		if err := writeJSON(filepath.Join(examples, example.name+".json"), value); err != nil {
			return err
		}
		data, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintf(&md, "\n### %s\n\n```json\n%s\n```\n", example.route, data)
	}
	return os.WriteFile(filepath.Join(results, "confidentiality.md"), []byte(md.String()), 0o644)
}
