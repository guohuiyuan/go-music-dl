package core

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guohuiyuan/go-music-dl/internal/safefetch"
	"github.com/guohuiyuan/music-lib/migu"
	"github.com/guohuiyuan/music-lib/model"
	"github.com/guohuiyuan/music-lib/soda"
	"github.com/guohuiyuan/music-lib/utils"
)

type DownloadedSong struct {
	Data        []byte
	Ext         string
	ContentType string
	Filename    string
	SavedPath   string
	Lyric       string
	LyricPath   string
	Warning     string
	Skipped     bool // 因已存在而跳过下载
}

func DownloadSongData(song *model.Song, withCover bool, withLyrics bool) (*DownloadedSong, error) {
	return DownloadSongDataWithTemplate(song, withCover, withLyrics, DefaultDownloadFilenameTemplate)
}

func DownloadSongDataWithTemplate(song *model.Song, withCover bool, withLyrics bool, filenameTemplate string) (*DownloadedSong, error) {
	return downloadSongDataWithTemplate(song, withCover, withLyrics, withLyrics, filenameTemplate)
}

func downloadSongDataWithTemplate(song *model.Song, withCover, fetchLyrics, embedLyrics bool, filenameTemplate string) (*DownloadedSong, error) {
	if song == nil {
		return nil, errors.New("song is nil")
	}
	if strings.TrimSpace(song.ID) == "" || strings.TrimSpace(song.Source) == "" {
		return nil, errors.New("missing song id or source")
	}

	normalized := *song
	normalized.Name = strings.TrimSpace(normalized.Name)
	normalized.Artist = strings.TrimSpace(normalized.Artist)
	normalized.Album = strings.TrimSpace(normalized.Album)
	if normalized.Name == "" {
		normalized.Name = "Unknown"
	}
	if normalized.Artist == "" {
		normalized.Artist = "Unknown"
	}

	audioData, contentType, err := fetchSongAudio(&normalized)
	if err != nil {
		return nil, err
	}

	signatureExt := DetectAudioExtBySignature(audioData)
	ext := signatureExt
	if ext == "" {
		ext = DetectAudioExtByContentType(contentType)
	}
	if ext == "" {
		ext = DetectAudioExt(audioData)
	}

	if normalized.Source == "qq" {
		fillQQMetadata(&normalized, withCover)
	}

	var lyric string
	if fetchLyrics {
		if lyricFn := GetLyricFunc(normalized.Source); lyricFn != nil {
			lyric, _ = lyricFn(&normalized)
		}
	}

	var coverData []byte
	var coverMime string
	if withCover {
		fetch := safefetch.FetchImage
		if normalized.Source == "qq" {
			fetch = safefetch.FetchJPEG
		}
		coverData, coverMime = downloadCover(&normalized, fetch)
	}

	finalData := audioData
	warning := ""
	lyricForEmbedding := ""
	if embedLyrics {
		lyricForEmbedding = LRCForExport(lyric, GetWebSettings().LyricSaveFormat)
	}
	if (ext == "mp3" || ext == "flac" || ext == "m4a" || ext == "wma") && (normalized.Album != "" || metadataYear(&normalized) != "" || lyricForEmbedding != "" || len(coverData) > 0) {
		// A quality fallback can change the container from the catalog's hint.
		normalized.Ext = ext
		embeddedData, embedErr := EmbedSongMetadata(audioData, &normalized, lyricForEmbedding, coverData, coverMime)
		switch {
		case embedErr == nil:
			finalData = embeddedData
		case errors.Is(embedErr, ErrFFmpegNotFound):
			warning = "ffmpeg not found, metadata embedding skipped"
		default:
			warning = "metadata embedding failed, using original audio"
		}
	}

	if ext == "" {
		ext = DetectAudioExt(finalData)
	}

	return &DownloadedSong{
		Data:        finalData,
		Ext:         ext,
		ContentType: AudioMimeByExt(ext),
		Filename:    BuildDownloadFilename(&normalized, ext, filenameTemplate),
		Lyric:       lyric,
		Warning:     warning,
	}, nil
}

