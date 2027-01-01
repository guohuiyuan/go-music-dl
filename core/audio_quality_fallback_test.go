package core

import (
	"errors"
	"slices"
	"testing"

	"github.com/guohuiyuan/music-lib/model"
)

func TestNeteaseFallbackOrderPrefersCompatibleQualities(t *testing.T) {
	tests := []struct {
		name      string
		requested string
		want      []model.AudioQuality
	}{
		{
			name:      "auto attempts compatible tiers before provider fallback",
			requested: "auto",
			want: []model.AudioQuality{
				model.AudioQualityMaster,
				model.AudioQualitySpatial,
				model.AudioQualityHiRes,
				model.AudioQualityLossless,
				model.AudioQualityHigh,
				model.AudioQualityHigher,
				model.AudioQualityStandard,
				model.AudioQualityAuto,
			},
		},
		{
			name:      "master falls back through playable ladder first",
			requested: "master",
			want: []model.AudioQuality{
				model.AudioQualityMaster,
				model.AudioQualitySpatial,
				model.AudioQualityHiRes,
				model.AudioQualityLossless,
				model.AudioQualityHigh,
				model.AudioQualityHigher,
				model.AudioQualityStandard,
				model.AudioQualityVivid,
				model.AudioQualityAtmos,
			},
		},
		{
			name:      "explicit vivid keeps other immersive tiers last",
			requested: "vivid",
			want: []model.AudioQuality{
				model.AudioQualityVivid,
				model.AudioQualityHiRes,
				model.AudioQualityLossless,
				model.AudioQualityHigh,
				model.AudioQualityHigher,
				model.AudioQualityStandard,
				model.AudioQualityAtmos,
			},
		},
		{
			name:      "explicit atmos falls back to playable tiers",
			requested: "atmos",
			want: []model.AudioQuality{
				model.AudioQualityAtmos,
				model.AudioQualityHiRes,
				model.AudioQualityLossless,
				model.AudioQualityHigh,
				model.AudioQualityHigher,
				model.AudioQualityStandard,
			},
		},
		{
			name:      "lossless request keeps the standard ladder",
			requested: "lossless",
			want: []model.AudioQuality{
				model.AudioQualityLossless,
				model.AudioQualityHigh,
				model.AudioQualityHigher,
				model.AudioQualityStandard,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			song := &model.Song{Source: "netease"}
			got, err := audioQualityFallbackOrder(song, test.requested)
			if err != nil {
				t.Fatalf("audioQualityFallbackOrder() error = %v", err)
			}
			if len(got) != len(test.want) {
				t.Fatalf("fallback order = %v, want %v", got, test.want)
			}
			for i := range test.want {
				if got[i] != test.want[i] {
					t.Fatalf("fallback order = %v, want %v", got, test.want)
				}
			}
		})
	}
}

func TestNeteaseAutoHonorsProviderLevelHints(t *testing.T) {
	for _, extra := range []map[string]string{
		{"netease_level": " JYEFFECT ", "level": "vivid"},
		{"level": "dolby"},
	} {
		song := &model.Song{Source: "netease", Extra: extra}
		got, err := audioQualityFallbackOrder(song, "auto")
		if err != nil || !slices.Equal(got, []model.AudioQuality{model.AudioQualityAuto}) {
			t.Fatalf("fallback order for %v = %v, %v; want [auto]", extra, got, err)
		}
	}
}

func TestNonNeteaseFallbackOrderIsUnchanged(t *testing.T) {
	choices, ok := audioQualityChoicesForSource("qq")
	if !ok || len(choices) == 0 {
		t.Fatalf("qq choices are unavailable")
	}
	start := -1
	for i, option := range choices {
		if option.Value == model.AudioQualityLossless {
			start = i
			break
		}
	}
	if start < 0 {
		t.Fatalf("qq choices = %#v, want lossless", choices)
	}
	want := make([]model.AudioQuality, 0, len(choices)-start)
	for _, option := range choices[start:] {
		want = append(want, option.Value)
	}
	got, err := audioQualityFallbackOrder(&model.Song{Source: "qq"}, "lossless")
	if err != nil {
		t.Fatalf("audioQualityFallbackOrder() error = %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("fallback order = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("fallback order = %v, want %v", got, want)
		}
	}
	got, err = audioQualityFallbackOrder(&model.Song{Source: "qq"}, "auto")
	if err != nil || !slices.Equal(got, []model.AudioQuality{model.AudioQualityAuto}) {
		t.Fatalf("QQ auto fallback order = %v, %v; want [auto]", got, err)
	}
}

func TestNeteaseDownloadFallbackPrefersCompatibleQuality(t *testing.T) {
	song := &model.Song{Source: "netease"}
	for _, requested := range []string{"auto", "master"} {
		t.Run(requested, func(t *testing.T) {
			provider := &fallingBackAudioQualityProvider{
				available: map[string]string{
					"auto":     "https://example.com/immersive.m4a",
					"vivid":    "https://example.com/immersive.m4a",
					"atmos":    "https://example.com/immersive.m4a",
					"standard": "https://example.com/standard.mp3",
				},
			}
			got, err := downloadURLWithQualityFallback(provider, song, requested)
			if err != nil || got != "https://example.com/standard.mp3" {
				t.Fatalf("download URL = %q, %v; want standard MP3 (tried %v)", got, err, provider.calls)
			}
		})
	}
}

