package claude

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/ubuntu/values"
)

func TestMarketplacesPartsOfAnEmptyListAreNone(t *testing.T) {
	var v values.Values
	if parts := MarketplacesParts(v, account.Account{}, effecttest.NewMachine(), nil, nil); parts != nil {
		t.Errorf("parts = %v, want none", parts)
	}
	v.Claude.Marketplaces = []values.Marketplace{acme}
	if parts := MarketplacesParts(v, account.Account{}, effecttest.NewMachine(), nil, nil); len(parts) != 1 {
		t.Errorf("parts = %v, want the marketplaces", parts)
	}
}
