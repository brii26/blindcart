package client

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/brii26/blindcart/internal/catalog"
	"github.com/brii26/blindcart/internal/keystore"
	"github.com/brii26/blindcart/internal/wire"
)

const (
	defaultLocalBodyLimit = 1 << 20
	importLocalBodyLimit  = 64 << 20
)

func (s *Service) handleLocalHealth(w http.ResponseWriter, r *http.Request) {
	names := make([]string, 0, len(s.profiles))
	for name := range s.profiles {
		names = append(names, name)
	}
	slices.Sort(names)

	reachable := false
	if s.server != nil {
		if _, err := s.server.Health(r.Context()); err == nil {
			reachable = true
		}
	}
	writeJSON(w, http.StatusOK, HealthLocalResponse{
		Status:          "ok",
		ServerURL:       s.serverURL(),
		ServerReachable: reachable,
		Profiles:        names,
		DefaultProfile:  s.defaultProfile,
	})
}

func (s *Service) handleListAccounts(w http.ResponseWriter, _ *http.Request) {
	root := s.keysDir
	if root == "" {
		resolved, err := keystore.DefaultDir()
		if err != nil {
			writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, err.Error())
			return
		}
		root = resolved
	}
	accounts, err := keystore.List(root)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, err.Error())
		return
	}
	items := make([]AccountItem, 0, len(accounts))
	for _, acc := range accounts {
		items = append(items, AccountItem{
			Account: acc,
			Path:    filepath.Join(root, acc.UserID),
		})
	}
	writeJSON(w, http.StatusOK, AccountsResponse{
		KeysDir:  root,
		Accounts: items,
	})
}

func (s *Service) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	var req CreateAccountRequest
	if !decodeStrictJSON(w, r, &req, func() bool { return req.UserID != "" }) {
		return
	}
	if !wire.ValidUserID(req.UserID) {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
		return
	}
	profileName := strings.TrimSpace(req.Profile)
	if profileName == "" {
		profileName = s.defaultProfile
	}
	profile, ok := s.profiles[profileName]
	if !ok {
		writeLocalError(w, http.StatusBadRequest, wire.CodeUnsupportedParams, fmt.Sprintf("Unsupported CKKS profile %q.", profileName))
		return
	}
	dir, err := keystore.AccountDir(s.keysDir, req.UserID)
	if err != nil {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, err.Error())
		return
	}
	if _, err := os.Stat(dir); err == nil {
		writeLocalError(w, http.StatusConflict, wire.CodeAccountExists, "Account already exists in keystore.")
		return
	}
	if s.crypto == nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, "Client crypto adapter unavailable.")
		return
	}

	mat, err := s.crypto.GenerateKeys(profile)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Key generation failed: %v", err))
		return
	}
	acc, err := keystore.Create(s.keysDir, req.UserID, profileName, s.serverURL(), mat)
	if err != nil {
		writeKeystoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, AccountItem{Account: *acc, Path: dir})
}

func (s *Service) handleActivate(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if !wire.ValidUserID(userID) {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
		return
	}
	_, mat, err := keystore.Load(s.keysDir, userID)
	if err != nil {
		writeKeystoreError(w, err)
		return
	}
	if s.crypto == nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, "Client crypto adapter unavailable.")
		return
	}
	if s.server == nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, "Server client unavailable.")
		return
	}

	zeroCT, _, err := s.crypto.EncryptScalar(*mat, 0)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Encrypt initial balance failed: %v", err))
		return
	}
	req := wire.ActivateRequest{
		FormatVersion: wire.FormatVersion,
		UserID:        userID,
		Params:        base64.StdEncoding.EncodeToString(mat.Params),
		PublicKey:     base64.StdEncoding.EncodeToString(mat.PublicKey),
		RelinKey:      base64.StdEncoding.EncodeToString(mat.RelinKey),
		Balance:       base64.StdEncoding.EncodeToString(zeroCT),
	}
	resp, err := s.server.Activate(r.Context(), req)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	if err := keystore.MarkActivated(s.keysDir, userID, s.serverURL()); err != nil {
		writeKeystoreError(w, err)
		return
	}
	if cat, err := s.server.Catalog(r.Context()); err == nil {
		_ = keystore.SaveCatalog(s.keysDir, userID, cat)
	}

	decBal, err := s.decryptScalarB64(*mat, resp.Balance)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Decrypt activation balance failed: %v", err))
		return
	}
	abbrevReq, _ := AbbreviateRequestJSON(req)
	writeJSON(w, http.StatusCreated, ActivateLocalResponse{
		UserID:      resp.UserID,
		Status:      resp.Status,
		Balance:     decBal,
		RequestJSON: abbrevReq,
	})
}

