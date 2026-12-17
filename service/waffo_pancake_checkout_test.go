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

func setupPancakeTestMerchant(t *testing.T) {
	t.Helper()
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
}

func TestWaffoPancakeInvoiceURL(t *testing.T) {
	setupPancakeTestMerchant(t)
	const payment = `{"id":"PAY_AbCdEfGhIjKlMnOpQrStUv","status":"succeeded","orderMerchantExternalId":"order-1","invoiceToken":"abc123"}`
	for _, tc := range []struct {
		name     string
		response string
		wantURL  string
	}{
		{"paid", `{"data":{"payments":[` + payment + `]}}`, "https://pancake.waffo.ai/invoice/PAY_AbCdEfGhIjKlMnOpQrStUv?token=abc123"},
		{"other order", `{"data":{"payments":[` + strings.Replace(payment, "order-1", "order-2", 1) + `]}}`, ""},
		{"not paid", `{"data":{"payments":[` + strings.Replace(payment, "succeeded", "pending", 1) + `]}}`, ""},
		{"missing token", `{"data":{"payments":[` + strings.Replace(payment, `"abc123"`, "null", 1) + `]}}`, ""},
		{"no payment", `{"data":{"payments":[]}}`, ""},
		{"multiple matches", `{"data":{"payments":[` + payment + "," + payment + `]}}`, ""},
		{"partial response", `{"data":{"payments":[` + payment + `]},"errors":[{"message":"unavailable"}]}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			http.DefaultClient = &http.Client{Transport: pancakeCheckoutTestTransport(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				assert.Equal(t, "/v1/graphql", req.URL.Path)
				var body struct {
					Variables map[string]string `json:"variables"`
				}
				if err := common.DecodeJson(req.Body, &body); err != nil {
					return nil, err
				}
				assert.Equal(t, "order-1", body.Variables["ref"])
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tc.response))}, nil
			})}
			got, err := GetWaffoPancakeInvoiceURL(t.Context(), "order-1")
			if tc.wantURL == "" {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantURL, got)
		})
	}
}

func TestWaffoPancakeCheckoutSendsSelectedCurrencyAndMethod(t *testing.T) {
	setupPancakeTestMerchant(t)

	for _, tc := range []struct {
		currency string
		method   string
	}{
		{"CNY", "wechat"},
		{"CNY", "alipay"},
		{"USD", "wechat"},
		{"USD", "alipay"},
		{"USD", "card"},
		{"USD", "googlepay"},
		{"USD", "applepay"},
		{"USD", ""}, // Subscription checkout leaves payment methods unrestricted.
	} {
		t.Run(tc.currency+"/"+tc.method, func(t *testing.T) {
			var checkout struct {
				Currency                string   `json:"currency"`
				IncludePaymentMethods   []string `json:"includePaymentMethods"`
				OrderMerchantExternalID string   `json:"orderMerchantExternalId"`
				PriceSnapshot           struct {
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

			session, err := CreateWaffoPancakeCheckoutSession(t.Context(), &WaffoPancakeCreateSessionParams{
				ProductID:               "PROD_AbCdEfGhIjKlMnOpQrStUv",
				BuyerIdentity:           "test-user",
				Currency:                tc.currency,
				PaymentMethod:           tc.method,
				PriceSnapshot:           &WaffoPancakePriceSnapshot{Amount: "10.00", TaxCategory: "saas"},
				OrderMerchantExternalID: "test-order",
			})
			require.NoError(t, err)
			assert.Equal(t, "https://example.com/checkout#token=test-token", session.CheckoutURL)
			assert.Equal(t, tc.currency, checkout.Currency)
			assert.Equal(t, "test-order", checkout.OrderMerchantExternalID)
			if tc.method == "" {
				assert.Nil(t, checkout.IncludePaymentMethods)
			} else {
				assert.Equal(t, []string{tc.method}, checkout.IncludePaymentMethods)
			}
			assert.Equal(t, "10.00", checkout.PriceSnapshot.Amount)
		})
	}
}
