package core

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/guohuiyuan/music-lib/model"
)

// ErrStrictAudioQualityUnavailable indicates that the explicitly requested
// non-auto audio quality tier was unavailable while downward fallback was
// disabled.
var ErrStrictAudioQualityUnavailable = errors.New("requested audio quality unavailable")

type audioQualityCacheEntry struct {
	options []model.AudioQualityOption
	warning string
	err     error
}

type audioQualityInflight struct {
	done   chan struct{}
	result audioQualityCacheEntry
}

var audioQualityOptionsCache = struct {
	sync.Mutex
	entries  map[string]audioQualityCacheEntry
	inflight map[string]*audioQualityInflight
}{
	entries:  make(map[string]audioQualityCacheEntry),
	inflight: make(map[string]*audioQualityInflight),
}

type accountAudioQualityProvider interface {
	AvailableQualityOptions() ([]model.AudioQualityOption, error)
	GetDownloadURLWithQuality(s *model.Song, quality string) (string, error)
}

var audioQualitySourceNames = []string{
	"qq",
	"netease",
	"kugou",
	"kuwo",
	"migu",
	"soda",
	"qianqian",
	"apple",
	"spotify",
	"fivesing",
	"jamendo",
	"joox",
	"bilibili",
}

func audioQualitySourceFor(source string) (sourceDefinition, string, bool) {
	source = strings.ToLower(strings.TrimSpace(source))
	definition, ok := audioQualitySources[source]
	return definition, source, ok
}

func audioQualityChoicesForSource(source string) ([]model.AudioQualityOption, bool) {
	definition, _, ok := audioQualitySourceFor(source)
	if !ok || definition.choices == nil {
		return nil, false
	}
	return append([]model.AudioQualityOption(nil), definition.choices()...), true
}

// GetAllAudioQualityChoices returns the complete quality taxonomy exposed by
// every supported source. These choices are independent of the current cookie;
// GetAudioQualityOptions reports which of them the cookie can actually use.
func GetAllAudioQualityChoices() map[string][]model.AudioQualityOption {
	choices := make(map[string][]model.AudioQualityOption, len(audioQualitySourceNames))
	for _, source := range audioQualitySourceNames {
		if options, ok := audioQualityChoicesForSource(source); ok {
			choices[source] = options
		}
	}
	return choices
}

func audioQualityProviderForSource(source, cookie string) (accountAudioQualityProvider, bool) {
	definition, _, ok := audioQualitySourceFor(source)
	if !ok || definition.provider == nil {
		return nil, false
	}
	return definition.provider(cookie), true
}

func resolveSongAudioQuality(song *model.Song, requestedQuality, configuredQuality string) string {
	if song != nil && song.Extra != nil {
		if override := strings.TrimSpace(song.Extra["quality"]); override != "" {
			return override
		}
	}
	if requested := strings.TrimSpace(requestedQuality); requested != "" {
		return requested
	}
	return strings.TrimSpace(configuredQuality)
}

// ResolveSongAudioQuality applies the request, per-song override, and
// source-specific Web setting in a stable precedence order.
func ResolveSongAudioQuality(song *model.Song, requestedQuality string) string {
	source := ""
	if song != nil {
		source = song.Source
	}
	return resolveSongAudioQuality(
		song,
		requestedQuality,
		AudioQualityDefaultForSource(source),
	)
}

// LoadSourceCookies starts the QQ account check when credentials are loaded.
// The settings page shares the same cached result and in-flight request.
func LoadSourceCookies() {
	CM.Load()
	if strings.TrimSpace(CM.Get("qq")) != "" {
		go GetAudioQualityOptions("qq")
	}
}

// GetAudioQualityOptions returns the selectable qualities for a source using
// the currently configured cookie. Account warnings are shown in settings
// without preventing the use of verified fallback tiers.
func GetAudioQualityOptions(source string) ([]model.AudioQualityOption, error) {
	result := audioQualityReport(source)
	return result.options, result.err
}

func audioQualityReport(source string) audioQualityCacheEntry {
	source = strings.ToLower(strings.TrimSpace(source))
	cookie := strings.TrimSpace(CM.Get(source))
	provider, ok := audioQualityProviderForSource(source, cookie)
	if !ok {
		return audioQualityCacheEntry{}
	}
	return getAudioQualityOptionsWithProvider(source, cookie, provider)
}

