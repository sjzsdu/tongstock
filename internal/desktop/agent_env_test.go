package desktop

import (
	"os"
	"testing"
)

// A process that did not inherit the user's environment takes the key
// from the user's login session, so that the assistant is not told it is
// not configured when it is.
func TestTheKeyIsTakenFromTheLoginSessionWhenTheProcessMissesIt(t *testing.T) {
	const name = "TONGSTOCK_TEST_AGENT_KEY"
	t.Cleanup(func() { _ = os.Unsetenv(name) })
	_ = os.Unsetenv(name)

	ensureKeyEnv(name, func(string) string { return "from-the-session" })
	if got := os.Getenv(name); got != "from-the-session" {
		t.Fatalf("变量 = %q", got)
	}
}

// A key that is already in this process is left alone: the user's own
// environment comes first.
func TestTheKeyInThisProcessIsLeftAlone(t *testing.T) {
	const name = "TONGSTOCK_TEST_AGENT_KEY_2"
	t.Cleanup(func() { _ = os.Unsetenv(name) })
	if err := os.Setenv(name, "mine"); err != nil {
		t.Fatalf("设变量失败: %v", err)
	}

	asked := false
	ensureKeyEnv(name, func(string) string {
		asked = true
		return "from-the-session"
	})
	if asked {
		t.Error("已经有的密钥不该再去会话里找")
	}
	if got := os.Getenv(name); got != "mine" {
		t.Fatalf("变量 = %q", got)
	}
}

// A variable that is nowhere is not invented.
func TestAKeyThatIsNowhereIsNotInvented(t *testing.T) {
	const name = "TONGSTOCK_TEST_AGENT_KEY_3"
	t.Cleanup(func() { _ = os.Unsetenv(name) })
	_ = os.Unsetenv(name)

	ensureKeyEnv(name, func(string) string { return "" })
	if _, ok := os.LookupEnv(name); ok {
		t.Error("没有的密钥不该被凭空造出来")
	}
}
