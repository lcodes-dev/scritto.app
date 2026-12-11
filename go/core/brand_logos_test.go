package core

import "testing"

func TestTheLogoAddressIsReadFromABIMIRecord(t *testing.T) {
	address, _ := logoAddressInBIMIRecord("v=BIMI1; l=https://shop.example/logo.svg; a=https://shop.example/vmc.pem")
	expectEqual(t, address, "https://shop.example/logo.svg")
}

func TestRecordsWithoutASecureLogoAddressHaveNoLogo(t *testing.T) {
	for _, record := range []string{"v=BIMI1; l=", "v=BIMI1; l=http://shop.example/logo.svg", "v=spf1 -all"} {
		if _, found := logoAddressInBIMIRecord(record); found {
			t.Error(record)
		}
	}
}
