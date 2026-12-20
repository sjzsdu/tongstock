package desktop

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/pkg/config"
)

// fakeSettings is the settings service of the 配置 page: it holds the
// configuration and says what the user typed. It reads the key state from the
// environment, the way the facade does.
type fakeSettings struct {
	view      SettingsView
	savedView *SettingsView
	issues    []ConfigIssue
	saved     []SettingsInput
}

func (f *fakeSettings) Settings() (SettingsView, error) { return f.view, nil }

func (f *fakeSettings) KeyPresent(env string) bool { return os.Getenv(strings.TrimSpace(env)) != "" }

func (f *fakeSettings) CheckSettings(SettingsInput) (SettingsResult, error) {
	return SettingsResult{View: f.view, Issues: f.issues}, nil
}

func (f *fakeSettings) SaveSettings(in SettingsInput) (SettingsResult, error) {
	// The facade does not write a configuration that does not pass.
	if len(f.issues) > 0 {
		return SettingsResult{View: f.view, Issues: f.issues}, nil
	}
	f.saved = append(f.saved, in)
	if f.savedView != nil {
		// A facade answers with the configuration as it is now, which is
		// not always what the page handed it.
		return SettingsResult{View: *f.savedView, Saved: true}, nil
	}
	return SettingsResult{View: f.view, Saved: true}, nil
}

// sampleSettingsView is the configuration the page shows.
func sampleSettingsView() SettingsView {
	return SettingsView{
		AgentEnabled:   true,
		Provider:       "deepseek",
		BaseURL:        "https://api.deepseek.com/v1",
		Model:          "deepseek-chat",
		APIKeyEnv:      "DEEPSEEK_API_KEY",
		APIKeySet:      true,
		Timeout:        "60s",
		MaxTokens:      "4096",
		Streaming:      true,
		Session:        "research",
		TDXHosts:       "124.71.187.122:7709, 122.51.120.217:7709",
		DatabaseDriver: "sqlite3",
		DatabaseDSN:    "/tmp/tongstock/tongstock.db",
		CacheBackend:   "sqlite",
		CacheDir:       "/tmp/tongstock/cache",
		ConfigPath:     "/tmp/tongstock/config.yaml",
	}
}

// TestTheSettingsPageShowsTheSecretOnlyAsItsName checks that the page says
// the name of the environment variable that holds the key, and whether it is
// set — and never the key itself.
func TestTheSettingsPageShowsTheSecretOnlyAsItsName(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "super-secret-value")
	svc := &fakeSettings{view: sampleSettingsView()}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("DEEPSEEK_API_KEY") {
		t.Fatalf("the page does not name the environment variable; texts %q", tt.Texts())
	}
	if !tt.HasText("已设置") {
		t.Fatalf("the page does not say the variable is set; texts %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "super-secret-value") {
			t.Fatalf("the secret is on the page: %q", text)
		}
	}
	if !tt.HasText("修改需重启") {
		t.Fatalf("the read-only rows are not marked; texts %q", tt.Texts())
	}
	for _, label := range []string{"Provider", "模型", "Base URL", "请求超时", "最大 Token", "会话", "主机"} {
		if !tt.HasText(label) {
			t.Fatalf("the page has no %q field; texts %q", label, tt.Texts())
		}
	}
}

// TestTheSettingsPageFollowsTheKeyEnvironmentItIsTyped checks that the key
// line is about the variable named in the input right now, not the one the
// page was built with: renaming it updates what the page says.
func TestTheSettingsPageFollowsTheKeyEnvironmentItIsTyped(t *testing.T) {
	t.Setenv("TONGSTOCK_TYPED_KEY", "typed-secret")
	view := sampleSettingsView()
	view.APIKeyEnv = ""
	view.APIKeySet = false
	svc := &fakeSettings{view: view}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("API Key 环境变量：未填写") {
		t.Fatalf("the page does not say the variable is unnamed; texts %q", tt.Texts())
	}
	if err := tt.Focus("API Key 环境变量"); err != nil {
		t.Fatal(err)
	}
	tt.Type("TONGSTOCK_TYPED_KEY")
	settle(tt)

	if !tt.HasText("API Key 环境变量 TONGSTOCK_TYPED_KEY：已设置") {
		t.Fatalf("the key line does not follow the input; texts %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "typed-secret") {
			t.Fatalf("the secret is on the page: %q", text)
		}
	}
}