func SaveSongToFile(song *model.Song, outDir string, withCover bool, withLyrics bool) (*DownloadedSong, error) {
	return SaveSongToFileWithTemplate(song, outDir, withCover, withLyrics, DefaultDownloadFilenameTemplate)
}

func SaveSongToFileWithTemplate(song *model.Song, outDir string, withCover bool, withLyrics bool, filenameTemplate string) (*DownloadedSong, error) {
	settings := GetWebSettings()
	return saveSongToFileWithTemplate(song, outDir, withCover, withLyrics, filenameTemplate, settings.DownloadLyricsToLocal)
}

// SaveSongToFileWithoutLyricsSidecar is for internal audio staging such as
// video rendering. It never fetches or writes a sidecar LRC, even when the
// download setting is enabled, and avoids leaving staging files behind.
func SaveSongToFileWithoutLyricsSidecar(song *model.Song, outDir string, withCover bool, withLyrics bool, filenameTemplate string) (*DownloadedSong, error) {
	return saveSongToFileWithTemplate(song, outDir, withCover, withLyrics, filenameTemplate, false)
}

func saveSongToFileWithTemplate(song *model.Song, outDir string, withCover bool, withLyrics bool, filenameTemplate string, exportLyrics bool) (*DownloadedSong, error) {
	result, err := downloadSongDataWithTemplate(
		song,
		withCover,
		withLyrics || exportLyrics,
		withLyrics,
		filenameTemplate,
	)
	if err != nil {
		return nil, err
	}
	return saveDownloadedSongToFileWithLyricSidecar(result, outDir, exportLyrics)
}

func saveDownloadedSongToFile(result *DownloadedSong, outDir string) (*DownloadedSong, error) {
	return saveDownloadedSongToFileWithLyricSidecar(result, outDir, GetWebSettings().DownloadLyricsToLocal)
}

func saveDownloadedSongToFileWithLyricSidecar(result *DownloadedSong, outDir string, exportLyrics bool) (*DownloadedSong, error) {
	if result == nil {
		return nil, errors.New("download result is nil")
	}

	targetDir := DownloadDirOrDefault(outDir)

	if err := os.MkdirAll(targetDir, DownloadDirMode()); err != nil {
		return nil, err
	}

	fileName := sanitizeDownloadRelativePath(result.Filename)
	filePath := filepath.Join(targetDir, fileName)
	if err := os.MkdirAll(filepath.Dir(filePath), DownloadDirMode()); err != nil {
		return nil, err
	}
	// Commit only a complete file. A killed download must not leave a partial
	// audio file that a later local-library scan could mistake for a success.
	temporary, err := os.CreateTemp(filepath.Dir(filePath), ".musicdl-*.part")
	if err != nil {
		return nil, err
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if _, err = temporary.Write(result.Data); err != nil {
		_ = temporary.Close()
		return nil, err
	}
	if err = temporary.Chmod(DownloadFileMode()); err != nil {
		_ = temporary.Close()
		return nil, err
	}
	if err = temporary.Sync(); err != nil {
		_ = temporary.Close()
		return nil, err
	}
	if err = temporary.Close(); err != nil {
		return nil, err
	}

	lrc := ""
	lyricExt := "." + LyricExtLRC
	if exportLyrics && strings.TrimSpace(result.Lyric) != "" {
		settings := GetWebSettings()
		lrc = LRCForExport(result.Lyric, settings.LyricSaveFormat)
		lyricExt = LyricExportExt(lrc, settings)
	}

	fileName, filePath, err = commitDownloadTempFile(temporaryPath, targetDir, fileName)
	if err != nil {
		return nil, err
	}

	result.Filename = fileName
	result.SavedPath = filePath
	saveDownloadedSongLyricSidecar(result, lrc, lyricExt)
	return result, nil
}

var (
	linkDownloadFile          = os.Link
	openExclusiveDownloadFile = func(path string) (*os.File, error) {
		return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, DownloadFileMode())
	}
	downloadAudioExts = []string{".flac", ".mp3", ".m4a", ".wav", ".ogg", ".wma", ".aac"}
)

