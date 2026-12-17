package service

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type pancakePriceTransport func(*http.Request) (*http.Response, error)

func (f pancakePriceTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestGetWaffoPancakeConfiguredProductPriceUsesStringIDContract(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	originalClient, originalMerchant, originalKey := http.DefaultClient, setting.WaffoPancakeMerchantID, setting.WaffoPancakePrivateKey
	t.Cleanup(func() {
		http.DefaultClient = originalClient
		setting.WaffoPancakeMerchantID = originalMerchant
		setting.WaffoPancakePrivateKey = originalKey
	})
	setting.WaffoPancakeMerchantID = "MER_6ffxDzzGwPDRc9PAdW5Ov8"
	setting.WaffoPancakePrivateKey = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	http.DefaultClient = &http.Client{Transport: pancakePriceTransport(func(request *http.Request) (*http.Response, error) {
		var body struct {
			Query     string            `json:"query"`
			Variables map[string]string `json:"variables"`
		}
		require.NoError(t, common.DecodeJson(request.Body, &body))
		assert.Equal(t, "PROD_configured", body.Variables["id"])
		payload := `{"data":{"onetimeProduct":{"prices":[{"currency":"USD","priceInfo":{"amount":"29.99","taxCategory":"saas"}}]}}}`
		if !strings.Contains(body.Query, "$id: String!") {
			payload = `{"errors":[{"message":"Variable id must have type String!"}]}`
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
	price, err := GetWaffoPancakeConfiguredProductPrice(context.Background(), "PROD_configured")
	require.NoError(t, err)
	assert.Equal(t, "29.99", price.Amount)
	assert.Equal(t, "USD", price.Currency)
}

func TestSelectWaffoPancakeConfiguredProductPrice_UsesTheConfiguredCNYPrice(t *testing.T) {
	price, err := selectWaffoPancakeConfiguredProductPrice([]WaffoPancakeConfiguredProductPrice{
		{Currency: "CNY", Amount: "1.00", TaxCategory: "saas"},
	})

	require.NoError(t, err)
	require.Equal(t, "CNY", price.Currency)
	require.Equal(t, "1.00", price.Amount)
	require.Equal(t, "saas", price.TaxCategory)
}

func TestCreateWaffoPancakeCheckoutSessionSendsSignedTaxInclusion(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	originalTransport := http.DefaultTransport
	originalMerchant, originalKey := setting.WaffoPancakeMerchantID, setting.WaffoPancakePrivateKey
	originalStore, originalExcludesTax := setting.WaffoPancakeStoreID, setting.WaffoPancakePriceExcludesTax
	t.Cleanup(func() {
		http.DefaultTransport = originalTransport
		setting.WaffoPancakeMerchantID, setting.WaffoPancakePrivateKey = originalMerchant, originalKey
		setting.WaffoPancakeStoreID, setting.WaffoPancakePriceExcludesTax = originalStore, originalExcludesTax
	})
	setting.WaffoPancakeMerchantID = "MER_6ffxDzzGwPDRc9PAdW5Ov8"
	// Operators often paste the key with literal "\n" separators.
	setting.WaffoPancakePrivateKey = strings.ReplaceAll(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})), "\n", `\n`)
	setting.WaffoPancakeStoreID = "STO_6ffxDzzGwPDRc9PAdW5Ov8"

	for _, tc := range []struct {
		name         string
		excludesTax  bool
		wantIncluded bool
	}{
		{name: "price excludes tax", excludesTax: true, wantIncluded: false},
		{name: "price includes tax", excludesTax: false, wantIncluded: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setting.WaffoPancakePriceExcludesTax = tc.excludesTax
			var snapshot struct {
				Amount      string `json:"amount"`
				TaxCategory string `json:"taxCategory"`
				TaxIncluded *bool  `json:"taxIncluded"`
			}
			http.DefaultTransport = pancakePriceTransport(func(request *http.Request) (*http.Response, error) {
				body, err := io.ReadAll(request.Body)
				require.NoError(t, err)
				payload := `{"data":{"token":"tok","expiresAt":"2026-12-17T00:00:00Z"}}`
				if request.URL.Path == "/v1/actions/checkout/create-session" {
					bodyHash := sha256.Sum256(body)
					digest := sha256.Sum256([]byte("POST\n" + request.URL.Path + "\n" + request.Header.Get("X-Timestamp") + "\n" + base64.StdEncoding.EncodeToString(bodyHash[:])))
					signature, err := base64.StdEncoding.DecodeString(request.Header.Get("X-Signature"))
					require.NoError(t, err)
					require.NoError(t, rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], signature))
					var session struct {
						PriceSnapshot common.RawMessage `json:"priceSnapshot"`
					}
					require.NoError(t, common.Unmarshal(body, &session))
					require.NoError(t, common.Unmarshal(session.PriceSnapshot, &snapshot))
					assert.Equal(t, int64(len(body)), request.ContentLength)
					payload = `{"data":{"sessionId":"SES_1","checkoutUrl":"https://checkout.example/s","expiresAt":"2026-12-17T00:00:00Z"}}`
				}
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(payload))}, nil
			})

			session, err := CreateWaffoPancakeCheckoutSession(context.Background(), &WaffoPancakeCreateSessionParams{
				ProductID:               "PROD_6ffxDzzGwPDRc9PAdW5Ov8",
				Currency:                "USD",
				BuyerIdentity:           "new-api-user-1",
				PriceSnapshot:           &WaffoPancakePriceSnapshot{Amount: "10.00", TaxCategory: "saas"},
				OrderMerchantExternalID: "WAFFO_PANCAKE-1",
			})

			require.NoError(t, err)
			assert.Equal(t, "SES_1", session.SessionID)
			assert.Equal(t, "10.00", snapshot.Amount)
			assert.Equal(t, "saas", snapshot.TaxCategory)
			require.NotNil(t, snapshot.TaxIncluded)
			assert.Equal(t, tc.wantIncluded, *snapshot.TaxIncluded)
		})
	}
}
