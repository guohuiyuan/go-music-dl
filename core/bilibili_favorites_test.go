package core

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestBilibiliFavoriteIDs(t *testing.T) {
	for _, tc := range []struct{ input, uid, id string }{
		{"https://space.bilibili.com/1296787?spm_id_from=abc", "1296787", ""},
		{"分享主页 https://space.bilibili.com/1296787/favlist 复制链接", "1296787", ""},
		{"https://m.bilibili.com/space/1296787/", "1296787", ""},
		{"https://space.bilibili.com/1296787/favlist?fid=2209460787&ftype=create", "1296787", "2209460787"},
		{"https://space.bilibili.com/1296787/favlist?fid=&media_id=2209460787", "1296787", "2209460787"},
		{"https://space.bilibili.com/1296787/favlist?fid=", "1296787", ""},
		{"https://www.bilibili.com/medialist/detail/ml2209460787", "", "2209460787"},
		{"https://www.bilibili.com/list/ml2209460787?bvid=BV123", "", "2209460787"},
		{"https://www.bilibili.com/favlist?media_id=2209460787", "", "2209460787"},
		{"https://www.bilibili.com/video/BV123?p=1", "", ""},
		{"https://space.bilibili.com/1296787/lists/12?type=season", "", ""},
		{"https://space.bilibili.com.evil.test/1296787/favlist?fid=123", "", ""},
		{"https://space.bilibili.com/1296787/favlist?fid=invalid", "", ""},
	} {
		uid, id := BilibiliFavoriteIDs(BilibiliShareURL(tc.input))
		if uid != tc.uid || id != tc.id {
			t.Errorf("%q got %q, %q", tc.input, uid, id)
		}
	}
}

type biliTransport struct {
	t     *testing.T
	reply func(*http.Request) string
}

type biliTestBody struct {
	io.Reader
	closed bool
}

func (b *biliTestBody) Close() error {
	b.closed = true
	return nil
}

func (tr biliTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	header := make(http.Header)
	code := 200
	body := tr.reply(req)
	if strings.HasPrefix(body, "https://") {
		header.Set("Location", body)
		code = 302
	}
	reader := &biliTestBody{Reader: strings.NewReader(body)}
	tr.t.Cleanup(func() {
		if !reader.closed {
			tr.t.Errorf("response body was not closed for %s", req.URL.Path)
		}
	})
	return &http.Response{StatusCode: code, Header: header, Body: reader, Request: req}, nil
}

func mockBili(t *testing.T, reply func(*http.Request) string) {
	t.Helper()
	old := biliHTTP
	client := *old
	client.Transport = biliTransport{t: t, reply: reply}
	biliHTTP = &client
	oldCookie := CM.Get("bilibili")
	CM.SetAll(map[string]string{"bilibili": "DedeUserID=123; SESSDATA=test"})
	t.Cleanup(func() { biliHTTP = old; CM.SetAll(map[string]string{"bilibili": oldCookie}) })
}