func commitDownloadTempFile(tempPath, targetDir, fileName string) (string, string, error) {
	ext := filepath.Ext(fileName)
	stem := strings.TrimSuffix(fileName, ext)
	for attempt := 1; attempt <= 10000; attempt++ {
		rel := fileName
		if attempt > 1 {
			rel = fmt.Sprintf("%s (%d)%s", stem, attempt, ext)
		}
		candidate := filepath.Join(targetDir, rel)
		err := commitAudioCandidate(tempPath, candidate, attempt == 1)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", "", err
		}
		return rel, candidate, nil
	}
	return "", "", fmt.Errorf("too many filename collisions for %s", fileName)
}

// Audio formats share a lyric path. Reserve the stem across writers until the
// audio exists, even if this track has no lyrics. Never expose a provisional LRC.
func commitAudioCandidate(tempPath, candidate string, original bool) error {
	stem := strings.TrimSuffix(candidate, filepath.Ext(candidate))
	// A fixed-length name also works for filenames near the filesystem limit.
	key := sha256.Sum256([]byte(strings.ToLower(filepath.Base(stem))))
	lockPath := filepath.Join(filepath.Dir(candidate), fmt.Sprintf(".musicdl-%x.lock", key[:16]))
	lock, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(lockPath) }()
	if err := lock.Close(); err != nil {
		return err
	}
	if sibling, err := hasSiblingAudioFile(candidate); err != nil {
		return err
	} else if sibling {
		return os.ErrExist
	}
	// A standalone user LRC/ELRC can belong to the original name, but never adopt
	// an unrelated sidecar while choosing a numbered alternative.
	if !original {
		for _, lyricExt := range []string{"." + LyricExtLRC, "." + LyricExtELRC} {
			if _, err := os.Lstat(stem + lyricExt); err == nil {
				return os.ErrExist
			} else if !os.IsNotExist(err) {
				return err
			}
		}
	}
	if err := linkDownloadFile(tempPath, candidate); err == nil || errors.Is(err, os.ErrExist) {
		return err
	}
	return commitExclusiveCopy(tempPath, candidate)
}

func hasSiblingAudioFile(candidatePath string) (bool, error) {
	ext := filepath.Ext(candidatePath)
	stemPath := strings.TrimSuffix(candidatePath, ext)
	lowerExt := strings.ToLower(ext)
	for _, otherExt := range downloadAudioExts {
		if otherExt == lowerExt {
			continue
		}
		if _, err := os.Stat(stemPath + otherExt); err == nil {
			return true, nil
		} else if !os.IsNotExist(err) {
			return false, err
		}
	}
	return false, nil
}

func commitExclusiveCopy(tempPath, candidatePath string) error {
	dst, err := openExclusiveDownloadFile(candidatePath)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		_ = dst.Close()
		if !keep {
			_ = os.Remove(candidatePath)
		}
	}()

	src, err := os.Open(tempPath)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	if _, err := io.Copy(dst, src); err != nil {
		return err
	}
	if err := dst.Sync(); err != nil {
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	keep = true
	return nil
}

func BuildDownloadFilename(song *model.Song, ext string, filenameTemplate string) string {
	filename, _ := buildDownloadFilenameWithFallback(song, ext, filenameTemplate)
	return filename
}

