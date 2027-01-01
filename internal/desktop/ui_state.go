package desktop

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/config"
)

// RecentVisit is one route the user opened, with the stock code when the
// route is a stock's detail or K-line page.
type RecentVisit struct {
	Route string    `json:"route"`
	Code  string    `json:"code,omitempty"`
	At    time.Time `json:"at"`
}

// UIState is the small piece of window state the desktop keeps between
// runs: the recent visits, which 个股浏览历史 lists and the command palette
// offers.
type UIState struct {
	Version int           `json:"version"`
	Visits  []RecentVisit `json:"visits"`
}

const (
	uiStateVersion = 1
	// maxRecentVisits is how many visits are kept: enough for the browsing
	// history of a few sessions, few enough that the file stays small.
	maxRecentVisits = 50
	// paletteRecentMax is how many of them the command palette offers: a
	// palette of fifty rows would bury the routes under them.
	paletteRecentMax = 10
	uiStateFileName  = "ui-state.json"
)

// uiStatePathOverride lets tests point the state at a temporary directory
// without touching the user's ~/.tongstock.
var uiStatePathOverride string

func init() {
	shell.SetRecentRecorder(recordRecentVisit)
}

// uiStatePath returns the path of the state file in the config directory.
func uiStatePath() string {
	if uiStatePathOverride != "" {
		return uiStatePathOverride
	}
	return filepath.Join(config.HomeDir(), uiStateFileName)
}

// readUIState reads the state file. A missing file is normal; a damaged
// file is reported to the caller and treated as empty state.
func readUIState() (UIState, error) {
	data, err := os.ReadFile(uiStatePath())
	if err != nil {
		if os.IsNotExist(err) {
			return UIState{Version: uiStateVersion}, nil
		}
		return UIState{}, err
	}
	var state UIState
	if err := json.Unmarshal(data, &state); err != nil {
		return UIState{}, err
	}
	return state, nil
}

// writeUIState writes the state with a temporary file and a rename, so a
// crash never leaves a half-written state behind.
func writeUIState(state UIState) error {
	path := uiStatePath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ui-state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if err := json.NewEncoder(tmp).Encode(state); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// loadUIState reads the state for the UI. A read failure is logged and
// degrades to empty state; it never stops a route or the palette.
func loadUIState() UIState {
	state, err := readUIState()
	if err != nil {
		log.Printf("读取 ui-state 失败，按空状态继续：%v", err)
		return UIState{Version: uiStateVersion}
	}
	return state
}

// saveUIState writes the state for the UI. Write failures are logged only.
func saveUIState(state UIState) {
	if err := writeUIState(state); err != nil {
		log.Printf("写入 ui-state 失败，忽略：%v", err)
	}
}

// recentVisits returns the recent visits, newest first, at most
// maxRecentVisits of them.
func recentVisits() []RecentVisit {
	visits := loadUIState().Visits
	if len(visits) > maxRecentVisits {
		visits = visits[:maxRecentVisits]
	}
	return visits
}

// recordRecentVisit puts a route at the head of the recent visits. The
// same route and code is moved rather than duplicated.
func recordRecentVisit(route, code string) {
	if route == "" {
		return
	}
	state := loadUIState()
	visits := make([]RecentVisit, 0, len(state.Visits)+1)
	visit := RecentVisit{Route: route, Code: code, At: time.Now()}
	for _, old := range state.Visits {
		if old.Route == route && old.Code == code {
			continue
		}
		visits = append(visits, old)
		if len(visits) == maxRecentVisits-1 {
			break
		}
	}
	visits = append([]RecentVisit{visit}, visits...)
	saveUIState(UIState{Version: uiStateVersion, Visits: visits})
}
