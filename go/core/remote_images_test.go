package core

import (
	"net/netip"
	"slices"
	"testing"
)

func TestOnlyAddressesOnThePublicInternetAreAllowed(t *testing.T) {
	for _, public := range []string{"93.184.215.14", "2606:4700::1111", "::ffff:8.8.8.8"} {
		if !isOnThePublicInternet(netip.MustParseAddr(public)) {
			t.Error(public)
		}
	}
	for _, private := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.10", "172.16.0.1", "169.254.169.254",
		"100.100.1.1", "0.0.0.0", "::1", "fd00::1", "fe80::1", "::ffff:192.168.1.1"} {
		if isOnThePublicInternet(netip.MustParseAddr(private)) {
			t.Error(private)
		}
	}
}

func TestRemoteImageAddressesAreFoundOnceEach(t *testing.T) {
	html := `<img src="https://a.example/1.png"><td background="http://b.example/bg.jpg"><img src="https://a.example/1.png"><img src="data:image/png;base64,AA">`
	got := remoteImageAddresses(html)
	if !slices.Equal(got, []string{"https://a.example/1.png", "http://b.example/bg.jpg"}) {
		t.Error(got)
	}
}

func TestImagesOnTheLocalNetworkAreNeverFetched(t *testing.T) {
	html := `<img src="http://127.0.0.1:9/tracker.png"><img src="http://localhost:9/a.png">`
	expectEqual(t, putRemoteImagesInHTML(html), html)
}
