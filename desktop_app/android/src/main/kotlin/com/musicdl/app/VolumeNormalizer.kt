package com.musicdl.app

import android.util.Log
import androidx.media3.common.C
import androidx.media3.common.audio.AudioProcessor.AudioFormat
import androidx.media3.common.audio.BaseAudioProcessor
import androidx.media3.common.util.UnstableApi
import java.nio.ByteBuffer
import kotlin.math.abs
import kotlin.math.sqrt

/** Measure before player volume. Only the audio thread touches the cache and DSP state. */
@androidx.annotation.OptIn(UnstableApi::class)
internal class VolumeNormalizer : BaseAudioProcessor() {
    @Volatile var enabled = false
    @Volatile var track: String? = null
    private val cache = LinkedHashMap<String, Float>()
    private var current: String? = null
    private var bypassTrack: String? = null
    private var meter = GainMeter(1)

    override fun onConfigure(inputAudioFormat: AudioFormat): AudioFormat =
        if (inputAudioFormat.encoding == C.ENCODING_PCM_16BIT) inputAudioFormat else AudioFormat.NOT_SET

    override fun onFlush() { current = null }

    override fun queueInput(inputBuffer: ByteBuffer) {
        // Media3 may share EMPTY_BUFFER between the input and output.
        if (!inputBuffer.hasRemaining()) return
        val output = replaceOutputBuffer(inputBuffer.remaining())
        val key = if (enabled) track else null
        if (key != bypassTrack) bypassTrack = null
        if (key == null || key == bypassTrack) {
            current = null
        } else {
            val start = inputBuffer.position()
            try {
                normalize(key, inputBuffer, output)
            } catch (error: RuntimeException) {
                // Discard partial output and replay the entire original PCM block.
                inputBuffer.position(start)
                output.clear()
                current = null
                bypassTrack = key
                cache.remove(key)
                Log.w("VolumeNormalizer", "Bypassing normalization for this track", error)
            }
        }
        output.put(inputBuffer).flip()
    }

    private fun normalize(key: String, inputBuffer: ByteBuffer, output: ByteBuffer) {
        val channels = inputAudioFormat.channelCount
        require(channels > 0 && inputAudioFormat.sampleRate > 0)
        if (current != key) {
            current = key
            meter = GainMeter(inputAudioFormat.sampleRate, cache[key])
        }
        while (inputBuffer.remaining() >= channels * 2) {
            var energy = 0f
            repeat(channels) {
                val sample = inputBuffer.short / 32768f
                energy += sample * sample
                output.putShort((meter.apply(sample) * 32768).toInt().coerceIn(-32768, 32767).toShort())
            }
            if (meter.advance(energy / channels)) {
                if (cache.size >= 500) cache.remove(cache.keys.first())
                cache[key] = meter.target
            }
        }
    }
}

// Lock a single gain after 25 non-silent 200 ms windows, preserving musical dynamics.
internal class GainMeter(private val rate: Int, cached: Float? = null) {
    private var windows = if (cached == null) 0 else 25
    private var frames = 0
    private var energy = 0.0
    private var total = 0.0
    var target = cached ?: 1f
        private set
    private var gain = target
    private var ramp = 0

    fun advance(power: Float): Boolean {
        if (ramp > 0) {
            gain += (target - gain) / ramp
            ramp--
        }
        if (windows == 25) return false
        energy += power
        if (++frames < rate / 5) return false
        val mean = energy / frames
        frames = 0
        energy = 0.0
        if (mean < 0.008 * 0.008) return false
        total += mean
        if (++windows < 25) return false
        target = (0.16 / sqrt(total / windows)).coerceIn(0.25, 2.0).toFloat()
        ramp = rate
        return true
    }

    fun apply(sample: Float): Float {
        val value = sample * gain
        val excess = abs(value) - 0.9f
        if (gain <= 1f || excess <= 0f) return value
        return (if (value < 0) -1f else 1f) * (0.9f + excess / (1 + 10 * excess))
    }
}
