package core

import (
	"encoding/json"
	"testing"
)

// decodeSettingsPatch 按 POST /music/settings 的方式解析一份设置载荷。
func decodeSettingsPatch(t *testing.T, body string) WebSettingsPatch {
	t.Helper()
	var patch WebSettingsPatch
	if err := json.Unmarshal([]byte(body), &patch); err != nil {
		t.Fatalf("decode settings patch %s: %v", body, err)
	}
	return patch
}

// 旧客户端 / 第三方脚本的载荷里没有 webdavTargets：保存后必须保留库里已有的目标，
// 密码也不能丢；其他字段仍按整体替换生效。
func TestSaveWebSettingsPatchKeepsTargetsWhenFieldMissing(t *testing.T) {
	setupWebDAVSettingsDB(t)

	if err := SaveWebSettings(WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			{Name: "NAS", URL: "https://nas.example.com/dav", Username: "nas", Password: "nas-secret", Dir: "music", Enabled: true},
			{Name: "Backup", URL: "https://backup.example.com/dav", Username: "backup", Password: "backup-secret", Dir: "backup", Enabled: true},
		},
	}); err != nil {
		t.Fatalf("seed multi-target settings: %v", err)
	}

	patch := decodeSettingsPatch(t, `{"webdavEnabled":true,"webdavUrl":"https://legacy.example.com/dav","webdavUsername":"legacy","webdavPassword":"","webdavDir":"legacy","downloadTipDuration":11}`)
	if patch.WebDAVTargets != nil {
		t.Fatalf("missing webdavTargets should decode to nil, got %#v", *patch.WebDAVTargets)
	}
	if err := SaveWebSettingsPatch(patch); err != nil {
		t.Fatalf("save settings patch: %v", err)
	}

	saved := GetWebSettings()
	if len(saved.WebDAVTargets) != 2 {
		t.Fatalf("targets after missing-field save = %#v, want both rows kept", saved.WebDAVTargets)
	}
	first, second := saved.WebDAVTargets[0], saved.WebDAVTargets[1]
	if first.URL != "https://nas.example.com/dav" || first.Password != "nas-secret" {
		t.Fatalf("first target changed or lost password: %#v", first)
	}
	if second.Name != "Backup" || second.Password != "backup-secret" {
		t.Fatalf("second target changed or lost password: %#v", second)
	}
	if got := WebDAVEnabledTargets(saved); len(got) != 2 {
		t.Fatalf("enabled targets = %d, want 2 (still multi-target mode)", len(got))
	}
	// 其他字段不受影响，仍然整体替换。
	if saved.DownloadTipDuration != 11 {
		t.Fatalf("downloadTipDuration = %d, want 11", saved.DownloadTipDuration)
	}

	// 显式 null 和字段缺失一样按「没带」处理，不当作清空。
	nullPatch := decodeSettingsPatch(t, `{"webdavTargets":null}`)
	if nullPatch.WebDAVTargets != nil {
		t.Fatalf("null webdavTargets should be treated as missing")
	}
	if err := SaveWebSettingsPatch(nullPatch); err != nil {
		t.Fatalf("save null patch: %v", err)
	}
	if got := len(GetWebSettings().WebDAVTargets); got != 2 {
		t.Fatalf("targets after null save = %d, want 2", got)
	}
}

// 显式空数组表示用户主动删光所有目标：保存后清空，回退到旧单目标字段。
func TestSaveWebSettingsPatchClearsTargetsOnExplicitEmptyArray(t *testing.T) {
	setupWebDAVSettingsDB(t)

	if err := SaveWebSettings(WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			{Name: "NAS", URL: "https://nas.example.com/dav", Username: "nas", Password: "nas-secret", Dir: "music", Enabled: true},
		},
	}); err != nil {
		t.Fatalf("seed multi-target settings: %v", err)
	}

	patch := decodeSettingsPatch(t, `{"webdavEnabled":true,"webdavUrl":"https://legacy.example.com/dav","webdavDir":"music","webdavTargets":[]}`)
	if patch.WebDAVTargets == nil || len(*patch.WebDAVTargets) != 0 {
		t.Fatalf("explicit empty array should decode to non-nil empty slice, got %#v", patch.WebDAVTargets)
	}
	if err := SaveWebSettingsPatch(patch); err != nil {
		t.Fatalf("save settings patch: %v", err)
	}

	saved := GetWebSettings()
	if len(saved.WebDAVTargets) != 0 {
		t.Fatalf("targets after explicit empty save = %#v, want cleared", saved.WebDAVTargets)
	}
	targets := WebDAVEnabledTargets(saved)
	if len(targets) != 1 || targets[0].URL != "https://legacy.example.com/dav" {
		t.Fatalf("cleared targets should fall back to legacy field, got %#v", targets)
	}
}

