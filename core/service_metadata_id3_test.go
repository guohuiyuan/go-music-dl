package core

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/dhowden/tag"
	"github.com/guohuiyuan/music-lib/model"
)

// id3TestFrame is one frame read back by the minimal ID3v2 parser below. The
// parser deliberately re-implements the spec (including the per-version frame
// size encoding) instead of reusing the production helpers, so a symmetric bug
// in the writer cannot hide itself.
type id3TestFrame struct {
	ID      string
	Flags   [2]byte
	Payload []byte
}

func id3TestSynchsafe(raw []byte) (int, bool) {
	if len(raw) < 4 {
		return 0, false
	}
	if raw[0]&0x80 != 0 || raw[1]&0x80 != 0 || raw[2]&0x80 != 0 || raw[3]&0x80 != 0 {
		return 0, false
	}
	return int(raw[0])<<21 | int(raw[1])<<14 | int(raw[2])<<7 | int(raw[3]), true
}

// parseID3TestTag walks the leading ID3v2 tag byte by byte and fails the test on
// anything that would make a real player derail: unknown version, unsync or
// extended header, invalid frame id, frame size decoded with the wrong width, a
// frame running past the tag, or non-zero bytes after the last frame.
func parseID3TestTag(t *testing.T, data []byte) (byte, []id3TestFrame) {
	t.Helper()
	if len(data) < 10 || string(data[:3]) != "ID3" {
		t.Fatalf("missing ID3v2 header: %q", data[:min(len(data), 10)])
	}
	version := data[3]
	if version != 3 && version != 4 {
		t.Fatalf("unsupported ID3v2 version %d", version)
	}
	if flags := data[5]; flags&0x80 != 0 || flags&0x40 != 0 || flags&0x10 != 0 {
		t.Fatalf("unexpected ID3v2 tag flags 0x%02x (writer must not emit unsync/extended header/footer)", flags)
	}
	tagSize, ok := id3TestSynchsafe(data[6:10])
	if !ok {
		t.Fatalf("tag size is not syncsafe: %x", data[6:10])
	}
	if 10+tagSize > len(data) {
		t.Fatalf("tag size %d exceeds payload length %d", tagSize, len(data))
	}
	tagData := data[10 : 10+tagSize]

	var frames []id3TestFrame
	pos := 0
	for pos+10 <= len(tagData) {
		header := tagData[pos : pos+10]
		if bytes.Equal(header, make([]byte, 10)) {
			// Padding: the rest of the tag must be zero as well.
			for _, b := range tagData[pos:] {
				if b != 0 {
					t.Fatalf("non-zero byte after ID3v2 padding at offset %d", pos)
				}
			}
			break
		}
		id := header[:4]
		for _, c := range id {
			if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
				t.Fatalf("invalid frame id at tag offset %d: %q", pos, id)
			}
		}
		var frameSize int
		if version == 4 {
			syncsafeSize, ok := id3TestSynchsafe(header[4:8])
			if !ok {
				t.Fatalf("ID3v2.4 frame %q size is not syncsafe: %x", id, header[4:8])
			}
			frameSize = syncsafeSize
		} else {
			frameSize = int(binary.BigEndian.Uint32(header[4:8]))
		}
		if frameSize <= 0 || pos+10+frameSize > len(tagData) {
			t.Fatalf("frame %q declares %d bytes, only %d left in tag", id, frameSize, len(tagData)-pos-10)
		}
		frames = append(frames, id3TestFrame{
			ID:      string(id),
			Flags:   [2]byte{header[8], header[9]},
			Payload: append([]byte(nil), tagData[pos+10:pos+10+frameSize]...),
		})
		pos += 10 + frameSize
	}
	if pos != len(tagData) && !bytes.Equal(tagData[pos:], make([]byte, len(tagData)-pos)) {
		t.Fatalf("frames end at %d but tag has %d non-padding bytes left", pos, len(tagData)-pos)
	}
	return version, frames
}

func id3TestFindFrame(frames []id3TestFrame, id string) *id3TestFrame {
	for i := range frames {
		if frames[i].ID == id {
			return &frames[i]
		}
	}
	return nil
}