func TestNeteaseAutoKeepsProviderFallback(t *testing.T) {
	const fallbackURL = "https://example.com/provider-fallback"
	provider := &fallingBackAudioQualityProvider{available: map[string]string{"auto": fallbackURL}}
	got, err := downloadURLWithQualityFallback(provider, &model.Song{Source: "netease"}, "auto")
	if err != nil || got != fallbackURL {
		t.Fatalf("download URL = %q, %v; want %q", got, err, fallbackURL)
	}
	if want := []string{"master", "spatial", "hires", "lossless", "high", "higher", "standard", "auto"}; !slices.Equal(provider.calls, want) {
		t.Fatalf("fallback calls = %v, want %v", provider.calls, want)
	}
}

func TestAvailableAudioQualityPrefersCompatibleNeteaseFallback(t *testing.T) {
	options := []model.AudioQualityOption{
		{Value: model.AudioQualityVivid},
		{Value: model.AudioQualityAtmos},
		{Value: model.AudioQualityLossless},
	}
	tests := []struct {
		name      string
		source    string
		requested model.AudioQuality
		options   []model.AudioQualityOption
		want      model.AudioQuality
	}{
		{"compatible fallback", "netease", model.AudioQualityMaster, options, model.AudioQualityLossless},
		{"requested immersive tier", "netease", model.AudioQualityAtmos, options, model.AudioQualityAtmos},
		{"only immersive tiers", "netease", model.AudioQualityMaster, options[:2], model.AudioQualityVivid},
		{"no advertised tiers", "netease", model.AudioQualityMaster, nil, model.AudioQualityAuto},
		{"other source", "qq", model.AudioQualityMaster, options, model.AudioQualityVivid},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := availableAudioQuality(test.source, test.requested, test.options); got != test.want {
				t.Fatalf("available quality = %q, want %q", got, test.want)
			}
		})
	}
}

func TestStrictAudioQualityPolicyDisablesDownwardFallback(t *testing.T) {
	t.Run("explicit tier fails without trying lower qualities", func(t *testing.T) {
		for _, source := range []string{"qq", "netease"} {
			song := &model.Song{Source: source}
			order, err := audioQualityResolutionOrder(song, string(model.AudioQualityLossless), false)
			if err != nil {
				t.Fatalf("%s audioQualityResolutionOrder() error = %v", source, err)
			}
			wantOrder := []model.AudioQuality{model.AudioQualityLossless}
			if !slices.Equal(order, wantOrder) {
				t.Fatalf("%s strict order = %v, want %v", source, order, wantOrder)
			}

			provider := &fallingBackAudioQualityProvider{
				available: map[string]string{
					"high":     "https://example.com/fallback.ogg",
					"standard": "https://example.com/fallback.mp3",
				},
			}
			got, err := downloadURLWithQualityPolicy(provider, song, string(model.AudioQualityLossless), false)
			if err == nil || got != "" {
				t.Fatalf("%s strict download = (%q, %v), want error without fallback", source, got, err)
			}
			if !errors.Is(err, ErrStrictAudioQualityUnavailable) {
				t.Fatalf("%s strict error = %v, want ErrStrictAudioQualityUnavailable", source, err)
			}
			if !slices.Equal(provider.calls, []string{"lossless"}) {
				t.Fatalf("%s strict provider calls = %v, want [lossless]", source, provider.calls)
			}

			// Fallback-enabled mode (playback / default) still falls back to lower tier.
			providerFallback := &fallingBackAudioQualityProvider{
				available: map[string]string{
					"high": "https://example.com/fallback.ogg",
				},
			}
			gotFallback, err := downloadURLWithQualityPolicy(providerFallback, song, string(model.AudioQualityLossless), true)
			if err != nil || gotFallback != "https://example.com/fallback.ogg" {
				t.Fatalf("%s fallback download = (%q, %v), want fallback.ogg", source, gotFallback, err)
			}
		}
	})

	t.Run("explicit tier succeeds when requested quality exists", func(t *testing.T) {
		provider := &fallingBackAudioQualityProvider{
			available: map[string]string{
				"lossless": "https://example.com/track.flac",
				"high":     "https://example.com/track.ogg",
			},
		}
		got, err := downloadURLWithQualityPolicy(provider, &model.Song{Source: "qq"}, string(model.AudioQualityLossless), false)
		if err != nil || got != "https://example.com/track.flac" {
			t.Fatalf("strict lossless = (%q, %v), want track.flac", got, err)
		}
		if !slices.Equal(provider.calls, []string{"lossless"}) {
			t.Fatalf("provider calls = %v, want [lossless]", provider.calls)
		}
	})

	t.Run("auto quality keeps normal resolution even in strict mode", func(t *testing.T) {
		qqOrder, err := audioQualityResolutionOrder(&model.Song{Source: "qq"}, "auto", false)
		if err != nil || !slices.Equal(qqOrder, []model.AudioQuality{model.AudioQualityAuto}) {
			t.Fatalf("qq strict auto order = %v, %v; want [auto]", qqOrder, err)
		}
		neteaseOrder, err := audioQualityResolutionOrder(&model.Song{Source: "netease"}, "auto", false)
		if err != nil || len(neteaseOrder) < 2 {
			t.Fatalf("netease strict auto order = %v, %v; want multi-tier auto order", neteaseOrder, err)
		}
	})
}
