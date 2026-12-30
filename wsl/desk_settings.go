package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 秘书的设置：用户改的是它文件夹里的 settings.json，写法和 Claude Code 的一样。
// 在 deck hire 里办：这时的变量才是准的，知道用户平时的设置在哪。

var (
	// 第一次打开时照用户平时的抄一份，以后各管各的
	seedKeys = []string{"model", "effortLevel", "modelSettings", "language", "theme", "editorMode", "timeFormat", "tui", "statusLine",
		"autoCompactEnabled", "promptSuggestionEnabled", "awaySummaryEnabled", "spinnerTipsEnabled", "remoteControlAtStartup"}
	// 登录用的不抄，每次现带过去：换了密钥不用改两处，也不多存一份
	loginKeys = []string{"apiKeyHelper", "awsAuthRefresh", "awsCredentialExport", "gcpAuthRefresh", "forceLoginMethod", "forceLoginOrgUUID", "modelOverrides"}
	// 秘书的设置里没写就用这些：Claude 自带的 skill、记在别处的记忆也不加载
	deskDefaults = map[string]any{"disableBundledSkills": true, "autoMemoryEnabled": false, "skillOverrides": map[string]any{"plugin-authoring": "off"}}
)

// settle 备好秘书的设置，返回带上了用户平时那些变量的 env。
func (d desk) settle(deck string, env []string) ([]string, error) {
	usual := usualSettings(env)
	mine, err := deskOwnSettings(filepath.Join(d.Home, deskSettings), usual)
	if err != nil {
		return nil, err
	}
	for _, k := range loginKeys {
		if _, ok := mine[k]; !ok && usual[k] != nil {
			mine[k] = usual[k]
		}
	}
	for k, v := range deskDefaults {
		if _, ok := mine[k]; !ok {
			mine[k] = v
		}
	}
	hooks, _ := mine["hooks"].(map[string]any)
	for k, v := range crewRules(deck, roleSecretary, d.Home) { // 哪些放行、哪些问用户，见 secretaryGate
		mine[k] = v
	}
	must := mine["hooks"].(map[string]any)
	for event, list := range hooks { // 用户自己的 hook 留着，和 Deck 的一起跑
		theirs, _ := list.([]any)
		ours, _ := must[event].([]any)
		must[event] = append(ours, theirs...)
	}
	raw, err := json.Marshal(mine)
	if err != nil {
		return nil, err
	}
	if err := putFile(filepath.Join(d.State, stateMerged), raw); err != nil {
		return nil, err
	}
	vars, _ := usual["env"].(map[string]any)
	for k, v := range vars { // 秘书自己的 env 写在设置里，claude 会让它盖过这些
		env = setEnv(env, k, fmt.Sprint(v))
	}
	return env, nil
}

// deskOwnSettings 读秘书自己的设置，没有就建一份。
func deskOwnSettings(path string, usual map[string]any) (map[string]any, error) {
	raw, _, had, err := readSettingsFile(path)
	if err != nil {
		return nil, err
	}
	mine := map[string]any{}
	if had {
		if err := json.Unmarshal(raw, &mine); err != nil || mine == nil {
			return nil, unfit("秘书的设置写错了，不是合格的 JSON 对象：" + path + "。改好再打开，删掉它会重新建一份")
		}
		return mine, nil
	}
	for _, k := range seedKeys {
		if v, ok := usual[k]; ok {
			mine[k] = v
		}
	}
	if raw, err = json.MarshalIndent(mine, "", "  "); err != nil {
		return nil, err
	}
	return mine, putFile(path, append(raw, '\n'))
}

// usualSettings 是用户平时用的 Claude 设置，读不出来就当没有。
func usualSettings(env []string) map[string]any {
	dir := getEnv(env, "CLAUDE_CONFIG_DIR")
	if dir == "" {
		dir = filepath.Join(getEnv(env, "HOME"), ".claude")
	}
	usual := map[string]any{}
	if raw, err := os.ReadFile(filepath.Join(dir, "settings.json")); err != nil || json.Unmarshal(raw, &usual) != nil {
		return nil
	}
	return usual
}

func getEnv(env []string, key string) (value string) {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			value = v
		}
	}
	return value
}

func setEnv(env []string, key, value string) []string {
	next := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, key+"=") {
			next = append(next, kv)
		}
	}
	return append(next, key+"="+value)
}
