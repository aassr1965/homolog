package assistant

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIKeyEncryptionRoundtripAndMask(t *testing.T) {
	key := DeriveSecretKey("test-super-secret-jwt-2026")
	plain := "AIzaSyDemoKeyExample1234567890X9kQ"

	enc, err := EncryptAPIKey(plain, key)
	if err != nil {
		t.Fatalf("EncryptAPIKey failed: %v", err)
	}
	if len(enc) == 0 {
		t.Fatal("expected non-empty ciphertext")
	}
	if strings.Contains(string(enc), plain) {
		t.Fatal("ciphertext must not contain plaintext key")
	}

	dec, err := DecryptAPIKey(enc, key)
	if err != nil {
		t.Fatalf("DecryptAPIKey failed: %v", err)
	}
	if dec != plain {
		t.Fatalf("expected %q, got %q", plain, dec)
	}

	wrongKey := DeriveSecretKey("another-secret")
	if _, err := DecryptAPIKey(enc, wrongKey); err == nil {
		t.Fatal("expected error when decrypting with wrong key")
	}

	if got := MaskAPIKey(plain); got != "••••••X9kQ" {
		t.Fatalf("unexpected mask: %q", got)
	}
	if got := MaskAPIKey("abc"); got != "••••" {
		t.Fatalf("unexpected short mask: %q", got)
	}
}

func TestSplitIntoChunksUTF8FrenchArabic(t *testing.T) {
	para := "Décret exécutif n° 21-82 relatif aux établissements pharmaceutiques. الجريدة الرسمية للجمهورية الجزائرية. "
	longText := strings.Repeat(para, 30)

	chunks := SplitIntoChunks(longText, 500, 80, 20)
	if len(chunks) < 3 {
		t.Fatalf("expected at least 3 chunks, got %d", len(chunks))
	}
	for i, c := range chunks {
		if len(strings.TrimSpace(c)) == 0 {
			t.Fatalf("chunk %d is empty", i)
		}
	}
}

