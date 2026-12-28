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
	TagName     string        `json:"tag_name"`
	HTMLURL     string        `json:"html_url"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	PublishedAt time.Time     `json:"published_at"`
	Assets      []gitHubAsset `json:"assets"`
}

func (release gitHubRelease) forDownload() Release {
	return Release{
		Version:       strings.TrimPrefix(release.TagName, "v"),
		PageAddress:   release.HTMLURL,
		MacDownload:   assetEndingWith(release.Assets, "-mac.zip"),
		LinuxAppImage: assetEndingWith(release.Assets, ".AppImage"),
	}
}

type gitHubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// Newest returns the newest release, read from GitHub at most every ten
// minutes. Without one, the downloads point at the repository's releases page.
func Newest(ctx context.Context, repository string) Release {
	release, err := cache.Remember(ctx, "newest-release", 10*time.Minute, func(ctx context.Context) (Release, error) {
		newest, err := read[gitHubRelease](ctx, repository, "/latest")
		return newest.forDownload(), err
	})
	if err != nil {
		return onGitHub("https://github.com/" + repository + "/releases/latest")
	}
	return release
}

// LastBefore returns the last release before a day, which is the one a licence keeps when its updates end on it. When
// it isn't among the newest hundred, or without GitHub, it has no version and points at the list of releases.
func LastBefore(ctx context.Context, repository string, day time.Time) Release {
	releases, _ := cache.Remember(ctx, "releases", 10*time.Minute, func(ctx context.Context) ([]gitHubRelease, error) {
		return read[[]gitHubRelease](ctx, repository, "?per_page=100")
	})
	var last gitHubRelease
	for _, release := range releases {
		if !release.Draft && !release.Prerelease && release.PublishedAt.Before(day) && release.PublishedAt.After(last.PublishedAt) {
			last = release
		}
	}
	if last.TagName == "" {
		return onGitHub("https://github.com/" + repository + "/releases")
	}
	return last.forDownload()
}

func read[T any](ctx context.Context, repository, which string) (T, error) {
	return httpclient.AcceptJSON().EnsureSuccessful().GetJSON[T](ctx, "https://api.github.com/repos/"+repository+"/releases"+which)
}

func onGitHub(address string) Release {
	return Release{PageAddress: address, MacDownload: Download{Address: address}, LinuxAppImage: Download{Address: address}}
}

func assetEndingWith(assets []gitHubAsset, ending string) Download {
	for _, asset := range assets {
		if strings.HasSuffix(asset.Name, ending) {
			return Download{FileName: asset.Name, Address: asset.BrowserDownloadURL, SizeInBytes: asset.Size}
		}
	}
	return Download{}
}
