package core

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

const soldLicenceKey = "SCRT-4F2K-9QX1"

// trialEnd is 2026-12-10 10:00 UTC, when the fake licence server's trials end.
const trialEnd = 1_796_896_800

const nobodyListens = "http://127.0.0.1:9/nobody-listens"

// startFakeLicenceServer answers as Scritto's licence server: a code for the key Creem sold, or
// a trial until trialEnd, each for the computer that asked; a problem for any other key.
func startFakeLicenceServer(t *testing.T) string {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		var asked map[string]string
		json.NewDecoder(request.Body).Decode(&asked)
		var grant map[string]any
		switch {
		case request.URL.Path == "/api/start-trial":
			grant = map[string]any{"for": "trial", "computer": asked["computer"], "until": trialEnd}
		case asked["key"] == soldLicenceKey && asked["instance_name"] != "":
			grant = map[string]any{"for": soldLicenceKey, "computer": asked["computer"]}
		default:
			response.WriteHeader(http.StatusNotFound)
			json.NewEncoder(response).Encode(map[string]string{"message": "This licence key doesn't exist."})
			return
		}
		code := must[string](t)(makeLicenceCode(testSeed, encodeJSON(grant)))
		json.NewEncoder(response).Encode(map[string]string{"code": code})
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func openScrittoFor(t *testing.T, licenceServer string, computer string) *Scritto {
	scritto := must[*Scritto](t)(OpenScritto(filepath.Join(t.TempDir(), "profile")))
	scritto.UseLicenceServer(licenceServer, computer)
	return scritto
}

func TestALicenceKeyBoughtOnCreemIsActivatedOnceAndThenCheckedOffline(t *testing.T) {
	scritto := openScrittoFor(t, startFakeLicenceServer(t), "computer-1")

	err := scritto.EnterLicence(context.Background(), "WRONG-KEY")
	expectEqual(t, err.Error(), "This licence key doesn't exist.")
	expectEqual(t, must[LicenceScreen](t)(scritto.ReadLicenceScreen()).IsLicensed, false)

	if err := scritto.EnterLicence(context.Background(), "  "+soldLicenceKey+"\n"); err != nil {
		t.Fatal(err)
	}
	screen := must[LicenceScreen](t)(scritto.ReadLicenceScreen())
	expectEqual(t, screen.IsLicensed, true)
	expectEqual(t, screen.LicensedTo, soldLicenceKey)
	expectEqual(t, screen.TrialDaysLeft == nil, true)
}

func TestALicenceCodeFromAnotherComputerDoesNotOpenScritto(t *testing.T) {
	scritto := openScrittoFor(t, nobodyListens, "computer-2")
	code := must[string](t)(makeLicenceCode(testSeed, encodeJSON(map[string]string{"for": soldLicenceKey, "computer": "computer-1"})))

	err := scritto.EnterLicence(context.Background(), code)
	expectEqual(t, err.Error(), "This licence code was made for another computer. Type your licence key instead.")
	expectEqual(t, must[LicenceScreen](t)(scritto.ReadLicenceScreen()).IsLicensed, false)
}

func TestALicenceCodeMadeByHandWorksWithoutTheLicenceServer(t *testing.T) {
	scritto := openScrittoFor(t, nobodyListens, "computer-1")
	code := must[string](t)(makeLicenceCode(testSeed, "anna@example.com"))
	if err := scritto.EnterLicence(context.Background(), code); err != nil {
		t.Fatal(err)
	}
	expectEqual(t, must[LicenceScreen](t)(scritto.ReadLicenceScreen()).LicensedTo, "anna@example.com")
}

func TestTheTrialOpensScrittoForSevenDaysAndTurningTheClockBackDoesNotExtendIt(t *testing.T) {
	scritto := openScrittoFor(t, startFakeLicenceServer(t), "computer-1")
	at := func(text string) time.Time { return must[time.Time](t)(time.Parse(time.RFC3339, text)) }

	scritto.PretendTheTimeIs(at("2026-12-03T10:00:00Z"))
	if err := scritto.StartTrial(context.Background()); err != nil {
		t.Fatal(err)
	}
	screen := must[LicenceScreen](t)(scritto.ReadLicenceScreen())
	expectEqual(t, screen.IsLicensed, true)
	expectEqual(t, *screen.TrialDaysLeft, 7)

	scritto.PretendTheTimeIs(at("2026-12-09T12:00:00Z"))
	expectEqual(t, *must[LicenceScreen](t)(scritto.ReadLicenceScreen()).TrialDaysLeft, 1)

	scritto.PretendTheTimeIs(at("2026-12-10T10:00:00Z"))
	screen = must[LicenceScreen](t)(scritto.ReadLicenceScreen())
	expectEqual(t, screen.IsLicensed, false)
	expectEqual(t, screen.HasTrialEnded, true)

	scritto.PretendTheTimeIs(at("2026-12-04T10:00:00Z"))
	expectEqual(t, must[LicenceScreen](t)(scritto.ReadLicenceScreen()).HasTrialEnded, true)

	if err := scritto.EnterLicence(context.Background(), soldLicenceKey); err != nil {
		t.Fatal(err)
	}
	screen = must[LicenceScreen](t)(scritto.ReadLicenceScreen())
	expectEqual(t, screen.IsLicensed, true)
	expectEqual(t, screen.HasTrialEnded, false)
}

func TestTheBundleModelStartsDownloadingAsSoonAsScrittoIsLicensed(t *testing.T) {
	modelServer := must[net.Listener](t)(net.Listen("tcp", "127.0.0.1:0"))
	defer modelServer.Close()
	requests := make(chan struct{}, 1)
	go func() {
		if connection, err := modelServer.Accept(); err == nil {
			connection.Close()
			requests <- struct{}{}
		}
	}()
	scritto := openScrittoFor(t, nobodyListens, "computer-1")
	scritto.UseTheBundleModelFrom("http://" + modelServer.Addr().String())
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if err := scritto.StartSyncing(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case <-requests:
		t.Fatal("something was downloaded before the licence")
	case <-time.After(500 * time.Millisecond):
	}
	code := must[string](t)(makeLicenceCode(testSeed, "anna@example.com"))
	if err := scritto.EnterLicence(context.Background(), code); err != nil {
		t.Fatal(err)
	}
	select {
	case <-requests:
	case <-time.After(5 * time.Second):
		t.Fatal("the download didn't start after the licence")
	}
}