func buildDownloadFilenameWithFallback(song *model.Song, ext string, filenameTemplate string) (string, bool) {
	template := strings.TrimSpace(filenameTemplate)
	if template == "" {
		template = DefaultDownloadFilenameTemplate
	}
	ext = strings.TrimSpace(strings.TrimPrefix(ext, "."))

	name := "Unknown"
	artist := "Unknown"
	albumArtist := "Unknown"
	album := ""
	track := ""
	source := ""
	id := ""
	if song != nil {
		settings := GetWebSettings()
		if settings.NormalizeChineseVariants {
			song = NormalizeSongForDownload(song)
		}
		if strings.TrimSpace(song.Name) != "" {
			name = strings.TrimSpace(song.Name)
		}
		if strings.TrimSpace(song.Artist) != "" {
			artist = strings.TrimSpace(song.Artist)
		}
		albumArtist = downloadAlbumArtist(song)
		if settings.NormalizeChineseVariants {
			albumArtist = normalizeVariantText(albumArtist)
		}
		if sep := settings.DownloadArtistSeparator; sep != "" {
			artist = joinDownloadArtists(artist, sep)
			albumArtist = joinDownloadArtists(albumArtist, sep)
		}
		album = strings.TrimSpace(song.Album)
		track = DownloadTrackNumber(song)
		source = strings.TrimSpace(song.Source)
		id = strings.TrimSpace(song.ID)
	}
	name = sanitizeDownloadTemplateValue(name, "Unknown")
	artist = sanitizeDownloadTemplateValue(artist, "Unknown")
	albumArtist = sanitizeDownloadTemplateValue(albumArtist, "Unknown")
	album = sanitizeDownloadTemplateValue(album, "")
	track = sanitizeDownloadTemplateValue(track, "")
	source = sanitizeDownloadTemplateValue(source, "")
	id = sanitizeDownloadTemplateValue(id, "")

	if track == "" && strings.Contains(template, "{track}") {
		template = stripEmptyTrackToken(template)
	}
	hasExtToken := strings.Contains(template, "{ext}")
	replacer := strings.NewReplacer(
		"{name}", name,
		"{artist}", artist,
		"{album_artist}", albumArtist,
		"{album}", album,
		"{track}", track,
		"{source}", source,
		"{id}", id,
		"{ext}", ext,
	)
	rendered := replacer.Replace(template)
	rendered = strings.ReplaceAll(strings.TrimSpace(rendered), "\\", "/")
	rawParts := strings.Split(rendered, "/")
	dirParts := make([]string, 0, len(rawParts))
	for _, part := range rawParts[:len(rawParts)-1] {
		part = sanitizeDownloadPathSegment(part)
		if part == "" || part == "." || part == ".." {
			continue
		}
		dirParts = append(dirParts, part)
	}

	filePart := rawParts[len(rawParts)-1]
	if hasExtToken && ext != "" {
		suffix := "." + ext
		if strings.HasSuffix(strings.ToLower(filePart), strings.ToLower(suffix)) {
			stem := sanitizeDownloadPathSegment(filePart[:len(filePart)-len(suffix)])
			if stem == "" || stem == "." || stem == ".." {
				filePart = ""
			} else {
				filePart = sanitizeDownloadPathSegment(filePart)
			}
		} else {
			filePart = sanitizeDownloadPathSegment(filePart)
		}
	} else {
		stem := sanitizeDownloadPathSegment(filePart)
		if stem == "" || stem == "." || stem == ".." {
			filePart = ""
		} else {
			if ext != "" {
				filePart += "." + ext
			}
			filePart = sanitizeDownloadPathSegment(filePart)
		}
	}

	usedFallback := false
	if filePart == "" || filePart == "." || filePart == ".." {
		usedFallback = true
		fallback := sanitizeDownloadPathSegment(replacer.Replace(strings.TrimSpace(DefaultDownloadFilenameTemplate)))
		if fallback == "" || fallback == "." || fallback == ".." {
			fallback = "download"
		}
		if ext != "" {
			fallback += "." + ext
		}
		filePart = sanitizeDownloadPathSegment(fallback)
	}

	return filepath.Join(append(dirParts, filePart)...), usedFallback
}

// Keep the original credit order and punctuation in names such as AC/DC
// and R&B. Only filename template fields use the configured separator.
func joinDownloadArtists(credit, separator string) string {
	var names []string
	start := 0
	for i, r := range credit {
		switch r {
		case '、', ',', '，', ';', '；', '|':
		case '/', '／', '&', '＆':
			left, _ := utf8.DecodeLastRuneInString(credit[:i])
			right, _ := utf8.DecodeRuneInString(credit[i+utf8.RuneLen(r):])
			if !unicode.IsSpace(left) && !unicode.IsSpace(right) &&
				!unicode.In(left, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) &&
				!unicode.In(right, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
				continue
			}
		default:
			continue
		}
		if name := strings.TrimSpace(credit[start:i]); name != "" {
			names = append(names, name)
		}
		start = i + utf8.RuneLen(r)
	}
	if name := strings.TrimSpace(credit[start:]); name != "" {
		names = append(names, name)
	}
	if len(names) < 2 {
		return credit
	}
	return strings.Join(names, separator)
}

