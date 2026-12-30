package desktop

// 桌面端有时不是从用户自己的终端起来的：它可能从 Dock 起来，也可能被
// 别的程序拉起。那样起来的进程不一定继承得到用户的环境，而模型的密钥
// 是放在环境变量里的：进程里没有它，助手就说「没有配置」，其实用户配
// 好了。用户的登录会话里才有那个变量，所以那里去要。

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ensureAgentKeyEnv makes sure the key the agent is configured with can be
// read in this process: it is taken from the user's login session when
// this process did not inherit it.
func ensureAgentKeyEnv(name string) {
	ensureKeyEnv(name, sessionEnv)
}

// ensureKeyEnv puts the value of the variable in this process's
// environment when it is missing there and the lookup finds it.
func ensureKeyEnv(name string, lookup func(string) string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	if strings.TrimSpace(os.Getenv(name)) != "" {
		return
	}
	if value := strings.TrimSpace(lookup(name)); value != "" {
		os.Setenv(name, value)
	}
}

// sessionEnv reads a variable from the user's login session: the place
// where a GUI app's variables live.
func sessionEnv(name string) string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	out, err := exec.Command("/bin/launchctl", "getenv", name).Output()
	if err != nil {
		return ""
	}
	return string(out)
}