// TestTheSettingsPageShowsTheViewTheSaveReturned checks that the page takes
// the configuration a save returned, so the read-only rows and the key line
// describe what was written rather than what the page was built with.
func TestTheSettingsPageShowsTheViewTheSaveReturned(t *testing.T) {
	t.Setenv("TONGSTOCK_SAVED_KEY", "saved-secret")
	saved := sampleSettingsView()
	saved.APIKeyEnv = "TONGSTOCK_SAVED_KEY"
	saved.APIKeySet = true
	saved.CacheDir = "/tmp/tongstock/after-save"
	svc := &fakeSettings{view: sampleSettingsView(), savedView: &saved}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("API Key 环境变量 TONGSTOCK_SAVED_KEY：已设置") {
		t.Fatalf("the key line keeps the view of the first build; texts %q", tt.Texts())
	}
	if !tt.HasText("/tmp/tongstock/after-save") {
		t.Fatalf("the read-only rows keep the view of the first build; texts %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "saved-secret") {
			t.Fatalf("the secret is on the page: %q", text)
		}
	}
}

// TestTheFacadeSaysWhetherTheKeyIsSetWithoutReadingIt checks the facade's
// answer to the key question: a boolean, for the variable named, and nothing
// of the value.
func TestTheFacadeSaysWhetherTheKeyIsSetWithoutReadingIt(t *testing.T) {
	t.Setenv("TONGSTOCK_PRESENT_KEY", "facade-secret")
	facade := newCacheOnlyFacade(t, nil)

	if !facade.KeyPresent("TONGSTOCK_PRESENT_KEY") {
		t.Fatal("KeyPresent says a set variable is missing")
	}
	if facade.KeyPresent("TONGSTOCK_MISSING_KEY") {
		t.Fatal("KeyPresent says a missing variable is set")
	}
	if facade.KeyPresent("") || facade.KeyPresent("   ") {
		t.Fatal("KeyPresent says the unnamed variable is set")
	}
}

