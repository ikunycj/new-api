package service

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type pancakeCheckoutTestTransport func(*http.Request) (*http.Response, error)

func (transport pancakeCheckoutTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestWaffoPancakeCheckoutSendsSelectedCurrency(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	merchantID, privateKey := setting.WaffoPancakeMerchantID, setting.WaffoPancakePrivateKey
	originalHTTPClient := http.DefaultClient
	t.Cleanup(func() {
		setting.WaffoPancakeMerchantID = merchantID
		setting.WaffoPancakePrivateKey = privateKey
		http.DefaultClient = originalHTTPClient
	})
	setting.WaffoPancakeMerchantID = "MER_AbCdEfGhIjKlMnOpQrStUv"
	setting.WaffoPancakePrivateKey = string(pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	}))

	for _, currency := range []string{"CNY", "USD"} {
		t.Run(currency, func(t *testing.T) {
			var checkout struct {
				Currency      string `json:"currency"`
				PriceSnapshot struct {
					Amount string `json:"amount"`
				} `json:"priceSnapshot"`
			}
			http.DefaultClient = &http.Client{Transport: pancakeCheckoutTestTransport(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				var body string
				switch req.URL.Path {
				case "/v1/actions/auth/issue-session-token":
					body = `{"data":{"token":"test-token","expiresAt":"2026-11-30T00:00:00Z"}}`
				case "/v1/actions/checkout/create-session":
					if err := common.DecodeJson(req.Body, &checkout); err != nil {
						return nil, err
					}
					body = `{"data":{"sessionId":"test-session","checkoutUrl":"https://example.com/checkout"}}`
				default:
					return nil, fmt.Errorf("unexpected checkout path %q", req.URL.Path)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}

			_, err := CreateWaffoPancakeCheckoutSession(t.Context(), &WaffoPancakeCreateSessionParams{
				ProductID:               "PROD_AbCdEfGhIjKlMnOpQrStUv",
				BuyerIdentity:           "test-user",
				Currency:                currency,
				PriceSnapshot:           &WaffoPancakePriceSnapshot{Amount: "10.00", TaxCategory: "saas"},
				OrderMerchantExternalID: "test-order",
			})
			require.NoError(t, err)
			assert.Equal(t, currency, checkout.Currency)
			assert.Equal(t, "10.00", checkout.PriceSnapshot.Amount)
		})
	}
}