func getAudioQualityOptionsWithProvider(
	source string,
	cookie string,
	provider accountAudioQualityProvider,
) audioQualityCacheEntry {
	cacheKey := audioQualityCacheKey(source, cookie)

	audioQualityOptionsCache.Lock()
	if cached, exists := audioQualityOptionsCache.entries[cacheKey]; exists {
		audioQualityOptionsCache.Unlock()
		return cached.clone()
	}
	if pending := audioQualityOptionsCache.inflight[cacheKey]; pending != nil {
		audioQualityOptionsCache.Unlock()
		<-pending.done
		return pending.result.clone()
	}
	pending := &audioQualityInflight{done: make(chan struct{})}
	audioQualityOptionsCache.inflight[cacheKey] = pending
	audioQualityOptionsCache.Unlock()

	options, err := provider.AvailableQualityOptions()
	result := audioQualityCacheEntry{options: options, err: err}
	if source == "qq" {
		if reporter, ok := provider.(interface{ QualityWarning() string }); ok {
			result.warning = reporter.QualityWarning()
		}
	}

	audioQualityOptionsCache.Lock()
	// QQ sends login, membership and quality checks in one request per cookie.
	if err == nil || source == "qq" {
		audioQualityOptionsCache.entries[cacheKey] = result
	}
	pending.result = result
	delete(audioQualityOptionsCache.inflight, cacheKey)
	close(pending.done)
	audioQualityOptionsCache.Unlock()
	return result.clone()
}

func (entry audioQualityCacheEntry) clone() audioQualityCacheEntry {
	entry.options = append([]model.AudioQualityOption(nil), entry.options...)
	return entry
}

func audioQualityCacheKey(source, cookie string) string {
	sum := sha256.Sum256([]byte(cookie))
	return source + "\x00" + fmt.Sprintf("%x", sum)
}

// GetAllAudioQualityOptions probes supported sources in parallel and returns
// the source-specific options and non-fatal warnings.
func GetAllAudioQualityOptions() (map[string][]model.AudioQualityOption, map[string]string) {
	optionsBySource := make(map[string][]model.AudioQualityOption, len(audioQualitySourceNames))
	warnings := make(map[string]string)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, source := range audioQualitySourceNames {
		source := source
		wg.Add(1)
		go func() {
			defer wg.Done()
			result := audioQualityReport(source)
			mu.Lock()
			defer mu.Unlock()
			optionsBySource[source] = result.options
			if result.warning != "" {
				warnings[source] = result.warning
			} else if result.err != nil {
				warnings[source] = result.err.Error()
			}
		}()
	}
	wg.Wait()
	return optionsBySource, warnings
}

// ResolveAvailableSongAudioQuality returns the requested tier when it is
// usable, otherwise the best advertised fallback tier for that source.
func ResolveAvailableSongAudioQuality(song *model.Song, requestedQuality string) (string, error) {
	quality := ResolveSongAudioQuality(song, requestedQuality)
	normalized, ok := model.NormalizeAudioQuality(quality)
	if !ok {
		return "", fmt.Errorf("unsupported audio quality: %s", quality)
	}
	if normalized == model.AudioQualityAuto || song == nil {
		return string(normalized), nil
	}

	options, err := GetAudioQualityOptions(song.Source)
	if err != nil {
		return "", err
	}
	return string(availableAudioQuality(song.Source, normalized, options)), nil
}

func availableAudioQuality(source string, requested model.AudioQuality, options []model.AudioQualityOption) model.AudioQuality {
	preferred := model.AudioQuality("")
	isNetease := strings.EqualFold(strings.TrimSpace(source), "netease")
	for _, option := range options {
		if option.Value == requested {
			return requested
		}
		if preferred == "" && (!isNetease || !neteaseImmersiveOnlyQualities[option.Value]) {
			preferred = option.Value
		}
	}
	if preferred != "" {
		return preferred
	}
	if len(options) == 0 {
		return model.AudioQualityAuto
	}
	return options[0].Value
}

func audioQualityFallbackOrder(song *model.Song, requestedQuality string) ([]model.AudioQuality, error) {
	return audioQualityResolutionOrder(song, requestedQuality, true)
}

func audioQualityResolutionOrder(song *model.Song, requestedQuality string, allowFallback bool) ([]model.AudioQuality, error) {
	quality := ResolveSongAudioQuality(song, requestedQuality)
	normalized, ok := model.NormalizeAudioQuality(quality)
	if !ok {
		return nil, fmt.Errorf("unsupported audio quality: %s", quality)
	}
	isNetease := song != nil && strings.EqualFold(strings.TrimSpace(song.Source), "netease")
	if normalized == model.AudioQualityAuto && !isNetease {
		return []model.AudioQuality{model.AudioQualityAuto}, nil
	}
	if song == nil {
		return nil, fmt.Errorf("song is nil")
	}

	choices, ok := audioQualityChoicesForSource(song.Source)
	if !ok || len(choices) == 0 {
		return nil, fmt.Errorf("audio quality choices are unavailable for source %s", song.Source)
	}
	if normalized == model.AudioQualityAuto {
		return neteaseAutoFallbackOrder(song, choices), nil
	}
	for index, option := range choices {
		if option.Value != normalized {
			continue
		}
		if !allowFallback {
			return []model.AudioQuality{normalized}, nil
		}
		order := make([]model.AudioQuality, 0, len(choices)-index)
		for _, fallback := range choices[index:] {
			order = append(order, fallback.Value)
		}
		return preferCompatibleFallbackQualities(song.Source, order), nil
	}
	return nil, fmt.Errorf(
		"audio quality %s is not supported by source %s",
		normalized,
		song.Source,
	)
}