func (s *Service) handleExport(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	kind := r.PathValue("kind")
	data, filename, err := keystore.ExportFile(s.keysDir, userID, kind)
	if err != nil {
		writeKeystoreError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Service) handleImportAccount(w http.ResponseWriter, r *http.Request) {
	if s.crypto == nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, "Client crypto adapter unavailable.")
		return
	}
	if r.ContentLength > importLocalBodyLimit {
		writeLocalError(w, http.StatusRequestEntityTooLarge, wire.CodePayloadTooLarge, "Import payload exceeds 64 MiB limit.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, importLocalBodyLimit)
	if err := r.ParseMultipartForm(importLocalBodyLimit); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeLocalError(w, http.StatusRequestEntityTooLarge, wire.CodePayloadTooLarge, "Import payload exceeds 64 MiB limit.")
			return
		}
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, fmt.Sprintf("Invalid multipart upload: %v", err))
		return
	}
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}

	userID := strings.TrimSpace(r.FormValue("user_id"))
	if !wire.ValidUserID(userID) {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
		return
	}
	overwrite := strings.EqualFold(strings.TrimSpace(r.FormValue("overwrite")), "true")

	files := map[string][]byte{}
	for field, headers := range r.MultipartForm.File {
		for _, fh := range headers {
			f, err := fh.Open()
			if err != nil {
				writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, fmt.Sprintf("Open uploaded file %s: %v", field, err))
				return
			}
			data, readErr := io.ReadAll(f)
			_ = f.Close()
			if readErr != nil {
				writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, fmt.Sprintf("Read uploaded file %s: %v", field, readErr))
				return
			}
			key := field
			if field == "files" && fh.Filename != "" {
				key = filepath.Base(fh.Filename)
			}
			files[key] = data
		}
	}

	acc, err := keystore.Import(s.keysDir, userID, files, s.crypto, keystore.ImportOptions{
		Overwrite: overwrite,
		ServerURL: s.serverURL(),
	})
	if err != nil {
		writeKeystoreError(w, err)
		return
	}
	if s.server != nil {
		if _, checkErr := s.server.CheckBalance(r.Context(), userID); checkErr == nil {
			if markErr := keystore.MarkActivated(s.keysDir, userID, s.serverURL()); markErr == nil {
				acc.Activated = true
				acc.ServerURL = s.serverURL()
			}
			if cat, catErr := s.server.Catalog(r.Context()); catErr == nil {
				_ = keystore.SaveCatalog(s.keysDir, userID, cat)
			}
		}
	}
	dir, _ := keystore.AccountDir(s.keysDir, userID)
	writeJSON(w, http.StatusCreated, ImportLocalResponse{
		Account: AccountItem{Account: *acc, Path: dir},
	})
}

func (s *Service) handleBalance(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if !wire.ValidUserID(userID) {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
		return
	}
	acc, mat, err := keystore.Load(s.keysDir, userID)
	if err != nil {
		writeKeystoreError(w, err)
		return
	}
	if s.crypto == nil || s.server == nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, "Client crypto or server adapter unavailable.")
		return
	}
	resp, err := s.server.CheckBalance(r.Context(), userID)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	if !acc.Activated {
		_ = keystore.MarkActivated(s.keysDir, userID, s.serverURL())
	}
	decBal, err := s.decryptScalarB64(*mat, resp.Balance)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Decrypt balance failed: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, BalanceLocalResponse{
		UserID:  resp.UserID,
		Balance: decBal,
	})
}

