package core

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Scritto is the whole app behind the screens: one per profile folder.
type Scritto struct {
	// savedMessages are the saved copies of every message, in the vault folder.
	savedMessages *savedMessageFiles
	// screens is read by the window and the background readers, side by side; changes is the one
	// connection that writes, for actions and sync, so the screens never wait for a long sync write.
	screens *sql.DB
	changes *sql.DB
	secrets Secrets
	// changeNumber goes up whenever anything changes; the window waits on it to read its screens
	// again. userChangeNumber goes up whenever the person changes something; the account loops,
	// calendars, outbox and MCP switch wait on it, and each first checks whether there is work for it.
	changeNumber     *changeCounter
	userChangeNumber *changeCounter
	// newMailRequests goes up each time the person asks for new mail, so a long sync of a
	// big folder stops for a moment and fetches the inbox first; accountNewMailRequests goes
	// up for one account when the person asks for its new mail only.
	newMailRequests        atomic.Uint32
	accountNewMailRequests sync.Map

	lock sync.Mutex
	// connectionTokensLock lets one renewal of a signed-in connection's tokens happen at a time: GitHub
	// and Linear take back the refresh token once it's used, so two renewals at once lose the sign-in.
	connectionTokensLock sync.Mutex
	// syncingAccounts are the accounts with a sync loop, once syncing started (nil before).
	syncingAccounts map[string]bool
	// accessTokens are the fresh access tokens of accounts that signed in in the browser, by account.
	accessTokens map[string]FreshToken
	// syncContext is the one StartSyncing was given: account loops added later stop with it too.
	syncContext context.Context
	// syncingNow are accounts in the middle of a sync pass, for the sidebar.
	syncingNow            map[string]bool
	browserSignIn         *SignInInProgress
	draftsToShow          []string
	mcpKeyFile            string
	connectsInstalledApps bool
	mcpListeningSince     *int64
	mcpServerProblem      string
	// mcpPort is where the MCP server listens; tests use another, as Scritto may be open.
	mcpPort       int
	licenceServer string
	// computer is how the licence server knows this computer; see thisComputer.
	computer string
	// bundleModelAddress is where the bundle model downloads from; empty doesn't use it (tests).
	bundleModelAddress string
	bundleModelStatus  string
	fixedTime          *time.Time
}

// OpenScritto opens (or makes) the profile in profileFolder.
func OpenScritto(profileFolder string) (*Scritto, error) {
	if err := os.MkdirAll(profileFolder, 0o755); err != nil {
		return nil, err
	}
	databaseFile := filepath.Join(profileFolder, "scritto.sqlite")
	changes, err := openDatabase(databaseFile)
	if err != nil {
		return nil, err
	}
	if err := bringSchemaUpToDate(changes); err != nil {
		return nil, err
	}
	if err := markDraftsStillBeingSent(changes); err != nil {
		return nil, err
	}
	screens, err := openDatabase(databaseFile)
	if err != nil {
		return nil, err
	}
	screens.SetMaxOpenConns(4)
	computer, err := thisComputer(changes)
	if err != nil {
		return nil, err
	}
	return &Scritto{
		savedMessages:     newSavedMessageFiles(filepath.Join(profileFolder, "messages")),
		screens:           screens,
		changes:           changes,
		secrets:           newKeychainSecrets(profileFolder),
		changeNumber:      newChangeCounter(),
		userChangeNumber:  newChangeCounter(),
		syncingNow:        map[string]bool{},
		accessTokens:      map[string]FreshToken{},
		licenceServer:     licenceServer,
		computer:          computer,
		bundleModelStatus: "Downloads in the background, 135 MB",
		mcpPort:           standardMCPPort,
	}, nil
}

func (scritto *Scritto) now() time.Time {
	if scritto.fixedTime != nil {
		return *scritto.fixedTime
	}
	return time.Now()
}

func (scritto *Scritto) announceChange() {
	scritto.changeNumber.increase()
}

// announceChangeByPerson also wakes the sync loops, which send what the person changed.
func (scritto *Scritto) announceChangeByPerson() {
	scritto.userChangeNumber.increase()
	scritto.announceChange()
}

// LatestChangeNumber is the number to pass to WaitUntilSomethingChanges.
func (scritto *Scritto) LatestChangeNumber() uint32 {
	return scritto.changeNumber.current()
}
