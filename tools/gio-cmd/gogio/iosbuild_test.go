// SPDX-License-Identifier: Unlicense OR MIT

package main

import (
	"strings"
	"testing"
)

func TestIOSBundleMetadata(t *testing.T) {
	bi := &buildInfo{
		name: "MusicDL", appID: "com.guohuiyuan.musicdl", target: "ios", minsdk: 13,
		version: Semver{Major: 1, Minor: 1, Patch: 10, VersionCode: 488},
	}
	plist := strings.Join(strings.Fields(buildInfoPlist(bi, "18.5")), "")
	for key, value := range map[string]string{
		"CFBundleShortVersionString":        "<string>1.1.10</string>",
		"CFBundleVersion":                   "<string>488</string>",
		"DTPlatformVersion":                 "<string>18.5</string>",
		"DTSDKName":                         "<string>iphoneos18.5</string>",
		"MinimumOSVersion":                  "<string>13.0</string>",
		"UILaunchScreen":                    "<dict/>",
		"UIFileSharingEnabled":              "<true/>",
		"LSSupportsOpeningDocumentsInPlace": "<true/>",
		"UIBackgroundModes":                 "<array><string>audio</string></array>",
	} {
		if !strings.Contains(plist, "<key>"+key+"</key>"+value) {
			t.Errorf("expected %s to be %s", key, value)
		}
	}
	if strings.Contains(plist, "UILaunchStoryboardName") {
		t.Error("the app bundle does not include a launch storyboard")
	}
}