// id3TestDecodeUSLT decodes a USLT payload (encoding byte + language + descriptor
// + lyrics) and returns the language and the lyrics text.
func id3TestDecodeUSLT(t *testing.T, payload []byte) (string, string) {
	t.Helper()
	if len(payload) < 5 {
		t.Fatalf("USLT payload too short: % x", payload)
	}
	encoding := payload[0]
	language := string(payload[1:4])
	rest := payload[4:]
	switch encoding {
	case 0x00, 0x03:
		sep := bytes.IndexByte(rest, 0x00)
		if sep < 0 {
			t.Fatalf("USLT descriptor is not NUL-terminated: % x", payload)
		}
		if encoding == 0x03 {
			return language, string(rest[sep+1:])
		}
		// Latin-1 test payloads are ASCII-only.
		return language, string(rest[sep+1:])
	case 0x01, 0x02:
		sep := bytes.Index(rest, []byte{0x00, 0x00})
		if sep < 0 || sep%2 != 0 {
			t.Fatalf("USLT UTF-16 descriptor is not terminated: % x", payload)
		}
		lyrics := rest[sep+2:]
		return language, decodeID3UTF16LETextForTest(lyrics)
	default:
		t.Fatalf("unexpected USLT encoding byte 0x%02x", encoding)
		return "", ""
	}
}

// decodeID3UTF16LETextForTest decodes ID3v2.3 UTF-16 text (BOM prefixed, little
// or big endian) without touching the production helper.
func decodeID3UTF16LETextForTest(data []byte) string {
	if len(data) < 2 {
		return ""
	}
	var order binary.ByteOrder = binary.LittleEndian
	switch {
	case data[0] == 0xFF && data[1] == 0xFE:
		order = binary.LittleEndian
		data = data[2:]
	case data[0] == 0xFE && data[1] == 0xFF:
		order = binary.BigEndian
		data = data[2:]
	}
	var sb strings.Builder
	for i := 0; i+1 < len(data); i += 2 {
		sb.WriteRune(rune(order.Uint16(data[i:])))
	}
	return sb.String()
}

func id3TestTextPayload(version byte, value string) []byte {
	if version == 4 {
		return append([]byte{0x03}, []byte(value)...)
	}
	return append([]byte{0x01}, id3UTF16LEText(value)...)
}

// buildID3v24TestAudio returns MPEG-ish audio preceded by an ID3v2.4 tag that
// holds the given raw frames. Sizes inside the tag are syncsafe, exactly like a
// real v2.4 tag written by ffmpeg or NetEase.
func buildID3v24TestAudio(t *testing.T, frames [][]byte) []byte {
	t.Helper()
	var tagBuf bytes.Buffer
	for _, frame := range frames {
		tagBuf.Write(frame)
	}
	frameData := tagBuf.Bytes()
	size := id3SynchsafeSize(len(frameData))
	out := make([]byte, 0, 10+len(frameData)+8)
	out = append(out, 'I', 'D', '3', 0x04, 0x00, 0x00)
	out = append(out, size[:]...)
	out = append(out, frameData...)
	out = append(out, 0xFF, 0xFB, 0x90, 0x64, 0x00, 0x00, 0x00, 0x00)
	return out
}

func id3FrameForTest(version byte, id string, payload []byte) []byte {
	header := make([]byte, 10)
	copy(header, id)
	if version == 4 {
		size := id3SynchsafeSize(len(payload))
		copy(header[4:8], size[:])
	} else {
		binary.BigEndian.PutUint32(header[4:8], uint32(len(payload)))
	}
	return append(header, payload...)
}

func id3v24TXXXPayload(description, value string) []byte {
	out := []byte{0x03}
	out = append(out, []byte(description)...)
	out = append(out, 0x00)
	return append(out, []byte(value)...)
}