// neteaseImmersiveOnlyQualities can return Audio Vivid (MP4/av3a) streams.
// Prefer compatible tiers when falling back automatically.
var neteaseImmersiveOnlyQualities = map[model.AudioQuality]bool{
	model.AudioQualityVivid: true,
	model.AudioQualityAtmos: true,
}

func neteaseAutoFallbackOrder(song *model.Song, choices []model.AudioQualityOption) []model.AudioQuality {
	// Preserve explicit provider-level hints, including the distinction between
	// sky and jyeffect that the shared spatial tier combines.
	level := strings.TrimSpace(song.Extra["netease_level"])
	if level == "" {
		level = strings.TrimSpace(song.Extra["level"])
	}
	switch strings.ToLower(level) {
	case "standard", "higher", "exhigh", "lossless", "hires", "dolby", "vivid", "sky", "jyeffect", "jymaster":
		return []model.AudioQuality{model.AudioQualityAuto}
	}

	order := make([]model.AudioQuality, 0, len(choices))
	for _, option := range choices {
		if !neteaseImmersiveOnlyQualities[option.Value] {
			order = append(order, option.Value)
		}
	}
	// The provider's auto path still supplies immersive tiers and the legacy
	// WEAPI URL fallback after the compatible tiers have been tried.
	return append(order, model.AudioQualityAuto)
}

// preferCompatibleFallbackQualities keeps the requested tier first and moves
// AV3A-only immersive tiers behind the playable fidelity ladder. This keeps a
// master/lossless request from silently producing an unplayable M4A when the
// requested tier is missing from a particular track.
func preferCompatibleFallbackQualities(source string, order []model.AudioQuality) []model.AudioQuality {
	if len(order) < 2 || !strings.EqualFold(strings.TrimSpace(source), "netease") {
		return order
	}
	playable := make([]model.AudioQuality, 0, len(order)-1)
	immersive := make([]model.AudioQuality, 0, 2)
	for _, quality := range order[1:] {
		if neteaseImmersiveOnlyQualities[quality] {
			immersive = append(immersive, quality)
			continue
		}
		playable = append(playable, quality)
	}
	if len(immersive) == 0 {
		return order
	}
	preferred := make([]model.AudioQuality, 0, len(order))
	preferred = append(preferred, order[0])
	preferred = append(preferred, playable...)
	preferred = append(preferred, immersive...)
	return preferred
}

func resolveWithAudioQualityFallback[T any](
	song *model.Song,
	requestedQuality string,
	resolve func(string) (T, error),
	valid func(T) bool,
) (T, error) {
	return resolveWithAudioQualityPolicy(song, requestedQuality, true, resolve, valid)
}

func resolveWithAudioQualityPolicy[T any](
	song *model.Song,
	requestedQuality string,
	allowFallback bool,
	resolve func(string) (T, error),
	valid func(T) bool,
) (T, error) {
	var zero T
	order, err := audioQualityResolutionOrder(song, requestedQuality, allowFallback)
	if err != nil {
		return zero, err
	}

	var lastErr error
	for _, quality := range order {
		value, resolveErr := resolve(string(quality))
		if resolveErr == nil && valid(value) {
			return value, nil
		}
		if resolveErr != nil {
			lastErr = resolveErr
		} else {
			lastErr = fmt.Errorf("source returned an empty result for quality %s", quality)
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no playable quality was found")
	}
	if !allowFallback && len(order) == 1 && order[0] != model.AudioQualityAuto {
		return zero, fmt.Errorf(
			"%w (%s): %w",
			ErrStrictAudioQualityUnavailable,
			order[0],
			lastErr,
		)
	}
	return zero, fmt.Errorf(
		"audio unavailable from quality %s downward: %w",
		order[0],
		lastErr,
	)
}

func downloadURLWithQualityFallback(
	provider accountAudioQualityProvider,
	song *model.Song,
	requestedQuality string,
) (string, error) {
	return downloadURLWithQualityPolicy(provider, song, requestedQuality, true)
}

func downloadURLWithQualityPolicy(
	provider accountAudioQualityProvider,
	song *model.Song,
	requestedQuality string,
	allowFallback bool,
) (string, error) {
	return resolveWithAudioQualityPolicy(
		song,
		requestedQuality,
		allowFallback,
		func(quality string) (string, error) {
			return provider.GetDownloadURLWithQuality(song, quality)
		},
		func(downloadURL string) bool {
			return strings.TrimSpace(downloadURL) != ""
		},
	)
}