// TestTheSettingsPageSaysWhatIsWrongWithTheConfiguration checks that the
// check tells the user what is wrong, in Chinese.
func TestTheSettingsPageSaysWhatIsWrongWithTheConfiguration(t *testing.T) {
	svc := &fakeSettings{
		view:   sampleSettingsView(),
		issues: []ConfigIssue{{Field: "base_url", Message: "Agent Base URL 不是合法的 http(s) 地址：ftp://x"}},
	}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("检查配置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	// The answer of a check is a table at the end of the page: in a
	// short window it is under the fold until the body scrolls to it,
	// and a table only lays out the rows the window shows.
	scrollUntilShown(t, tt, "不是合法的 http(s) 地址", 800)
	if !tt.HasText("不是合法的 http(s) 地址") {
		t.Fatalf("the page does not say what is wrong; texts %q", tt.Texts())
	}
}

// scrollUntilShown scrolls the body of a page until what the test asks
// for is on it: a table only lays out the rows the window shows, so a row
// below the fold is not on the page at all until the body scrolls to it.
func scrollUntilShown(t *testing.T, tt *ui.Tester, want string, height float32) {
	t.Helper()
	for i := 0; i < 40; i++ {
		if tt.HasText(want) {
			return
		}
		tt.Scroll(ui.Point{X: 480, Y: height / 2}, 0, 400)
		settle(tt)
	}
	t.Fatalf("cannot reach %q in the window; texts %q", want, tt.Texts())
}

// TestTheSettingsPageDoesNotSaveWhatDoesNotPass checks that a configuration
// with a problem is not written.
func TestTheSettingsPageDoesNotSaveWhatDoesNotPass(t *testing.T) {
	svc := &fakeSettings{
		view:   sampleSettingsView(),
		issues: []ConfigIssue{{Field: "timeout", Message: "请求超时不是合法时长：60"}},
	}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(svc.saved) != 0 {
		t.Fatalf("the page saved %v, want nothing", svc.saved)
	}
	if !tt.HasText("未保存") {
		t.Fatalf("the page does not say it did not save; texts %q", tt.Texts())
	}
}

// TestTheSettingsPageSavesTheConfiguration checks that the page saves what
// the user typed, and says so.
func TestTheSettingsPageSavesTheConfiguration(t *testing.T) {
	svc := &fakeSettings{view: sampleSettingsView()}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(svc.saved) != 1 {
		t.Fatalf("the page saved %v, want one save", svc.saved)
	}
	saved := svc.saved[0]
	if saved.BaseURL != "https://api.deepseek.com/v1" || saved.Model != "deepseek-chat" {
		t.Fatalf("the page saved %+v, want the values of the page", saved)
	}
	if saved.APIKeyEnv != "DEEPSEEK_API_KEY" {
		t.Fatalf("the page saved the key environment %q, want the name only", saved.APIKeyEnv)
	}
	if !tt.HasText("配置已保存") {
		t.Fatalf("the page does not report the save; texts %q", tt.Texts())
	}
}

// TestTheSavedSettingsCanBeReadBack checks the round trip through the real
// facade: what the page saves is what the configuration file holds.
func TestTheSavedSettingsCanBeReadBack(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	facade := newCacheOnlyFacade(t, nil)

	result, err := facade.SaveSettings(SettingsInput{
		AgentEnabled: true,
		Provider:     "deepseek",
		BaseURL:      "https://api.deepseek.com/v1",
		Model:        "deepseek-chat",
		APIKeyEnv:    "DEEPSEEK_API_KEY",
		Timeout:      "60s",
		MaxTokens:    "4096",
		Session:      "research",
		TDXHosts:     "124.71.187.122:7709, 122.51.120.217:7709",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Saved {
		t.Fatalf("the save did not happen: %+v", result.Issues)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Agent.Enabled || cfg.Agent.Provider != "deepseek" || cfg.Agent.Model != "deepseek-chat" {
		t.Fatalf("agent = %+v, want what the page saved", cfg.Agent)
	}
	if cfg.Agent.BaseURL != "https://api.deepseek.com/v1" || cfg.Agent.APIKeyEnv != "DEEPSEEK_API_KEY" {
		t.Fatalf("agent = %+v, want what the page saved", cfg.Agent)
	}
	if cfg.Agent.Timeout != "60s" || cfg.Agent.MaxTokens != 4096 || cfg.Agent.Session != "research" {
		t.Fatalf("agent = %+v, want what the page saved", cfg.Agent)
	}
	if len(cfg.TDX.Hosts) != 2 || cfg.TDX.Hosts[0] != "124.71.187.122:7709" {
		t.Fatalf("hosts = %v, want the two the page saved", cfg.TDX.Hosts)
	}
}

// TestTheSettingsSaveRefusesWhatDoesNotPass checks that the facade does not
// write a configuration that does not pass the validation.
func TestTheSettingsSaveRefusesWhatDoesNotPass(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	facade := newCacheOnlyFacade(t, nil)

	result, err := facade.SaveSettings(SettingsInput{
		AgentEnabled: true,
		BaseURL:      "ftp://not-a-provider",
		Model:        "deepseek-chat",
		APIKeyEnv:    "DEEPSEEK_API_KEY",
		Timeout:      "60",
		MaxTokens:    "0",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Saved {
		t.Fatal("the page saved a configuration that does not pass")
	}
	if len(result.Issues) < 3 {
		t.Fatalf("the save found %d problems, want one for the url, the timeout and the tokens", len(result.Issues))
	}
	for _, issue := range result.Issues {
		if issue.Message == "" {
			t.Fatalf("a problem has no words: %+v", issue)
		}
	}
	if _, err := config.Load(); err != nil {
		t.Fatal(err)
	}
}

// TestTheSettingsCheckOpensTheAgentServiceLocally checks that the check
// says, in Chinese, that the environment variable of the key is not set.
func TestTheSettingsCheckOpensTheAgentServiceLocally(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DEEPSEEK_API_KEY", "")
	facade := newCacheOnlyFacade(t, nil)

	result, err := facade.CheckSettings(SettingsInput{
		AgentEnabled: true,
		Provider:     "deepseek",
		BaseURL:      "https://api.deepseek.com/v1",
		Model:        "deepseek-chat",
		APIKeyEnv:    "DEEPSEEK_API_KEY",
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, issue := range result.Issues {
		if strings.Contains(issue.Message, "环境变量未设置") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the check did not say the environment variable is missing: %+v", result.Issues)
	}
}

// TestTheSettingsOfAConfigurationThatIsNotTouchedCanBeSaved checks that a
// configuration that is the way it is — with the defaults left empty —
// passes the validation and is written.
func TestTheSettingsOfAConfigurationThatIsNotTouchedCanBeSaved(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	facade := newCacheOnlyFacade(t, nil)

	view, err := facade.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if view.MaxTokens != "" {
		t.Fatalf("the page shows the token limit %q, want it empty when the default applies", view.MaxTokens)
	}
	result, err := facade.SaveSettings(SettingsInput{
		AgentEnabled: false,
		Provider:     view.Provider,
		BaseURL:      view.BaseURL,
		Model:        view.Model,
		APIKeyEnv:    view.APIKeyEnv,
		Timeout:      view.Timeout,
		MaxTokens:    view.MaxTokens,
		Session:      view.Session,
		TDXHosts:     view.TDXHosts,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Saved {
		t.Fatalf("the untouched configuration was not saved: %+v", result.Issues)
	}
}

// TestTheSettingsPageSaysWhetherThereAreUnsavedChanges checks the mark of
// the head of the page: it says 已保存 while what the inputs hold is the
// configuration, 有未保存修改 as soon as an input changes, and 已保存
// again after a save writes what was typed.
func TestTheSettingsPageSaysWhetherThereAreUnsavedChanges(t *testing.T) {
	svc := &fakeSettings{view: sampleSettingsView()}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("已保存") {
		t.Fatalf("the page does not open on a saved configuration; texts %q", tt.Texts())
	}
	if tt.HasText("有未保存修改") {
		t.Fatalf("the page opens with an unsaved mark; texts %q", tt.Texts())
	}
	if err := tt.Focus("Provider"); err != nil {
		t.Fatal(err)
	}
	tt.Type("-edited")
	settle(tt)

	if !tt.HasText("有未保存修改") {
		t.Fatalf("the page does not mark what was typed as unsaved; texts %q", tt.Texts())
	}
	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if len(svc.saved) != 1 {
		t.Fatalf("the page saved %d times, want one", len(svc.saved))
	}
	if tt.HasText("有未保存修改") {
		t.Fatalf("the mark stayed after a save; texts %q", tt.Texts())
	}
	if !tt.HasText("已保存") {
		t.Fatalf("the page does not say the configuration is saved; texts %q", tt.Texts())
	}
}

// TestTheSettingsPageScrollsAtNarrowHeight checks that the head of the
// page with its save and check buttons stays put and the form under it
// scrolls at 960x640, so that the last card is reachable.
func TestTheSettingsPageScrollsAtNarrowHeight(t *testing.T) {
	svc := &fakeSettings{view: sampleSettingsView()}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 960, 640)
	settle(tt)

	headerBefore, ok := tt.Find("配置")
	if !ok {
		t.Fatal("the header is not on the page")
	}
	saveBefore, ok := tt.Find("保存配置")
	if !ok {
		t.Fatal("the save button is not on the page")
	}
	lastBefore, ok := tt.Find("检查结果")
	if !ok {
		t.Fatalf("the last card is not on the page; texts %q", tt.Texts())
	}
	clickAfterScrollProbe(t, tt, "检查结果", 640)

	headerAfter, ok := tt.Find("配置")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	saveAfter, ok := tt.Find("保存配置")
	if !ok || saveAfter != saveBefore {
		t.Fatalf("the save button scrolled with the body: before %v after %v (found=%v)", saveBefore, saveAfter, ok)
	}
	lastAfter, ok := tt.Find("检查结果")
	if !ok || lastAfter.Y >= lastBefore.Y {
		t.Fatalf("the body did not scroll: last before %v after %v (found=%v)", lastBefore, lastAfter, ok)
	}
	// The save button is in the head, so it is reachable in the window
	// whatever the body holds.
	if err := tt.Click("保存配置"); err != nil {
		t.Fatalf("the save button is not reachable in the window: %v", err)
	}
	settle(tt)
}