// TestEmbedSongMetadataWritesStandardUSLTFrameForFreshMP3 covers the core
// requirement: with lyrics, the embed path must write a standard USLT frame
// whose text is the lyric (first line intact) and must keep the basic text
// frames. It also verifies the frame size encoding matches the tag version.
func TestEmbedSongMetadataWritesStandardUSLTFrameForFreshMP3(t *testing.T) {
	audioData := []byte{0xFF, 0xFB, 0x90, 0x64, 0x00, 0x00, 0x00, 0x00}
	lyric := "[00:01.00]第一行歌词 first lyric line\n[00:02.00]second line of the lyric text that is long enough to push the USLT payload past 127 bytes\n[00:03.00]third line\n[00:04.00]fourth line\n[00:05.00]fifth line"

	embedded, err := EmbedSongMetadata(audioData, &model.Song{
		Name:   "歌名",
		Artist: "歌手",
		Album:  "专辑",
		Ext:    "mp3",
	}, lyric, nil, "")
	if err != nil {
		t.Fatalf("EmbedSongMetadata() error = %v", err)
	}

	version, frames := parseID3TestTag(t, embedded)
	if version != 3 {
		t.Fatalf("tag version = %d, want 3 when the source has no tag", version)
	}

	uslt := id3TestFindFrame(frames, "USLT")
	if uslt == nil {
		t.Fatalf("no USLT frame written; frames = %v", frameIDs(frames))
	}
	if len(uslt.Payload) < 128 {
		t.Fatalf("USLT payload is only %d bytes, test needs a payload >127 bytes to catch syncsafe/big-endian mixups", len(uslt.Payload))
	}
	language, lyrics := id3TestDecodeUSLT(t, uslt.Payload)
	if language != "eng" {
		t.Fatalf("USLT language = %q, want eng", language)
	}
	if !strings.Contains(lyrics, "第一行歌词") {
		t.Fatalf("USLT lyrics = %q, want it to contain the first lyric line", lyrics)
	}
	if !strings.Contains(lyrics, "third line") {
		t.Fatalf("USLT lyrics = %q, want the whole lyric text", lyrics)
	}

	for _, id := range []string{"TIT2", "TPE1", "TALB"} {
		if frame := id3TestFindFrame(frames, id); frame == nil {
			t.Fatalf("missing %s frame; frames = %v", id, frameIDs(frames))
		}
	}

	// A real-world parser has to agree with the hand-written one.
	metadata, err := tag.ReadFrom(bytes.NewReader(embedded))
	if err != nil {
		t.Fatalf("tag.ReadFrom(embedded): %v", err)
	}
	if metadata.Format() != tag.ID3v2_3 {
		t.Fatalf("tag.ReadFrom format = %v, want ID3v2.3", metadata.Format())
	}
	if metadata.Lyrics() != lyric {
		t.Fatalf("tag.ReadFrom lyrics = %q, want %q", metadata.Lyrics(), lyric)
	}
	if metadata.Title() != "歌名" || metadata.Artist() != "歌手" || metadata.Album() != "专辑" {
		t.Fatalf("tag.ReadFrom title/artist/album = %q/%q/%q", metadata.Title(), metadata.Artist(), metadata.Album())
	}

	if !bytes.HasSuffix(embedded, audioData) {
		t.Fatal("embedded data must keep the original MP3 audio bytes")
	}
}

// TestEmbedSongMetadataSkipsUSLTWithoutLyrics makes sure an empty lyric does not
// leave an empty USLT frame behind.
func TestEmbedSongMetadataSkipsUSLTWithoutLyrics(t *testing.T) {
	audioData := []byte{0xFF, 0xFB, 0x90, 0x64}
	embedded, err := EmbedSongMetadata(audioData, &model.Song{
		Name:   "无歌词",
		Artist: "歌手",
		Ext:    "mp3",
	}, "", nil, "")
	if err != nil {
		t.Fatalf("EmbedSongMetadata() error = %v", err)
	}
	_, frames := parseID3TestTag(t, embedded)
	if uslt := id3TestFindFrame(frames, "USLT"); uslt != nil {
		t.Fatalf("USLT must not be written without lyrics, payload = % x", uslt.Payload)
	}
	if frame := id3TestFindFrame(frames, "TIT2"); frame == nil {
		t.Fatal("TIT2 must still be written")
	}
}

