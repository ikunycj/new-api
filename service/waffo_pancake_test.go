package service

import (
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
)

func TestWaffoPancakeBuyerIdentity(t *testing.T) {
	user := model.User{Id: 42, Username: "alice-lin", Email: " alice@example.com "}
	assert.Equal(t, "alice@example.com-alice-lin-42", WaffoPancakeBuyerIdentity(&user))

	user.Email = ""
	assert.Equal(t, "-alice-lin-42", WaffoPancakeBuyerIdentity(&user))
}

func TestWaffoPancakeWebhookMatchesCheckoutBuyerIdentity(t *testing.T) {
	user := model.User{Id: 42, Username: "alice", Email: "alice@example.com"}
	checkoutIdentity := WaffoPancakeBuyerIdentity(&user)
	orderIdentityHash := WaffoPancakeBuyerIdentityHash(checkoutIdentity)

	user.Username = "alice-lin"
	user.Email = "alice-lin@example.com"
	assert.True(t, matchesWaffoPancakeBuyerIdentity(checkoutIdentity, orderIdentityHash, user.Id))
	assert.False(t, matchesWaffoPancakeBuyerIdentity(WaffoPancakeBuyerIdentity(&user), orderIdentityHash, user.Id))
	assert.False(t, matchesWaffoPancakeBuyerIdentity("new-api-user-42", orderIdentityHash, user.Id))

	previousIdentity := "newapi-42-alice-alice@example.com-用户"
	previousIdentityHash := WaffoPancakeBuyerIdentityHash(previousIdentity)
	assert.True(t, matchesWaffoPancakeBuyerIdentity(previousIdentity, previousIdentityHash, user.Id))
	assert.False(t, matchesWaffoPancakeBuyerIdentity(checkoutIdentity, previousIdentityHash, user.Id))

	assert.True(t, matchesWaffoPancakeBuyerIdentity("new-api-user-42", "", user.Id))
	assert.False(t, matchesWaffoPancakeBuyerIdentity("new-api-user-43", "", user.Id))
	assert.False(t, matchesWaffoPancakeBuyerIdentity(checkoutIdentity, "", user.Id))
}

func TestWaffoPancakeWebhookMatchesCheckoutSubtotal(t *testing.T) {
	subtotal, total, shortTotal := "10.00", "11.00", "10.00"
	tests := []struct {
		name  string
		data  WaffoPancakeWebhookData
		match bool
	}{
		{"explicit subtotal", WaffoPancakeWebhookData{Amount: "11.00", Subtotal: &subtotal, TaxAmount: "1.00", Total: &total}, true},
		{"total minus tax", WaffoPancakeWebhookData{Total: &total, TaxAmount: "1.00"}, true},
		{"required amount", WaffoPancakeWebhookData{Amount: "10.00", TaxAmount: "0.00"}, true},
		{"total alone does not satisfy price", WaffoPancakeWebhookData{Total: &shortTotal, TaxAmount: "1.00"}, false},
		{"invalid amount", WaffoPancakeWebhookData{Amount: "not money"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.match, matchesWaffoPancakePrice(tc.data, 10))
		})
	}
}