func (s *Service) handleTopup(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if !wire.ValidUserID(userID) {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
		return
	}
	var req TopupLocalRequest
	if !decodeStrictJSON(w, r, &req, func() bool { return req.Amount.String() != "" }) {
		return
	}
	acc, mat, err := keystore.Load(s.keysDir, userID)
	if err != nil {
		writeKeystoreError(w, err)
		return
	}
	amount, err := ParseAndValidateAmount(req.Amount, s.maxAbsForProfile(acc.Profile))
	if err != nil {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, err.Error())
		return
	}
	if s.crypto == nil || s.server == nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, "Client crypto or server adapter unavailable.")
		return
	}

	amountCT, _, err := s.crypto.EncryptScalar(*mat, amount)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Encrypt topup amount failed: %v", err))
		return
	}
	wireReq := wire.TopupRequest{
		UserID: userID,
		Amount: base64.StdEncoding.EncodeToString(amountCT),
	}
	resp, err := s.server.Topup(r.Context(), wireReq)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	decBal, err := s.decryptScalarB64(*mat, resp.Balance)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Decrypt balance failed: %v", err))
		return
	}
	abbrevReq, _ := AbbreviateRequestJSON(wireReq)
	writeJSON(w, http.StatusOK, TopupLocalResponse{
		UserID:      resp.UserID,
		Balance:     decBal,
		RequestJSON: abbrevReq,
	})
}

func (s *Service) handleCatalog(w http.ResponseWriter, r *http.Request) {
	if s.server == nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, "Server client unavailable.")
		return
	}
	cat, err := s.server.Catalog(r.Context())
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cat)
}

func (s *Service) handleTransact(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if !wire.ValidUserID(userID) {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
		return
	}
	var req TransactLocalRequest
	if !decodeStrictJSON(w, r, &req, func() bool {
		return req.ProductCode != "" && req.Quantity.String() != ""
	}) {
		return
	}
	discountCode := ""
	if req.DiscountCode != nil {
		discountCode = *req.DiscountCode
	}

	acc, mat, err := keystore.Load(s.keysDir, userID)
	if err != nil {
		writeKeystoreError(w, err)
		return
	}
	qty, err := ParseAndValidateQuantity(req.Quantity, s.maxAbsForProfile(acc.Profile))
	if err != nil {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, err.Error())
		return
	}
	if s.crypto == nil || s.server == nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, "Client crypto or server adapter unavailable.")
		return
	}

	cat, err := s.server.Catalog(r.Context())
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	_ = keystore.SaveCatalog(s.keysDir, userID, cat)

	product, err := findProductByCode(cat.Products, req.ProductCode)
	if err != nil {
		writeLocalError(w, http.StatusBadRequest, wire.CodeUnknownProduct, "The product code is not in the catalog.")
		return
	}
	discount, err := findDiscountByCode(cat.Discounts, discountCode)
	if err != nil {
		writeLocalError(w, http.StatusBadRequest, wire.CodeUnknownDiscount, "The discount code is not in the catalog.")
		return
	}
	if discount.Fixed > 0 && product.Price*(1-discount.Percent) < discount.Fixed {
		writeLocalError(w, http.StatusBadRequest, wire.CodeUnknownDiscount, "The discount does not apply to this product.")
		return
	}

	qtyCT, _, err := s.crypto.EncryptScalar(*mat, float64(qty))
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Encrypt quantity failed: %v", err))
		return
	}
	metaCT, _, err := s.crypto.EncryptVector(*mat, []float64{float64(product.ID), float64(qty), float64(discount.ID)})
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Encrypt metadata failed: %v", err))
		return
	}

	wireReq := wire.TransactRequest{
		UserID:       userID,
		ProductCode:  product.Code,
		DiscountCode: discount.Code,
		Quantity:     base64.StdEncoding.EncodeToString(qtyCT),
		Metadata:     base64.StdEncoding.EncodeToString(metaCT),
	}
	resp, err := s.server.Transact(r.Context(), wireReq)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	decBill, billVal, err := s.decryptScalarB64WithValue(*mat, resp.Bill)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Decrypt bill failed: %v", err))
		return
	}
	decBal, err := s.decryptScalarB64(*mat, resp.Balance)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Decrypt balance failed: %v", err))
		return
	}
	refBill := product.Price*float64(qty)*(1-discount.Percent) - discount.Fixed
	abbrevReq, _ := AbbreviateRequestJSON(wireReq)
	writeJSON(w, http.StatusCreated, TransactLocalResponse{
		TransactionID:    resp.TransactionID,
		ProductCode:      product.Code,
		DiscountCode:     discount.Code,
		Quantity:         qty,
		Bill:             decBill,
		Balance:          decBal,
		ReferenceBill:    refBill,
		ReferenceDisplay: FormatIDR(refBill),
		AbsError:         math.Abs(billVal - refBill),
		RequestJSON:      abbrevReq,
	})
}