// 非空数组整体替换目标列表，旧目标不保留。
func TestSaveWebSettingsPatchReplacesTargets(t *testing.T) {
	setupWebDAVSettingsDB(t)

	if err := SaveWebSettings(WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			{Name: "Old", URL: "https://old.example.com/dav", Username: "old", Password: "old-secret", Dir: "music", Enabled: true},
		},
	}); err != nil {
		t.Fatalf("seed multi-target settings: %v", err)
	}

	patch := decodeSettingsPatch(t, `{"webdavEnabled":true,"webdavTargets":[{"name":" New ","url":"https://new.example.com/dav","username":"new","password":"","dir":"/backup/","enabled":true}]}`)
	if patch.WebDAVTargets == nil || len(*patch.WebDAVTargets) != 1 {
		t.Fatalf("non-empty array should decode to one target, got %#v", patch.WebDAVTargets)
	}
	if err := SaveWebSettingsPatch(patch); err != nil {
		t.Fatalf("save settings patch: %v", err)
	}

	saved := GetWebSettings()
	if len(saved.WebDAVTargets) != 1 {
		t.Fatalf("targets after replace = %#v, want exactly one row", saved.WebDAVTargets)
	}
	target := saved.WebDAVTargets[0]
	if target.URL != "https://new.example.com/dav" || target.Name != "New" || target.Dir != "backup" {
		t.Fatalf("replaced target = %#v, want normalized new target", target)
	}
	// 目标换了 URL，旧密码不跨目标继承。
	if target.Password != "" {
		t.Fatalf("new target should not inherit old password, got %q", target.Password)
	}
}

// 旧配置（库里没有 webdavTargets）+ 旧请求（不带该字段）：仍走单目标字段。
func TestSaveWebSettingsPatchKeepsLegacySingleTargetConfig(t *testing.T) {
	setupWebDAVSettingsDB(t)

	if err := SaveWebSettings(WebSettings{
		WebDAVEnabled:  true,
		WebDAVURL:      "https://legacy.example.com/dav",
		WebDAVUsername: "legacy",
		WebDAVPassword: "legacy-secret",
		WebDAVDir:      "music",
	}); err != nil {
		t.Fatalf("seed legacy settings: %v", err)
	}

	patch := decodeSettingsPatch(t, `{"webdavEnabled":true,"webdavUrl":"https://legacy.example.com/dav","webdavUsername":"legacy","webdavPassword":"","webdavDir":"music"}`)
	if patch.WebDAVTargets != nil {
		t.Fatalf("legacy payload should not carry webdavTargets")
	}
	if err := SaveWebSettingsPatch(patch); err != nil {
		t.Fatalf("save settings patch: %v", err)
	}

	saved := GetWebSettings()
	if len(saved.WebDAVTargets) != 0 {
		t.Fatalf("legacy config should stay single-target, got %#v", saved.WebDAVTargets)
	}
	if saved.WebDAVURL != "https://legacy.example.com/dav" || saved.WebDAVPassword != "legacy-secret" {
		t.Fatalf("legacy fields changed: url=%q password=%q", saved.WebDAVURL, saved.WebDAVPassword)
	}
	targets := WebDAVEnabledTargets(saved)
	if len(targets) != 1 || targets[0].URL != "https://legacy.example.com/dav" || targets[0].Password != "legacy-secret" {
		t.Fatalf("legacy fallback target = %#v, want saved single target", targets)
	}
}
