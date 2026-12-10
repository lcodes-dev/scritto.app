package core

// Scritto opens for 7 days of trial, then needs a licence. Licences are sold
// on Creem, which gives the buyer a licence key. Scritto's licence server
// (scritto.app, which holds the Creem API key that can't ship in the app)
// turns the key, or a request for the trial, into a licence code for this
// computer, which is then checked here without any server. A code is what it
// allows and an Ed25519 signature of it:
// "<text in base64url>.<signature in base64url>". The text is JSON
// {"for", "computer"?, "until"?}; plain text (codes made by hand) is for any
// computer, for ever.
//
// Release builds (-X scritto/core.buildKind=release) check against the public key
// given at build time (licencePublicKey); without one, no code works. Other builds
// use a test key, whose codes only open those builds.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// Set at build time with -ldflags "-X scritto/core.<name>=...".
var (
	buildKind        = "debug"
	licencePublicKey = ""
	// buyAddress is the page on scritto.app that opens Creem's checkout.
	buyAddress = "https://scritto.app/buy"
	// licenceServer is Scritto's licence server. For development, run server/ locally and build
	// with -X scritto/core.licenceServer=http://localhost:8000.
	licenceServer = "https://scritto.app"
)

// testSeed is the test key's seed; its codes open debug builds only.
var testSeed = bytes.Repeat([]byte{7}, 32)

const dayInSeconds = 24 * 60 * 60

var licenceBase64 = base64.RawURLEncoding

type LicenceScreen struct {
	// IsLicensed: bought, or in the trial.
	IsLicensed bool `json:"isLicensed"`
	// LicensedTo is the licence key or address the licence was made for; empty in the trial.
	LicensedTo    string `json:"licensedTo"`
	TrialDaysLeft *int   `json:"trialDaysLeft"`
	HasTrialEnded bool   `json:"hasTrialEnded"`
	BuyAddress    string `json:"buyAddress"`
}

// licenceGrant is what a code allows.
type licenceGrant struct {
	ForWhom  string `json:"for"`
	Computer string `json:"computer"`
	// Until is Unix time; 0 is for ever.
	Until int64 `json:"until"`
}

func (grant licenceGrant) isTrial() bool {
	return grant.Until != 0
}

func readLicenceScreen(runner sqlRunner, now int64, computer string) (LicenceScreen, error) {
	screen := LicenceScreen{BuyAddress: buyAddress}
	code, _, err := readSettingText(runner, "licence_code")
	if err != nil {
		return screen, err
	}
	grant, err := checkLicenceCode(code, computer)
	if err != nil {
		return screen, nil
	}
	if !grant.isTrial() {
		screen.IsLicensed = true
		screen.LicensedTo = grant.ForWhom
		return screen, nil
	}
	// Turning the clock back doesn't give the trial more days.
	latestTimeSeen, err := latestTimeSeen(runner)
	if err != nil {
		return screen, err
	}
	latestTimeSeen = max(latestTimeSeen, now)
	if latestTimeSeen >= grant.Until {
		screen.HasTrialEnded = true
	} else {
		screen.IsLicensed = true
		daysLeft := int((grant.Until - latestTimeSeen + dayInSeconds - 1) / dayInSeconds)
		screen.TrialDaysLeft = &daysLeft
	}
	return screen, nil
}

func rememberTimeSeen(runner sqlRunner, now int64) error {
	latest, err := latestTimeSeen(runner)
	if err != nil || now <= latest {
		return err
	}
	return saveSettingText(runner, "latest_time_seen", strconv.FormatInt(now, 10))
}

func latestTimeSeen(runner sqlRunner) (int64, error) {
	text, _, err := readSettingText(runner, "latest_time_seen")
	if err != nil {
		return 0, err
	}
	seen, _ := strconv.ParseInt(text, 10, 64)
	return seen, nil
}

// enterLicenceCode keeps the code if it is right for this computer.
func enterLicenceCode(runner sqlRunner, code string, computer string) error {
	code = strings.TrimSpace(code)
	if _, err := checkLicenceCode(code, computer); err != nil {
		return err
	}
	return saveSettingText(runner, "licence_code", code)
}

// isLicenceCode: codes have a dot between their two parts; Creem's licence keys have none.
func isLicenceCode(typed string) bool {
	return strings.Contains(typed, ".")
}

// activateLicenceKey activates the Creem licence key for this computer and returns its licence code.
func activateLicenceKey(ctx context.Context, licenceServer string, key string, computerName string, computer string) (string, error) {
	return askLicenceServer(ctx, licenceServer+"/api/activate-licence",
		map[string]string{"key": key, "instance_name": computerName, "computer": computer})
}