func TestCallGeminiWithMockServer(t *testing.T) {
	var capturedKey string
	var capturedPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedKey = r.Header.Get("x-goog-api-key")
		capturedPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []map[string]any{
				{
					"content": map[string]any{
						"parts": []map[string]string{
							{"text": "OK SANAD."},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	cfg := &LLMSettings{
		Provider:     ProviderGemini,
		ModelName:    "gemini-2.5-flash",
		APIBaseURL:   srv.URL,
		decryptedKey: "AIzaSyMockTestKey9999",
		Temperature:  0.15,
	}

	reply, _, err := TestConnection(context.Background(), cfg)
	if err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}
	if reply != "OK SANAD." {
		t.Fatalf("expected 'OK SANAD.', got %q", reply)
	}
	if capturedKey != "AIzaSyMockTestKey9999" {
		t.Fatalf("expected x-goog-api-key header to be sent, got %q", capturedKey)
	}
	if !strings.Contains(capturedPath, "/v1beta/models/gemini-2.5-flash:generateContent") {
		t.Fatalf("unexpected Gemini endpoint path: %s", capturedPath)
	}
}

func TestLocalModeTestConnection(t *testing.T) {
	cfg := &LLMSettings{Provider: ProviderLocal}
	reply, _, err := TestConnection(context.Background(), cfg)
	if err != nil {
		t.Fatalf("expected nil error in local mode, got %v", err)
	}
	if !strings.Contains(reply, "Mode Local actif") {
		t.Fatalf("unexpected local reply: %q", reply)
	}
}

func TestFoldAccentsAndRelaxedQuery(t *testing.T) {
	got := FoldAccents("Agrément Établissement — Décret Exécutif n° 21-82 & Arrêté")
	if got != "agrement etablissement — decret executif n° 21-82 & arrete" {
		t.Fatalf("unexpected FoldAccents: %q", got)
	}

	kws := extractSignificantKeywords(FoldAccents("Quelles pièces pour un agrément de fabrication ?"))
	q := buildRelaxedORQuery(kws)
	if !strings.Contains(q, "pieces:*") || !strings.Contains(q, "agrement:*") || !strings.Contains(q, "fabrication:*") {
		t.Fatalf("unexpected relaxed OR query: %q", q)
	}

	// Expansion langage naturel spontané sans jargon
	expFees := ExpandNaturalLanguageKeywords(FoldAccents("Combien ça coûte de déposer un générique ?"))
	if !strings.Contains(strings.Join(expFees, " "), "redevances") {
		t.Fatalf("expected 'redevances' expansion for cost question, got %v", expFees)
	}
	expPV := ExpandNaturalLanguageKeywords(FoldAccents("Un patient a fait une allergie grave, j'ai combien de temps ?"))
	if !strings.Contains(strings.Join(expPV, " "), "pharmacovigilance") {
		t.Fatalf("expected 'pharmacovigilance' expansion for allergy question, got %v", expPV)
	}

	// Relance conversationnelle courte
	enriched := enrichSearchQueryWithHistory("Et pour un produit importé ?", []ChatTurn{
		{Role: "user", Text: "Quels sont les frais de dépôt d'un générique ?"},
		{Role: "bot", Text: "Selon le barème ANPP..."},
	})
	if !strings.Contains(enriched, "générique") || !strings.Contains(enriched, "importé") {
		t.Fatalf("expected history enrichment, got %q", enriched)
	}
}

func TestSanitizeAndFilterPDFTextRemovesCIDGibberish(t *testing.T) {
	garbled := `
& H Q W U H □ 1 D W L R Q D O
G H □ 3 K D U P D F R Y L J L O D Q F H
H W □ G H □ P D W « U L R Y L J L O D Q F H
$ J H Q F H □ 1 D W L R Q D O H □ G H V
e s a nomalies c ongé nit a les.
3UpIDFH
SKD UPD F RYLJL ODQF H H Q $O Jp ULH
G¶KD UPRQLVHU OHV SUD WL T XH V QD WL RQD OHV D YH F OHV VWDQGD UGV LQW H UQD WL RQD X[ WRUW H Q Up
s de pe rtine n ce da n s le temps. Aprè s
sé c urité iss ue s de donn é e s non c li niques, de ve nue s non pe rtine ntes ou non c onfir mée s p a r les
`
	if got := SanitizeAndFilterPDFText(garbled); got != "" {
		t.Fatalf("expected empty output for CID gibberish, got %q", got)
	}

	mixed := garbled + "\nArticle 1er : Le présent décret exécutif fixe les conditions d'agrément des établissements pharmaceutiques de fabrication et d'importation en Algérie.\n"
	got := SanitizeAndFilterPDFText(mixed)
	if !strings.Contains(got, "Article 1er") || strings.Contains(got, "H Q W U H") {
		t.Fatalf("expected clean article kept and gibberish stripped, got %q", got)
	}
}

func TestValidateAPIBaseURLBlocksSSRF(t *testing.T) {
	for _, bad := range []string{
		"http://169.254.169.254/latest/meta-data",
		"https://169.254.169.254/latest/meta-data",
		"http://127.0.0.1:9099",
		"https://127.0.0.1:9099",
		"https://localhost:8080",
		"http://api.openai.com/v1",
	} {
		if err := ValidateAPIBaseURL(ProviderOpenAI, bad); err == nil {
			t.Errorf("ValidateAPIBaseURL(openai, %q) aurait dû échouer (SSRF)", bad)
		}
	}
	if err := ValidateAPIBaseURL(ProviderGemini, ""); err != nil {
		t.Errorf("URL vide (défaut) doit être acceptée : %v", err)
	}
}

func TestExtractTextFromPDFWithGeminiVisionMock(t *testing.T) {
	samplePDF := []byte("%PDF-1.4\n%fake-scanned-anpp-note-66-2026\n%%EOF\n")
	expectedB64 := base64.StdEncoding.EncodeToString(samplePDF)

	var gotKey, gotMime, gotData string
	var gotTemp float64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-goog-api-key")
		var body struct {
			Contents []struct {
				Parts []struct {
					InlineData *struct {
						MimeType string `json:"mime_type"`
						Data     string `json:"data"`
					} `json:"inline_data"`
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"contents"`
			GenerationConfig struct {
				Temperature float64 `json:"temperature"`
			} `json:"generationConfig"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotTemp = body.GenerationConfig.Temperature
		if len(body.Contents) > 0 && len(body.Contents[0].Parts) > 0 && body.Contents[0].Parts[0].InlineData != nil {
			gotMime = body.Contents[0].Parts[0].InlineData.MimeType
			gotData = body.Contents[0].Parts[0].InlineData.Data
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []map[string]any{
				{
					"content": map[string]any{
						"parts": []map[string]string{
							{"text": "Note n° 66-2026 du 21 décembre 2026 relative aux mesures transitoires ACP pour les dispositifs médicaux."},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	cfg := &LLMSettings{
		Provider:     ProviderGemini,
		ModelName:    "gemini-2.5-flash",
		APIBaseURL:   srv.URL,
		Enabled:      true,
		HasAPIKey:    true,
		decryptedKey: "AIzaSyMockOCRKey2026",
	}

	got, err := ExtractTextFromPDFWithGeminiVision(context.Background(), cfg, samplePDF, "Note ANPP 66-2026")
	if err != nil {
		t.Fatalf("ExtractTextFromPDFWithGeminiVision failed: %v", err)
	}
	if !strings.Contains(got, "Note n° 66-2026") {
		t.Fatalf("unexpected OCR output: %q", got)
	}
	if gotKey != "AIzaSyMockOCRKey2026" {
		t.Fatalf("expected x-goog-api-key header, got %q", gotKey)
	}
	if gotMime != "application/pdf" {
		t.Fatalf("expected application/pdf mime_type, got %q", gotMime)
	}
	if gotData != expectedB64 {
		t.Fatalf("base64 PDF payload mismatch")
	}
	if gotTemp != 0.0 {
		t.Fatalf("expected temperature 0.0 for deterministic OCR, got %v", gotTemp)
	}

	// Vérifier le rejet en cas de fournisseur non Gemini ou clé absente
	if _, err := ExtractTextFromPDFWithGeminiVision(context.Background(), &LLMSettings{Provider: ProviderLocal}, samplePDF, "test"); err == nil {
		t.Fatal("expected error when provider is local")
	}
}