func (s *Service) handleTransactions(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if !wire.ValidUserID(userID) {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
		return
	}
	_, mat, err := keystore.Load(s.keysDir, userID)
	if err != nil {
		writeKeystoreError(w, err)
		return
	}
	if s.crypto == nil || s.server == nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, "Client crypto or server adapter unavailable.")
		return
	}

	resp, err := s.server.GetTransact(r.Context(), userID)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	cat := s.resolveCatalogBestEffort(r.Context(), userID)
	productsByID := make(map[int]wire.Product, len(cat.Products))
	for _, p := range cat.Products {
		productsByID[p.ID] = p
	}
	discountsByID := make(map[int]wire.Discount, len(cat.Discounts))
	for _, d := range cat.Discounts {
		discountsByID[d.ID] = d
	}

	items := make([]TransactionItem, 0, len(resp.Transactions))
	for _, tx := range resp.Transactions {
		decBill, err := s.decryptScalarB64(*mat, tx.Bill)
		if err != nil {
			writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Decrypt transaction bill %s failed: %v", tx.TransactionID, err))
			return
		}
		metaVec, metaPrev, err := s.decryptVectorB64(*mat, tx.Metadata, 3)
		if err != nil {
			writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Decrypt transaction metadata %s failed: %v", tx.TransactionID, err))
			return
		}
		prodID, prodOK := catalog.RecoverID(metaVec[0])
		qtyID, qtyOK := catalog.RecoverID(metaVec[1])
		discID, discOK := catalog.RecoverID(metaVec[2])

		item := TransactionItem{
			TransactionID:   tx.TransactionID,
			CreatedAt:       tx.CreatedAt,
			ProductID:       prodID,
			ProductIDRaw:    FormatRawFloat(metaVec[0]),
			ProductIDValid:  prodOK,
			Quantity:        qtyID,
			QuantityRaw:     FormatRawFloat(metaVec[1]),
			QuantityValid:   qtyOK,
			DiscountID:      discID,
			DiscountIDRaw:   FormatRawFloat(metaVec[2]),
			DiscountIDValid: discOK,
			MetadataRaw:     []string{FormatRawFloat(metaVec[0]), FormatRawFloat(metaVec[1]), FormatRawFloat(metaVec[2])},
			MetadataPreview: metaPrev,
			Bill:            decBill,
		}
		if prodOK {
			if p, ok := productsByID[prodID]; ok {
				item.ProductCode = p.Code
				item.ProductName = p.Name
			}
		}
		if discOK {
			if d, ok := discountsByID[discID]; ok {
				item.DiscountCode = d.Code
				item.DiscountName = d.Name
			}
		}
		items = append(items, item)
	}

	writeJSON(w, http.StatusOK, TransactionsLocalResponse{
		UserID:       resp.UserID,
		Transactions: items,
	})
}