func TestBilibiliFavoritesEndToEnd(t *testing.T) {
	mockBili(t, func(r *http.Request) string {
		if r.URL.Host == "b23.tv" {
			if r.Header.Get("Cookie") != "" {
				t.Error("short link must not receive cookies")
			}
			return "https://space.bilibili.com/123/favlist?fid=888"
		}
		if r.URL.Host != "api.bilibili.com" || r.Header.Get("Cookie") != "DedeUserID=123; SESSDATA=test" {
			t.Error("unexpected API host or missing cookie")
		}
		q := r.URL.Query()
		switch r.URL.Path {
		case "/x/v3/fav/folder/created/list":
			if q.Get("up_mid") != "123" {
				t.Error("wrong UID")
			}
			if q.Get("pn") == "1" {
				return `{"data":{"list":[{"id":888,"mid":123,"title":"音乐","cover":"//i0.hdslb.com/cover","media_count":3,"upper":{"name":"UP"}}],"has_more":true}}`
			}
			return `{"data":{"list":[{"id":999,"mid":123,"title":"其他"}]}}`
		case "/x/v3/fav/resource/list":
			if q.Get("media_id") != "888" {
				t.Error("wrong media ID")
			}
			if q.Get("pn") == "1" {
				return `{"data":{"info":{"id":888,"mid":123,"title":"音乐"},"medias":[{"type":2,"bvid":"BVabc","title":"歌曲","upper":{"name":"歌手"},"ugc":{"first_cid":12345678901}},{"type":2,"title":"已失效视频","bvid":"BVbad"},{"type":12,"title":"文章"}],"has_more":true}}`
			}
			return `{"data":{"medias":[{"type":2,"bvid":"BVabc","cid":12345678901},{"type":2,"bvid":"BVdef","title":"分集","page":2,"duration":999}]}}`
		case "/x/player/pagelist":
			if q.Get("bvid") != "BVdef" {
				t.Errorf("unnecessary page lookup: %s", r.URL)
			}
			return `{"data":[{"cid":456,"duration":42},{"cid":789,"duration":957}]}`
		default:
			t.Errorf("unexpected request %s", r.URL)
			return "{}"
		}
	})
	folders, err := BilibiliFavoriteFolders("123")
	if err != nil || len(folders) != 2 || folders[0].ID != "fav:888" || folders[0].Creator != "UP" || folders[0].Cover != "https://i0.hdslb.com/cover" {
		t.Fatalf("folders=%+v err=%v", folders, err)
	}
	mine, err := GetUserPlaylistsFunc("bilibili")(2, 1)
	if err != nil || len(mine) != 1 || mine[0].ID != "fav:999" {
		t.Fatalf("my folders=%+v err=%v", mine, err)
	}
	link := BilibiliShareURL("【我的收藏】https://b23.tv/xyz")
	if link != folders[0].Link {
		t.Fatalf("unexpected share link %q", link)
	}
	pl, songs, err := GetParsePlaylistFunc("bilibili")(link)
	if err != nil || pl.ID != folders[0].ID || len(songs) != 2 || songs[0].ID != "BVabc|12345678901" || songs[0].Artist != "歌手" || songs[1].Duration != 42 || songs[1].Extra["cid"] != "456" {
		t.Fatalf("playlist=%+v songs=%+v err=%v", pl, songs, err)
	}
	reopened, err := GetPlaylistDetailFunc("bilibili")(pl.ID)
	if err != nil || len(reopened) != 2 || reopened[1].ID != "BVdef|456" {
		t.Fatalf("reopened=%v err=%v", reopened, err)
	}
	_, id := BilibiliFavoriteIDs(GetOriginalLink("bilibili", pl.ID, "playlist"))
	if id != "888" {
		t.Errorf("wrong original link for %s", pl.ID)
	}
}

func TestBilibiliShareURLApexRedirect(t *testing.T) {
	mockBili(t, func(r *http.Request) string {
		if r.URL.Hostname() == "b23.tv" {
			return "https://bilibili.com/medialist/detail/ml2209460787"
		}
		return "{}"
	})
	got := BilibiliShareURL("分享 https://b23.tv/abc123")
	want := "https://bilibili.com/medialist/detail/ml2209460787"
	if got != want {
		t.Fatalf("BilibiliShareURL() = %q, want %q", got, want)
	}
}

func TestBilibiliFavoriteErrors(t *testing.T) {
	for _, body := range []string{
		`{"code":-403,"message":"访问权限不足"}`,
		`{"code":0,"data":null}`,
		`{"data":{"info":{"id":888},"medias":[]}}`,
		`{"data":{"info":{"id":888},"medias":[{"type":2,"bvid":"BVabc","cid":123}],"has_more":true}}`,
	} {
		t.Run(body, func(t *testing.T) {
			mockBili(t, func(*http.Request) string { return body })
			if songs, err := GetPlaylistDetailFunc("bilibili")("fav:888"); err == nil || len(songs) > 0 {
				t.Fatalf("expected error, got %v, %v", songs, err)
			}
		})
	}
}