func downloadAlbumArtist(song *model.Song) string {
	if song == nil {
		return ""
	}
	for _, key := range []string{
		"album_artist",
		"albumArtist",
		"albumartist",
		"album-artist",
		"album artist",
	} {
		if value := strings.TrimSpace(song.Extra[key]); value != "" {
			return value
		}
	}
	return strings.TrimSpace(song.Artist)
}

// DownloadTrackNumber returns the formatted track number (zero-padded to at
// least two digits) from song.Extra, or "" when no valid positive track number
// is present.
func DownloadTrackNumber(song *model.Song) string {
	if song == nil {
		return ""
	}
	for _, key := range []string{
		"track",
		"track_number",
		"trackNumber",
		"tracknumber",
		"track-number",
		"track number",
		"track_no",
		"trackNo",
	} {
		if formatted := formatDownloadTrackNumber(song.Extra[key]); formatted != "" {
			return formatted
		}
	}
	return ""
}

func formatDownloadTrackNumber(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if slash := strings.IndexByte(value, '/'); slash >= 0 {
		value = strings.TrimSpace(value[:slash])
	}
	if value == "" {
		return ""
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return ""
		}
	}
	num, err := strconv.Atoi(value)
	if err != nil || num <= 0 {
		return ""
	}
	width := 2
	if len(value) > width && len(value) <= 6 {
		width = len(value)
	}
	return fmt.Sprintf("%0*d", width, num)
}

// stripEmptyTrackToken removes "{track}" together with its adjacent separator
// inside each path segment when track metadata is unavailable, preventing
// stray leading/duplicate punctuation like "- Song.flac" or "Artist -  - Song.flac".
func stripEmptyTrackToken(template string) string {
	normalized := strings.ReplaceAll(template, "\\", "/")
	parts := strings.Split(normalized, "/")
	for i, part := range parts {
		if strings.Contains(part, "{track}") {
			parts[i] = stripEmptyTrackSegment(part)
		}
	}
	return strings.Join(parts, "/")
}

func stripEmptyTrackSegment(segment string) string {
	extSuffix := ""
	if strings.HasSuffix(segment, ".{ext}") {
		extSuffix = ".{ext}"
		segment = segment[:len(segment)-len(".{ext}")]
	}
	for {
		idx := strings.Index(segment, "{track}")
		if idx < 0 {
			break
		}
		before := segment[:idx]
		after := segment[idx+len("{track}"):]
		if trimmedAfter, ok := trimTrackSeparatorPrefix(after); ok && (trimmedAfter != "" || strings.TrimSpace(before) == "") {
			segment = before + trimmedAfter
			continue
		}
		if trimmedBefore, ok := trimTrackSeparatorSuffix(before); ok && (trimmedBefore != "" || strings.TrimSpace(after) == "") {
			segment = trimmedBefore + after
			continue
		}
		segment = before + after
	}
	return segment + extSuffix
}

func trimTrackSeparatorPrefix(s string) (string, bool) {
	i := 0
	for i < len(s) && s[i] == ' ' {
		i++
	}
	if i < len(s) && (s[i] == '-' || s[i] == '_' || s[i] == '.') {
		i++
		for i < len(s) && s[i] == ' ' {
			i++
		}
		return s[i:], true
	}
	if i > 0 {
		return s[i:], true
	}
	return s, false
}

func trimTrackSeparatorSuffix(s string) (string, bool) {
	i := len(s)
	for i > 0 && s[i-1] == ' ' {
		i--
	}
	if i > 0 && (s[i-1] == '-' || s[i-1] == '_' || s[i-1] == '.') {
		i--
		for i > 0 && s[i-1] == ' ' {
			i--
		}
		return s[:i], true
	}
	if i < len(s) {
		return s[:i], true
	}
	return s, false
}

func sanitizeDownloadRelativePath(name string) string {
	name = strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	parts := strings.Split(name, "/")
	safeParts := make([]string, 0, len(parts))
	for _, part := range parts {
		part = sanitizeDownloadPathSegment(part)
		if part == "" || part == "." || part == ".." {
			continue
		}
		safeParts = append(safeParts, part)
	}
	if len(safeParts) == 0 {
		return "download"
	}
	return filepath.Join(safeParts...)
}

