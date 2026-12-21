package desktop

import (
	"os"
	"strings"
	"testing"
	"time"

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
	for _, label := range []string{"Provider", "模型", "Base URL", "请求超时", "最大 Token", "会话"} {
		if !tt.HasText(label) {
			t.Fatalf("the page has no %q field; texts %q", label, tt.Texts())
		}
	}
	// The other themes hold their own fields: the hosts with the
	// market data, the read-only rows with the storage.
	if err := tt.Click("行情数据"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("主机") {
		t.Fatalf("the market data theme has no host field; texts %q", tt.Texts())
	}
	if err := tt.Click("数据与存储"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("修改需重启") {
		t.Fatalf("the read-only rows are not marked; texts %q", tt.Texts())
	}
}

// TestTheSettingsPageGroupsTheConfigurationByTheme checks that the
// configuration is grouped by theme: the page opens on the Agent, and
// each theme shows the fields of its own theme and not the ones of
// another.
func TestTheSettingsPageGroupsTheConfigurationByTheme(t *testing.T) {
	svc := &fakeSettings{view: sampleSettingsView()}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	for _, theme := range []string{"Agent", "行情数据", "数据与存储"} {
		if !tt.HasText(theme) {
			t.Fatalf("the page has no %q theme; texts %q", theme, tt.Texts())
		}
	}
	if !tt.HasText("Provider") {
		t.Fatalf("the agent theme does not show the provider; texts %q", tt.Texts())
	}
	if tt.HasText("主机") {
		t.Fatalf("the agent theme shows the market data; texts %q", tt.Texts())
	}
	if err := tt.Click("行情数据"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("主机") {
		t.Fatalf("the market data theme does not show the hosts; texts %q", tt.Texts())
	}
	if tt.HasText("Provider") {
		t.Fatalf("the market data theme shows the agent fields; texts %q", tt.Texts())
	}
	if err := tt.Click("数据与存储"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("缓存目录") {
		t.Fatalf("the storage theme does not show the cache; texts %q", tt.Texts())
	}
	// A value typed in one theme is still there in the next: the
	// themes are windows on the same configuration.
	if err := tt.Click("Agent"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("会话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("kept")
	settle(tt)
	if !tt.HasText("有未保存修改") {
		t.Fatalf("the page does not mark the typed value as unsaved; texts %q", tt.Texts())
	}
	if err := tt.Click("行情数据"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Agent"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(svc.saved) != 1 {
		t.Fatalf("the page saved %d times, want one", len(svc.saved))
	}
	if !strings.Contains(svc.saved[0].Session, "kept") {
		t.Fatalf("the typed value did not survive the theme switch: %q", svc.saved[0].Session)
	}
}

// TestTheSettingsPageSaysWhatEveryFieldIsFor checks that every field of
// the agent says what it is for, under the input it belongs to.
func TestTheSettingsPageSaysWhatEveryFieldIsFor(t *testing.T) {
	svc := &fakeSettings{view: sampleSettingsView()}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	for _, hint := range []string{
		"关闭时桌面端不调用任何 Agent",
		"模型服务商：选一个就把端点、密钥环境变量和常用模型一起填好",
		"OpenAI 兼容接口地址",
		"要调用的模型名",
		"只填环境变量的名字",
		"边生成边返回",
		"一次请求最多等待多久",
		"一次回答的 token 上限",
		"用来延续上一次的上下文",
	} {
		if !tt.HasText(hint) {
			t.Fatalf("the page does not say %q; texts %q", hint, tt.Texts())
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

	if !tt.HasText("当前未填写环境变量名") {
		t.Fatalf("the page does not say the variable is unnamed; texts %q", tt.Texts())
	}
	// The field's label is on the page, so the test clicks the field
	// by that label to write into it.
	if err := tt.Click("API Key 环境变量"); err != nil {
		t.Fatal(err)
	}
	tt.Type("TONGSTOCK_TYPED_KEY")
	settle(tt)

	if !tt.HasText("当前 TONGSTOCK_TYPED_KEY：已设置") {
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

	if !tt.HasText("当前 TONGSTOCK_SAVED_KEY：已设置") {
		t.Fatalf("the key line keeps the view of the first build; texts %q", tt.Texts())
	}
	if err := tt.Click("数据与存储"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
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

// TestTheSettingsPageOffersTheChoicesOfTheFields checks that a field
// that has choices offers them: the model field offers the models of
// the provider chosen.
func TestTheSettingsPageOffersTheChoicesOfTheFields(t *testing.T) {
	svc := &fakeSettings{view: sampleSettingsView()}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("模型"); err != nil {
		t.Fatalf("the page has no model field: %v", err)
	}
	settle(tt)
	tt.Key(0, ui.KeyDown)
	settle(tt)
	if !tt.HasText("deepseek-reasoner") {
		t.Fatalf("the model field does not offer the models of the provider; texts %q", tt.Texts())
	}
}

// TestChoosingAProviderFillsTheModelAccess checks that choosing a
// provider brings its endpoint, the variable that holds its key and
// its model with it.
func TestChoosingAProviderFillsTheModelAccess(t *testing.T) {
	svc := &fakeSettings{view: sampleSettingsView()}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	// The provider is a choice: the test opens it by the name it
	// shows and picks another of the choices.
	if err := tt.Click("DeepSeek"); err != nil {
		t.Fatalf("the page has no provider to choose: %v", err)
	}
	settle(tt)
	if err := tt.Click("OpenAI"); err != nil {
		t.Fatalf("the provider has no OpenAI among its choices: %v", err)
	}
	settle(tt)
	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if len(svc.saved) != 1 {
		t.Fatalf("the page saved %d times, want one", len(svc.saved))
	}
	saved := svc.saved[0]
	if saved.Provider != "openai" {
		t.Fatalf("the provider is %q, want openai", saved.Provider)
	}
	if saved.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("the endpoint is %q, want the one of OpenAI", saved.BaseURL)
	}
	if saved.APIKeyEnv != "OPENAI_API_KEY" {
		t.Fatalf("the key variable is %q, want the one of OpenAI", saved.APIKeyEnv)
	}
	if saved.Model != "gpt-4o-mini" {
		t.Fatalf("the model is %q, want the one of OpenAI", saved.Model)
	}
}

// TestChoosingAProviderKeepsWhatTheUserWrote checks that choosing
// another provider replaces what the service filled and not what the
// user wrote themselves.
func TestChoosingAProviderKeepsWhatTheUserWrote(t *testing.T) {
	view := sampleSettingsView()
	view.BaseURL = "https://my-proxy.example.com/v1"
	svc := &fakeSettings{view: view}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	// The provider is a choice: the test opens it by the name it
	// shows and picks another of the choices.
	if err := tt.Click("DeepSeek"); err != nil {
		t.Fatalf("the page has no provider to choose: %v", err)
	}
	settle(tt)
	if err := tt.Click("OpenAI"); err != nil {
		t.Fatalf("the provider has no OpenAI among its choices: %v", err)
	}
	settle(tt)
	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if len(svc.saved) != 1 {
		t.Fatalf("the page saved %d times, want one", len(svc.saved))
	}
	saved := svc.saved[0]
	if saved.BaseURL != "https://my-proxy.example.com/v1" {
		t.Fatalf("the endpoint is %q, want the one the user wrote", saved.BaseURL)
	}
	if saved.APIKeyEnv != "OPENAI_API_KEY" {
		t.Fatalf("the key variable is %q, want the one of OpenAI", saved.APIKeyEnv)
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
	// The field's label is on the page, so the test clicks the field
	// by that label to write into it. The provider is a choice, not a
	// text, so the session is the field the test writes in.
	if err := tt.Click("会话"); err != nil {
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

// TestTheSettingsPageOffersTheAutoSyncInterval checks that the periodic
// sync of the watched codes is configurable from the 行情数据 theme: the
// interval with its value, and what the window it runs in is.
func TestTheSettingsPageOffersTheAutoSyncInterval(t *testing.T) {
	view := sampleSettingsView()
	view.AutoSyncMinutes = ""
	svc := &fakeSettings{view: view}
	tt := ui.NewTester(func() { SettingsPage(svc)("") }, 1280, 800)
	settle(tt)

	if tt.HasText("有未保存修改") {
		t.Fatalf("the page opens unsaved before anything was typed; texts %q", tt.Texts())
	}
	if err := tt.Click("行情数据"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, want := range []string{"自动同步", "同步间隔", "09:15–15:15", "留空用默认的 5 分钟"} {
		if !tt.HasText(want) {
			t.Fatalf("the market data theme does not show %q; texts %q", want, tt.Texts())
		}
	}
	// Typing a new interval marks the page unsaved, and the value reaches
	// the save like every other field.
	if err := tt.Click("同步间隔"); err != nil {
		t.Fatal(err)
	}
	tt.Type("3")
	settle(tt)
	if !tt.HasText("有未保存修改") {
		t.Fatalf("the page does not mark the typed interval as unsaved; texts %q", tt.Texts())
	}
	if err := tt.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(svc.saved) != 1 {
		t.Fatalf("the page saved %d times, want one", len(svc.saved))
	}
	if got := svc.saved[0].AutoSyncMinutes; !strings.Contains(got, "3") {
		t.Fatalf("the typed interval did not reach the save: %q", got)
	}
}

// TestTheAutoSyncIntervalIsValidatedAndWritten checks the round trip of
// the interval: shown from the configuration, refused when it is not a
// whole number of at least one minute, and written back as one.
func TestTheAutoSyncIntervalIsValidatedAndWritten(t *testing.T) {
	// Shown: the configured minutes, or nothing when the default applies.
	if got := settingsView(&config.Config{Sync: config.SyncConfig{AutoIntervalMinutes: 10}}).AutoSyncMinutes; got != "10" {
		t.Fatalf("settingsView().AutoSyncMinutes = %q, want 10", got)
	}
	if got := settingsView(&config.Config{}).AutoSyncMinutes; got != "" {
		t.Fatalf("settingsView().AutoSyncMinutes = %q, want empty for the default", got)
	}

	// Refused: the field is validated before anything is written.
	for _, tc := range []struct {
		in      string
		message string
	}{
		{"soon", "自动同步间隔不是整数"},
		{"0", "自动同步间隔至少 1 分钟"},
		{"-5", "自动同步间隔至少 1 分钟"},
	} {
		issues := settingsIssues(SettingsInput{AutoSyncMinutes: tc.in})
		found := false
		for _, issue := range issues {
			if issue.Field == "auto_sync_minutes" {
				found = true
				if !strings.Contains(issue.Message, tc.message) {
					t.Errorf("message = %q, want it to contain %q", issue.Message, tc.message)
				}
			}
		}
		if !found {
			t.Errorf("settingsIssues(%q) has no auto_sync_minutes issue: %+v", tc.in, issues)
		}
	}
	if got := settingsIssues(SettingsInput{AutoSyncMinutes: "15"}); len(got) != 0 {
		t.Fatalf("settingsIssues(15) = %+v, want no issues", got)
	}

	// Written: the interval lands in the configuration the page saves.
	cfg, err := settingsConfig(config.DefaultConfig(), SettingsInput{AutoSyncMinutes: "15"})
	if err != nil {
		t.Fatalf("settingsConfig: %v", err)
	}
	if cfg.Sync.AutoIntervalMinutes != 15 || cfg.Sync.AutoInterval() != 15*time.Minute {
		t.Fatalf("cfg.Sync = %+v, want 15 minutes", cfg.Sync)
	}
	// Empty means the default applies rather than a zero interval.
	cfg, err = settingsConfig(config.DefaultConfig(), SettingsInput{})
	if err != nil {
		t.Fatalf("settingsConfig: %v", err)
	}
	if cfg.Sync.AutoIntervalMinutes != 0 || cfg.Sync.AutoInterval() != 5*time.Minute {
		t.Fatalf("cfg.Sync = %+v, want the default 5 minutes", cfg.Sync)
	}
}
