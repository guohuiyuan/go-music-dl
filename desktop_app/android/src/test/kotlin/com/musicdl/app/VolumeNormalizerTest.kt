package com.musicdl.app

import org.junit.Assert.*
import org.junit.Test

class VolumeNormalizerTest {
    @Test fun silenceRampLimitsAndCachedPlayback() {
        val meter = GainMeter(100)
        repeat(600) { meter.advance(0f) }
        assertEquals(1f, meter.target, 0f)
        repeat(500) { meter.advance(0.04f * 0.04f) }
        assertEquals(2f, meter.target, 0f)
        assertEquals(0.1f, meter.apply(0.1f), 0f)
        repeat(100) { meter.advance(1f) }
        assertEquals(0.2f, meter.apply(0.1f), 0.001f)
        val cached = GainMeter(100, meter.target)
        assertTrue(cached.apply(1f) in 0.9f..1f)
        assertEquals(-cached.apply(1f), cached.apply(-1f), 0f)
        val loud = GainMeter(100)
        repeat(600) { loud.advance(1f) }
        assertEquals(0.25f, loud.apply(1f), 0.001f)
    }
}