func (s *Service) handleBatchBills(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if !wire.ValidUserID(userID) {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, "Invalid user ID.")
		return
	}
	var req BatchBillsLocalRequest
	if !decodeStrictJSON(w, r, &req, func() bool { return len(req.Items) > 0 }) {
		return
	}
	acc, mat, err := keystore.Load(s.keysDir, userID)
	if err != nil {
		writeKeystoreError(w, err)
		return
	}

	effectiveMax := s.batchMax
	profileSlots := 0
	if prof, ok := s.profiles[acc.Profile]; ok && prof.LogN > 0 {
		profileSlots = 1 << (prof.LogN - 1)
		if profileSlots < effectiveMax {
			effectiveMax = profileSlots
		}
	}
	if len(req.Items) > effectiveMax {
		writeLocalError(w, http.StatusBadRequest, wire.CodeBatchTooLarge, fmt.Sprintf("Batch size %d exceeds maximum %d.", len(req.Items), effectiveMax))
		return
	}

	maxAbs := s.maxAbsForProfile(acc.Profile)
	quantities := make([]float64, len(req.Items))
	discountCodes := make([]string, len(req.Items))
	for i, item := range req.Items {
		if item.ProductCode == "" {
			writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, fmt.Sprintf("Item %d missing product_code.", i))
			return
		}
		qty, err := ParseAndValidateQuantity(item.Quantity, maxAbs)
		if err != nil {
			writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, fmt.Sprintf("Item %d: %v", i, err))
			return
		}
		quantities[i] = float64(qty)
		if item.DiscountCode != nil {
			discountCodes[i] = *item.DiscountCode
		}
	}
	if s.crypto == nil || s.server == nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, "Client crypto or server adapter unavailable.")
		return
	}

	cat, err := s.server.Catalog(r.Context())
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	_ = keystore.SaveCatalog(s.keysDir, userID, cat)

	products := make([]wire.Product, len(req.Items))
	discounts := make([]wire.Discount, len(req.Items))
	wireItems := make([]wire.BatchBillItem, len(req.Items))
	for i, item := range req.Items {
		p, err := findProductByCode(cat.Products, item.ProductCode)
		if err != nil {
			writeLocalError(w, http.StatusBadRequest, wire.CodeUnknownProduct, "The product code is not in the catalog.")
			return
		}
		d, err := findDiscountByCode(cat.Discounts, discountCodes[i])
		if err != nil {
			writeLocalError(w, http.StatusBadRequest, wire.CodeUnknownDiscount, "The discount code is not in the catalog.")
			return
		}
		if d.Fixed > 0 && p.Price*(1-d.Percent) < d.Fixed {
			writeLocalError(w, http.StatusBadRequest, wire.CodeUnknownDiscount, "The discount does not apply to this product.")
			return
		}
		products[i] = p
		discounts[i] = d
		wireItems[i] = wire.BatchBillItem{ProductCode: p.Code, DiscountCode: d.Code}
	}

	qtyCT, qtyMeta, err := s.crypto.EncryptVector(*mat, quantities)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Encrypt batch quantities failed: %v", err))
		return
	}
	qtyB64 := base64.StdEncoding.EncodeToString(qtyCT)
	wireReq := wire.BatchBillsRequest{
		UserID:     userID,
		Items:      wireItems,
		Quantities: qtyB64,
	}
	resp, err := s.server.BatchBills(r.Context(), wireReq)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	billBin, err := wire.DecodeB64Strict(resp.Bills)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Invalid batch bills base64: %v", err))
		return
	}
	n := len(req.Items)
	paddingCount := 4
	if profileSlots > 0 && n+paddingCount > profileSlots {
		paddingCount = profileSlots - n
	}
	if paddingCount < 0 {
		paddingCount = 0
	}
	decoded, billMeta, err := s.crypto.DecryptVector(*mat, billBin, n+paddingCount)
	if err != nil {
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, fmt.Sprintf("Decrypt batch bills failed: %v", err))
		return
	}

	slots := make([]BatchBillSlotResult, n)
	for i := range n {
		qtyInt := int(quantities[i])
		refBill := products[i].Price*float64(qtyInt)*(1-discounts[i].Percent) - discounts[i].Fixed
		slots[i] = BatchBillSlotResult{
			Slot:             i,
			ProductCode:      products[i].Code,
			ProductName:      products[i].Name,
			DiscountCode:     discounts[i].Code,
			DiscountName:     discounts[i].Name,
			Quantity:         qtyInt,
			BillRaw:          FormatRawFloat(decoded[i]),
			BillDisplay:      FormatIDR(decoded[i]),
			ReferenceBill:    refBill,
			ReferenceDisplay: FormatIDR(refBill),
			AbsError:         math.Abs(decoded[i] - refBill),
		}
	}
	paddingSlots := make([]BatchPaddingSlot, 0, paddingCount)
	for i := n; i < n+paddingCount && i < len(decoded); i++ {
		paddingSlots = append(paddingSlots, BatchPaddingSlot{
			Slot:         i,
			DecryptedRaw: FormatRawFloat(decoded[i]),
		})
	}

	abbrevReq, _ := AbbreviateRequestJSON(wireReq)
	writeJSON(w, http.StatusOK, BatchBillsLocalResponse{
		UserID:               resp.UserID,
		N:                    resp.N,
		QuantitiesCiphertext: BuildPreview(qtyB64, len(qtyCT), qtyMeta),
		BillsCiphertext:      BuildPreview(resp.Bills, len(billBin), billMeta),
		Slots:                slots,
		PaddingSlots:         paddingSlots,
		RequestJSON:          abbrevReq,
	})
}

