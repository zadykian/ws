package values

// Default returns each key's default value.
func Default() Values {
	return Values{
		Base:    Base{Locale: "en_US.UTF-8", Swappiness: 10, NightlyUpgrades: true},
		Docker:  Docker{BridgeIP: "172.17.0.1", BridgePrefixLength: 16, AddressPool: "172.16.0.0/12"},
		Ikeward: IkewardGuest{},
		Zed:     Zed{Nofile: 65536},
	}
}
