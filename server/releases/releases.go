// Package releases reads the newest Scritto release from its public GitHub
// repository, for the download pages.
package releases

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/httpclient"
)

type Release struct {
	Version       string
	PageAddress   string
	MacDownload   Download
	LinuxAppImage Download
}

type Download struct {
	FileName    string
	Address     string
	SizeInBytes int64
}

func (download Download) Size() string {
	return fmt.Sprintf("%.0f MB", float64(download.SizeInBytes)/1_000_000)
}

type gitHubRelease struct {
	TagName string        `json:"tag_name"`
	HTMLURL string        `json:"html_url"`
	Assets  []gitHubAsset `json:"assets"`
}

type gitHubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// Newest returns the newest release, read from GitHub at most every ten
// minutes. Without one, the downloads point at the repository's releases page.
func Newest(ctx context.Context, repository string) Release {
	releasesPage := "https://github.com/" + repository + "/releases/latest"
	release, err := cache.Remember(ctx, "newest-release", 10*time.Minute, func(ctx context.Context) (Release, error) {
		newest, err := httpclient.AcceptJSON().EnsureSuccessful().
			GetJSON[gitHubRelease](ctx, "https://api.github.com/repos/"+repository+"/releases/latest")
		if err != nil {
			return Release{}, err
		}
		return Release{
			Version:       strings.TrimPrefix(newest.TagName, "v"),
			PageAddress:   newest.HTMLURL,
			MacDownload:   assetEndingWith(newest.Assets, "-mac.zip"),
			LinuxAppImage: assetEndingWith(newest.Assets, ".AppImage"),
		}, nil
	})
	if err != nil {
		fallback := Download{Address: releasesPage}
		return Release{PageAddress: releasesPage, MacDownload: fallback, LinuxAppImage: fallback}
	}
	return release
}

func assetEndingWith(assets []gitHubAsset, ending string) Download {
	for _, asset := range assets {
		if strings.HasSuffix(asset.Name, ending) {
			return Download{FileName: asset.Name, Address: asset.BrowserDownloadURL, SizeInBytes: asset.Size}
		}
	}
	return Download{}
}