// startTrial returns the trial's code for this computer. The server gives each computer
// one trial, so asking again returns the same days.
func startTrial(ctx context.Context, licenceServer string, computer string) (string, error) {
	return askLicenceServer(ctx, licenceServer+"/api/start-trial", map[string]string{"computer": computer})
}

func askLicenceServer(ctx context.Context, address string, request map[string]string) (string, error) {
	body, _ := json.Marshal(request)
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	answer, err := http.DefaultClient.Do(httpRequest)
	if err != nil {
		return "", errors.New("Scritto couldn't reach its licence server. Check the connection and try again.")
	}
	defer answer.Body.Close()
	var answerBody struct {
		Message *string `json:"message"`
		Code    *string `json:"code"`
	}
	json.NewDecoder(answer.Body).Decode(&answerBody)
	if answer.StatusCode < 200 || answer.StatusCode > 299 {
		if answerBody.Message != nil {
			return "", errors.New(*answerBody.Message)
		}
		return "", errors.New("This licence key isn't right. Please copy it again from your email.")
	}
	if answerBody.Code == nil {
		return "", errors.New("The licence server gave no licence code.")
	}
	return *answerBody.Code, nil
}

func checkLicenceCode(code string, computer string) (licenceGrant, error) {
	wrongCode := errors.New("This licence key isn't right. Please copy it again from your email.")
	encodedText, encodedSignature, found := strings.Cut(code, ".")
	if !found {
		return licenceGrant{}, wrongCode
	}
	text, err := licenceBase64.DecodeString(encodedText)
	if err != nil {
		return licenceGrant{}, wrongCode
	}
	signature, err := licenceBase64.DecodeString(encodedSignature)
	if err != nil {
		return licenceGrant{}, wrongCode
	}
	publicKey := licenceCheckingKey()
	if publicKey == nil {
		return licenceGrant{}, errors.New("This copy of Scritto was built without a licence key, so no code works in it.")
	}
	if !ed25519.Verify(publicKey, text, signature) {
		return licenceGrant{}, wrongCode
	}
	grant := licenceGrant{ForWhom: string(text)}
	if bytes.HasPrefix(text, []byte("{")) {
		grant = licenceGrant{}
		if err := json.Unmarshal(text, &grant); err != nil {
			return licenceGrant{}, wrongCode
		}
	}
	if grant.Computer != "" && grant.Computer != computer {
		return licenceGrant{}, errors.New("This licence code was made for another computer. Type your licence key instead.")
	}
	return grant, nil
}

func licenceCheckingKey() ed25519.PublicKey {
	if buildKind != "release" {
		return ed25519.NewKeyFromSeed(testSeed).Public().(ed25519.PublicKey)
	}
	publicKey, err := licenceBase64.DecodeString(licencePublicKey)
	if err != nil || len(publicKey) != ed25519.PublicKeySize {
		return nil
	}
	return publicKey
}

// makeLicenceCode is a code for text, signed with the key whose seed is seed.
func makeLicenceCode(seed []byte, text string) (string, error) {
	if len(seed) != ed25519.SeedSize {
		return "", errors.New("That isn't a signing key.")
	}
	signature := ed25519.Sign(ed25519.NewKeyFromSeed(seed), []byte(text))
	return licenceBase64.EncodeToString([]byte(text)) + "." + licenceBase64.EncodeToString(signature), nil
}

// thisComputer names this computer to the licence server without saying anything about
// it: a hash of the id the system gives the hardware (the Mac's platform UUID,
// Linux's machine-id). Without one, a random id kept in the settings.
func thisComputer(runner sqlRunner) (string, error) {
	hardwareID := ""
	if runtime.GOOS == "darwin" {
		if output, err := exec.Command("ioreg", "-rd1", "-c", "IOPlatformExpertDevice").Output(); err == nil {
			for _, line := range strings.Split(string(output), "\n") {
				if strings.Contains(line, `"IOPlatformUUID"`) {
					parts := strings.Split(line, `"`)
					if len(parts) >= 2 {
						hardwareID = parts[len(parts)-2]
					}
					break
				}
			}
		}
	} else {
		for _, path := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
			if id, err := os.ReadFile(path); err == nil {
				hardwareID = strings.TrimSpace(string(id))
				break
			}
		}
	}
	if hardwareID == "" {
		id, found, err := readSettingText(runner, "random_computer_id")
		if err != nil {
			return "", err
		}
		if !found {
			random := make([]byte, 16)
			rand.Read(random)
			id = licenceBase64.EncodeToString(random)
			if err := saveSettingText(runner, "random_computer_id", id); err != nil {
				return "", err
			}
		}
		hardwareID = id
	}
	hash := sha256.Sum256([]byte("scritto computer " + hardwareID))
	return licenceBase64.EncodeToString(hash[:18]), nil
}