// TestEmbedSongMetadataKeepsID3v24TagVersionAndSyncsafeFrameSizes is the key
// regression test for the mixed size encoding bug: a v2.4 source tag (as
// produced by NetEase/ffmpeg) must stay v2.4 and keep syncsafe frame sizes. With
// big-endian sizes the parser would read the TXXX/USLT length wrong and derail,
// which is exactly what broke the lyrics frames in real downloads.
func TestEmbedSongMetadataKeepsID3v24TagVersionAndSyncsafeFrameSizes(t *testing.T) {
	lyric := "[00:10.00]新歌词第一行 new lyric first line\n[00:20.00]新歌词第二行 second line of the new lyric text long enough to keep the USLT payload above 127 bytes\n[00:30.00]新歌词第三行"
	sourceUSLT := id3FrameForTest(4, "USLT", id3USLTPayloadForVersion(4, "[00:00.00]旧歌词"))
	sourceTXXX := id3FrameForTest(4, "TXXX", id3v24TXXXPayload("lyrics-eng", "[00:00.00]engine lyric"))
	audioData := buildID3v24TestAudio(t, [][]byte{
		id3FrameForTest(4, "TIT2", id3TestTextPayload(4, "旧歌名")),
		id3FrameForTest(4, "TPE1", id3TestTextPayload(4, "旧歌手")),
		sourceUSLT,
		sourceTXXX,
	})

	embedded, err := EmbedSongMetadata(audioData, &model.Song{
		Name:   "新歌名",
		Artist: "新歌手",
		Ext:    "mp3",
	}, lyric, nil, "")
	if err != nil {
		t.Fatalf("EmbedSongMetadata() error = %v", err)
	}

	version, frames := parseID3TestTag(t, embedded)
	if version != 4 {
		t.Fatalf("tag version = %d, want 4 (same as source)", version)
	}

	// Every v2.4 frame length in the output has to be syncsafe; with a lyric this
	// long the USLT size exceeds 127, so a big-endian size would be rejected by
	// parseID3TestTag above.
	uslt := id3TestFindFrame(frames, "USLT")
	if uslt == nil {
		t.Fatalf("no USLT frame; frames = %v", frameIDs(frames))
	}
	if len(uslt.Payload) <= 127 {
		t.Fatalf("USLT payload = %d bytes, want >127 to exercise syncsafe sizes", len(uslt.Payload))
	}
	_, lyrics := id3TestDecodeUSLT(t, uslt.Payload)
	if !strings.Contains(lyrics, "新歌词第一行") {
		t.Fatalf("USLT lyrics = %q, want the new first line", lyrics)
	}
	if strings.Contains(lyrics, "旧歌词") {
		t.Fatalf("USLT lyrics = %q, the old lyrics frame must be replaced", lyrics)
	}

	// The compatibility TXXX frame survives untouched.
	var txxx *id3TestFrame
	for i := range frames {
		if frames[i].ID == "TXXX" && bytes.Contains(frames[i].Payload, []byte("lyrics-eng")) {
			txxx = &frames[i]
			break
		}
	}
	if txxx == nil {
		t.Fatalf("TXXX:lyrics-eng was dropped; frames = %v", frameIDs(frames))
	}
	if !bytes.Contains(txxx.Payload, []byte("engine lyric")) {
		t.Fatalf("TXXX:lyrics-eng payload = %q, want the original value", txxx.Payload)
	}

	for _, id := range []string{"TIT2", "TPE1"} {
		if frame := id3TestFindFrame(frames, id); frame == nil {
			t.Fatalf("missing %s frame; frames = %v", id, frameIDs(frames))
		}
	}

	metadata, err := tag.ReadFrom(bytes.NewReader(embedded))
	if err != nil {
		t.Fatalf("tag.ReadFrom(embedded): %v", err)
	}
	if metadata.Format() != tag.ID3v2_4 {
		t.Fatalf("tag.ReadFrom format = %v, want ID3v2.4", metadata.Format())
	}
	if metadata.Lyrics() != lyric {
		t.Fatalf("tag.ReadFrom lyrics = %q, want %q", metadata.Lyrics(), lyric)
	}
	if metadata.Title() != "新歌名" || metadata.Artist() != "新歌手" {
		t.Fatalf("tag.ReadFrom title/artist = %q/%q", metadata.Title(), metadata.Artist())
	}

	if !bytes.HasSuffix(embedded, audioData[len(audioData)-8:]) {
		t.Fatal("embedded data must keep the original MP3 audio bytes")
	}
}