func (s *Service) resolveCatalogBestEffort(ctx context.Context, userID string) wire.CatalogResponse {
	if s.server != nil {
		if cat, err := s.server.Catalog(ctx); err == nil {
			_ = keystore.SaveCatalog(s.keysDir, userID, cat)
			return cat
		}
	}
	if cat, err := keystore.LoadCatalog(s.keysDir, userID); err == nil {
		return cat
	}
	return wire.CatalogResponse{}
}

func (s *Service) decryptScalarB64(mat keystore.KeyMaterial, b64 string) (DecryptedValue, error) {
	val, _, err := s.decryptScalarB64WithValue(mat, b64)
	return val, err
}

func (s *Service) decryptScalarB64WithValue(mat keystore.KeyMaterial, b64 string) (DecryptedValue, float64, error) {
	bin, err := wire.DecodeB64Strict(b64)
	if err != nil {
		return DecryptedValue{}, 0, fmt.Errorf("invalid base64: %w", err)
	}
	x, meta, err := s.crypto.DecryptScalar(mat, bin)
	if err != nil {
		return DecryptedValue{}, 0, err
	}
	return BuildDecryptedValue(x, BuildPreview(b64, len(bin), meta)), x, nil
}

func (s *Service) decryptVectorB64(mat keystore.KeyMaterial, b64 string, n int) ([]float64, CiphertextPreview, error) {
	bin, err := wire.DecodeB64Strict(b64)
	if err != nil {
		return nil, CiphertextPreview{}, fmt.Errorf("invalid base64: %w", err)
	}
	vec, meta, err := s.crypto.DecryptVector(mat, bin, n)
	if err != nil {
		return nil, CiphertextPreview{}, err
	}
	if len(vec) < n {
		return nil, CiphertextPreview{}, fmt.Errorf("decrypted vector length %d < %d", len(vec), n)
	}
	return vec, BuildPreview(b64, len(bin), meta), nil
}

func findProductByCode(products []wire.Product, code string) (wire.Product, error) {
	for _, p := range products {
		if p.Code == code {
			return p, nil
		}
	}
	return wire.Product{}, catalog.ErrUnknownProduct
}

func findDiscountByCode(discounts []wire.Discount, code string) (wire.Discount, error) {
	for _, d := range discounts {
		if d.Code == code {
			return d, nil
		}
	}
	return wire.Discount{}, catalog.ErrUnknownDiscount
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, dst any, required func() bool) bool {
	if r.ContentLength > defaultLocalBodyLimit {
		writeLocalError(w, http.StatusRequestEntityTooLarge, wire.CodePayloadTooLarge, "The request body exceeds the limit.")
		return false
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidJSON, "Content-Type must be application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, defaultLocalBodyLimit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeLocalError(w, http.StatusRequestEntityTooLarge, wire.CodePayloadTooLarge, "The request body exceeds the limit.")
			return false
		}
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidJSON, "Malformed JSON, unknown or missing field, or wrong type.")
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidJSON, "Unexpected trailing JSON data.")
		return false
	}
	if !required() {
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidJSON, "Missing required field.")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeLocalError(w http.ResponseWriter, status int, code wire.ErrorCode, msg string) {
	writeJSON(w, status, wire.ErrorResponse{
		Error: wire.ErrorBody{Code: code, Message: msg},
	})
}

func writeKeystoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, keystore.ErrInvalidUserID), errors.Is(err, keystore.ErrInvalidKind):
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidField, err.Error())
	case errors.Is(err, keystore.ErrAccountNotFound):
		writeLocalError(w, http.StatusNotFound, wire.CodeAccountNotFound, "Account not found in local keystore.")
	case errors.Is(err, keystore.ErrAccountExists):
		writeLocalError(w, http.StatusConflict, wire.CodeAccountExists, "Account already exists in local keystore.")
	case errors.Is(err, keystore.ErrIncompleteImport), errors.Is(err, keystore.ErrInvalidKeyMaterial):
		writeLocalError(w, http.StatusBadRequest, wire.CodeInvalidKey, err.Error())
	default:
		writeLocalError(w, http.StatusInternalServerError, wire.CodeInternal, err.Error())
	}
}

func writeUpstreamError(w http.ResponseWriter, err error) {
	var srvErr *ServerError
	if errors.As(err, &srvErr) {
		writeLocalError(w, srvErr.Status, srvErr.Code, srvErr.Message)
		return
	}
	writeLocalError(w, http.StatusBadGateway, wire.CodeInternal, fmt.Sprintf("Remote server unreachable: %v", err))
}