func sanitizeDownloadTemplateValue(value string, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	value = sanitizeDownloadPathSegment(value)
	if value == "" {
		return fallback
	}
	return value
}

func sanitizeDownloadPathSegment(value string) string {
	value = strings.Trim(value, " .")
	if value == "" {
		return ""
	}
	return strings.Trim(utils.SanitizeFilename(value), " .")
}

// ResolveSodaDownloadInfo applies the configured or requested quality and
// falls back through lower Soda tiers when the requested stream is missing.
func ResolveSodaDownloadInfo(song *model.Song, requestedQuality string) (*soda.DownloadInfo, error) {
	cookie := CM.Get("soda")
	sodaInst := NewSodaClient(cookie)
	return resolveWithAudioQualityFallback(
		song,
		requestedQuality,
		func(quality string) (*soda.DownloadInfo, error) {
			return sodaInst.GetDownloadInfoWithQuality(song, quality)
		},
		func(info *soda.DownloadInfo) bool {
			return info != nil && strings.TrimSpace(info.URL) != ""
		},
	)
}

// FetchDecryptedSodaAudio 下载并解密 soda（汽水）加密音频流，返回明文音频字节。
func FetchDecryptedSodaAudio(song *model.Song) ([]byte, error) {
	info, err := ResolveSodaDownloadInfo(song, "")
	if err != nil {
		return nil, err
	}

	encryptedData, _, err := FetchBytesWithMime(info.URL, "soda")
	if err != nil {
		return nil, err
	}

	// 汽水 SEO 路径返回明文 m4a（无 play_auth），只需下载无需解密。
	if strings.TrimSpace(info.PlayAuth) == "" {
		return encryptedData, nil
	}
	return soda.DecryptAudio(encryptedData, info.PlayAuth)
}

// ResolveMiguDownloadInfo applies the configured or requested quality and
// falls back through lower Migu tiers when the requested stream is missing.
func ResolveMiguDownloadInfo(song *model.Song, requestedQuality string) (*migu.DownloadInfo, error) {
	miguInst := migu.New(CM.Get("migu"))
	return resolveWithAudioQualityFallback(
		song,
		requestedQuality,
		func(quality string) (*migu.DownloadInfo, error) {
			return miguInst.GetDownloadInfoWithQuality(song, quality)
		},
		func(info *migu.DownloadInfo) bool {
			return info != nil && strings.TrimSpace(info.URL) != ""
		},
	)
}

// FetchDecryptedMiguAudio downloads a Migu stream and decrypts Z3D output.
func FetchDecryptedMiguAudio(song *model.Song) ([]byte, error) {
	info, err := ResolveMiguDownloadInfo(song, "")
	if err != nil {
		return nil, err
	}
	return fetchMiguAudio(info)
}

func fetchMiguAudio(info *migu.DownloadInfo) ([]byte, error) {
	if info == nil {
		return nil, errors.New("migu download info is nil")
	}
	fileData, _, err := FetchBytesWithMime(info.URL, "migu")
	if err != nil {
		return nil, err
	}
	if !info.Encrypted {
		return fileData, nil
	}
	return migu.DecryptAudio(fileData, info.FileKey)
}

func fetchSongAudio(song *model.Song) ([]byte, string, error) {
	if song.Source == "soda" {
		finalData, err := FetchDecryptedSodaAudio(song)
		if err != nil {
			return nil, "", err
		}
		return finalData, "", nil
	}
	if song.Source == "migu" {
		finalData, err := FetchDecryptedMiguAudio(song)
		if err != nil {
			return nil, "", err
		}
		return finalData, "", nil
	}

	dlFunc := GetDownloadFunc(song.Source)
	if dlFunc == nil {
		return nil, "", fmt.Errorf("unsupported source: %s", song.Source)
	}

	urlStr, err := dlFunc(song)
	if err != nil {
		return nil, "", err
	}
	if urlStr == "" {
		return nil, "", errors.New("empty download url")
	}

	return FetchBytesWithMime(urlStr, song.Source)
}