// TestID3FrameSizeEncodingFollowsTagVersion pins the two encodings for a payload
// whose length exceeds 127 bytes, where big-endian and syncsafe bytes differ.
func TestID3FrameSizeEncodingFollowsTagVersion(t *testing.T) {
	payload := bytes.Repeat([]byte{0x41}, 300)
	for _, version := range []byte{3, 4} {
		frame := id3Frame(version, "USLT", payload)
		if len(frame) != 10+len(payload) {
			t.Fatalf("v%d frame length = %d, want %d", version, len(frame), 10+len(payload))
		}
		raw := frame[4:8]
		bigEndian := int(binary.BigEndian.Uint32(raw))
		syncsafe, ok := id3TestSynchsafe(raw)
		if !ok {
			t.Fatalf("v%d size field is not syncsafe: %x", version, raw)
		}
		if version == 3 {
			if bigEndian != len(payload) {
				t.Fatalf("v2.3 frame size decoded as big-endian = %d, want %d (bytes %x)", bigEndian, len(payload), raw)
			}
			if syncsafe == len(payload) {
				t.Fatalf("payload length %d does not distinguish the two encodings, test is vacuous", len(payload))
			}
		} else {
			if syncsafe != len(payload) {
				t.Fatalf("v2.4 frame size decoded as syncsafe = %d, want %d (bytes %x)", syncsafe, len(payload), raw)
			}
			if bigEndian == len(payload) {
				t.Fatalf("payload length %d does not distinguish the two encodings, test is vacuous", len(payload))
			}
		}
	}
}

// TestEmbedSongMetadataWritesUSLTIntoSameVersionAsSource covers the v2.3 source
// path: an existing v2.3 tag keeps its version and its unknown frames.
func TestEmbedSongMetadataWritesUSLTIntoSameVersionAsSource(t *testing.T) {
	lyric := "[00:05.00]v23 第一行 v23 first line\n[00:15.00]v23 第二行 v23 second line padded so the USLT length needs a multi-byte size field"
	var tagBuf bytes.Buffer
	tagBuf.Write(id3v23Frame("TIT2", id3TextFramePayload("旧歌名")))
	tagBuf.Write(id3v23Frame("TXXX", append([]byte{0x01}, append(id3UTF16LEText("lyrics-eng"), append([]byte{0x00, 0x00}, id3UTF16LEText("[00:00.00]old")...)...)...)))
	tagBuf.Write(id3v23Frame("TRCK", id3TextFramePayload("7")))
	frameData := tagBuf.Bytes()
	size := id3SynchsafeSize(len(frameData))
	audioData := make([]byte, 0, 10+len(frameData)+4)
	audioData = append(audioData, 'I', 'D', '3', 0x03, 0x00, 0x00)
	audioData = append(audioData, size[:]...)
	audioData = append(audioData, frameData...)
	audioData = append(audioData, 0xFF, 0xFB, 0x90, 0x64)

	embedded, err := EmbedSongMetadata(audioData, &model.Song{
		Name:   "新歌名",
		Artist: "新歌手",
		Ext:    "mp3",
	}, lyric, nil, "")
	if err != nil {
		t.Fatalf("EmbedSongMetadata() error = %v", err)
	}
	version, frames := parseID3TestTag(t, embedded)
	if version != 3 {
		t.Fatalf("tag version = %d, want 3", version)
	}
	uslt := id3TestFindFrame(frames, "USLT")
	if uslt == nil {
		t.Fatalf("no USLT frame; frames = %v", frameIDs(frames))
	}
	_, lyrics := id3TestDecodeUSLT(t, uslt.Payload)
	if !strings.Contains(lyrics, "v23 第一行") {
		t.Fatalf("USLT lyrics = %q, want it to contain the first line", lyrics)
	}
	if id3TestFindFrame(frames, "TXXX") == nil {
		t.Fatalf("TXXX:lyrics-eng was dropped; frames = %v", frameIDs(frames))
	}
	if id3TestFindFrame(frames, "TRCK") == nil {
		t.Fatalf("TRCK frame was dropped; frames = %v", frameIDs(frames))
	}
}

func frameIDs(frames []id3TestFrame) []string {
	ids := make([]string, 0, len(frames))
	for _, frame := range frames {
		ids = append(ids, frame.ID)
	}
	return ids
}
