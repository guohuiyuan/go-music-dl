package com.musicdl.app

import org.junit.Assert.*
import org.junit.Test

class LyricsTest {
    @Test fun timestampsAndSeeking() {
        val lyrics = Lyrics.parse("[ar:artist]\n[00:01.2][01:03.456]repeat\n[00:02.05]other\n[00:04]\n[01:03.456]translation")
        assertEquals("", lyrics.text(1199))
        assertEquals(1200L, lyrics.next(0))
        assertEquals("repeat", lyrics.text(1200))
        assertEquals(2050L, lyrics.next(1200))
        assertEquals("", lyrics.text(4000))
        assertEquals("repeat", lyrics.text(63456))
        assertNull(lyrics.next(64000))
        assertEquals("other", lyrics.text(2050))
    }

    @Test fun offsetsAndMissingLyrics() {
        assertEquals("start", Lyrics.parse("[00:00.30]start\n[offset:+300]").text(0))
        assertEquals(1300L, Lyrics.parse("[offset:-300]\n[00:01]start").next(0))
        assertNull(Lyrics.parse("[00:99]invalid\nno timestamps").next(0))
        assertEquals("", Lyrics.parse("[00:00.00] 纯音乐 / 无歌词").text(1000))
    }
}
