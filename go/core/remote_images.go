package core

// Images on other websites are only fetched when the person asks, and only
// from the public internet, so an email can neither track opening nor reach
// devices on the home or office network.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	mostImagesPerEmail  = 60
	largestImageInBytes = 5_000_000
)

const imagesFetchedAtOnce = 6

var remoteAddressStarts = []string{`src="http`, `background="http`}

func hasRemoteImages(html string) bool {
	html = strings.ToLower(html)
	for _, start := range []string{`src="http`, `src='http`, `src=http`, `url(http`, `url('http`, `url("http`} {
		if strings.Contains(html, start) {
			return true
		}
	}
	return false
}

// putRemoteImagesInHTML replaces the addresses of remote images in safe HTML
// with the images themselves. Images that can't be fetched stay blocked.
func putRemoteImagesInHTML(safeHTML string) string {
	addresses := remoteImageAddresses(safeHTML)
	client := publicInternetClient()
	images := make([]string, len(addresses))
	fetchingNow := make(chan struct{}, imagesFetchedAtOnce)
	var waitGroup sync.WaitGroup
	for index, address := range addresses {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			fetchingNow <- struct{}{}
			defer func() { <-fetchingNow }()
			if image, err := fetchImage(client, address); err == nil {
				images[index] = image
			}
		}()
	}
	waitGroup.Wait()
	html := safeHTML
	for index, address := range addresses {
		if images[index] != "" {
			html = strings.ReplaceAll(html, `"`+address+`"`, `"`+images[index]+`"`)
		}
	}
	return html
}

func remoteImageAddresses(safeHTML string) []string {
	var addresses []string
	for _, start := range remoteAddressStarts {
		rest := safeHTML
		offset := 0
		for {
			position := strings.Index(rest[offset:], start)
			if position < 0 {
				break
			}
			addressStart := offset + position + len(start) - len("http")
			length := strings.IndexByte(rest[addressStart:], '"')
			offset = offset + position + len(start)
			if length < 0 {
				continue
			}
			address := rest[addressStart : addressStart+length]
			if !containsString(addresses, address) {
				addresses = append(addresses, address)
			}
		}
	}
	if len(addresses) > mostImagesPerEmail {
		addresses = addresses[:mostImagesPerEmail]
	}
	return addresses
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func fetchImage(client *http.Client, escapedAddress string) (string, error) {
	address := strings.ReplaceAll(escapedAddress, "&amp;", "&")
	response, err := client.Get(address)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return "", fmt.Errorf("status %d", response.StatusCode)
	}
	contentType := response.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/") {
		return "", fmt.Errorf("not an image: %s", contentType)
	}
	image, err := readAtMost(response.Body, largestImageInBytes)
	if err != nil {
		return "", err
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(image), nil
}

func readAtMost(body io.Reader, largest int) ([]byte, error) {
	contents, err := io.ReadAll(io.LimitReader(body, int64(largest)+1))
	if err != nil {
		return nil, err
	}
	if len(contents) > largest {
		return nil, errors.New("too large")
	}
	return contents, nil
}

// publicInternetClient only connects to addresses on the public internet,
// whatever a name or a redirect resolves to.
func publicInternetClient() *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network string, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
			for _, ip := range ips {
				if isOnThePublicInternet(ip) {
					return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				}
			}
			return nil, fmt.Errorf("%s is not on the public internet", host)
		},
		TLSHandshakeTimeout: 15 * time.Second,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   15 * time.Second,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

func isOnThePublicInternet(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Is4() {
		octets := ip.As4()
		isSharedByProviders := octets[0] == 100 && octets[1] >= 64 && octets[1] < 128
		isReserved := octets[0] == 0 || octets[0] >= 240
		isDocumentation := (octets[0] == 192 && octets[1] == 0 && octets[2] == 2) ||
			(octets[0] == 198 && octets[1] == 51 && octets[2] == 100) ||
			(octets[0] == 203 && octets[1] == 0 && octets[2] == 113)
		return !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() ||
			isSharedByProviders || isReserved || isDocumentation)
	}
	return !(ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}
