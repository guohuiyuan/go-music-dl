#import "VolumeNormalizer.h"
#import <MediaToolbox/MediaToolbox.h>
#include <stdatomic.h>
#include <math.h>

// The main thread owns the cache. A tap retains its slot even after eviction.
@interface MDGain : NSObject {
@public
    _Atomic(float) value;
}
@end
@implementation MDGain
@end

typedef struct {
    void *slot;
    unsigned rate, frames, windows, ramp;
    double energy, total;
    float gain, target;
    bool floating;
} Meter;

static void startTap(MTAudioProcessingTapRef tap, void *info, void **storage) {
    *storage = info;
}

static void endTap(MTAudioProcessingTapRef tap) {
    Meter *m = MTAudioProcessingTapGetStorage(tap);
    CFRelease(m->slot);
    free(m);
}

static void prepareTap(MTAudioProcessingTapRef tap, CMItemCount maxFrames,
                       const AudioStreamBasicDescription *format) {
    Meter *m = MTAudioProcessingTapGetStorage(tap);
    m->rate = 0;
    if (format->mFormatID != kAudioFormatLinearPCM ||
        !(format->mFormatFlags & kAudioFormatFlagIsPacked) ||
        (format->mFormatFlags & kAudioFormatFlagIsBigEndian)) return;
    m->floating = (format->mFormatFlags & kAudioFormatFlagIsFloat) != 0;
    if (m->floating ? format->mBitsPerChannel != 32 :
        (format->mBitsPerChannel != 16 || !(format->mFormatFlags & kAudioFormatFlagIsSignedInteger))) return;
    m->rate = (unsigned)format->mSampleRate;
    MDGain *slot = (__bridge MDGain *)m->slot;
    float cached = atomic_load(&slot->value);
    m->windows = cached > 0 ? 25 : 0;
    m->gain = m->target = cached > 0 ? cached : 1;
    m->frames = m->ramp = 0;
    m->energy = m->total = 0;
}

// Match Android: 25 non-silent 200 ms windows, then a one-second ramp.
// No allocations, locks or calls into the player on the render thread.
static void advance(Meter *m, float power) {
    if (m->ramp) {
        m->gain += (m->target - m->gain) / m->ramp;
        m->ramp--;
    }
    if (m->windows == 25) return;
    m->energy += power;
    if (++m->frames < m->rate / 5) return;
    double mean = m->energy / m->frames;
    m->frames = 0;
    m->energy = 0;
    if (mean < 0.008 * 0.008 || !isfinite(mean)) return;
    m->total += mean;
    if (++m->windows < 25) return;
    m->target = fmin(2, fmax(0.25, 0.16 / sqrt(m->total / m->windows)));
    m->ramp = m->rate;
    __unsafe_unretained MDGain *slot = (__bridge MDGain *)m->slot;
    atomic_store(&slot->value, m->target);
}

static void processTap(MTAudioProcessingTapRef tap, CMItemCount count,
                       MTAudioProcessingTapFlags flags, AudioBufferList *list,
                       CMItemCount *actual, MTAudioProcessingTapFlags *outFlags) {
    *actual = 0;
    if (MTAudioProcessingTapGetSourceAudio(tap, count, list, outFlags, NULL, actual) != noErr) return;
    Meter *m = MTAudioProcessingTapGetStorage(tap);
    if (!m->rate || *actual <= 0) return;
    unsigned channels = 0;
    for (unsigned b = 0; b < list->mNumberBuffers; ++b) {
        AudioBuffer buf = list->mBuffers[b];
        if (!buf.mData || buf.mDataByteSize < *actual * buf.mNumberChannels * (m->floating ? 4 : 2)) return;
        channels += buf.mNumberChannels;
    }
    if (!channels) return;
    for (CMItemCount f = 0; f < *actual; ++f) {
        float energy = 0;
        for (unsigned b = 0; b < list->mNumberBuffers; ++b) {
            AudioBuffer buf = list->mBuffers[b];
            float *fp = buf.mData;
            int16_t *pcm = buf.mData;
            for (unsigned c = 0; c < buf.mNumberChannels; ++c) {
                size_t n = f * buf.mNumberChannels + c;
                float sample = m->floating ? fp[n] : pcm[n] / 32768.f;
                energy += sample * sample;
                float y = sample * m->gain;
                float excess = fabsf(y) - 0.9f;
                if (m->gain > 1 && excess > 0)
                    y = copysignf(0.9f + excess / (1 + 10 * excess), y);
                if (m->floating) fp[n] = y;
                else pcm[n] = (int16_t)fminf(32767, fmaxf(-32768, y * 32768));
            }
        }
        advance(m, energy / channels);
    }
}

AVAudioMix *MusicDLVolumeMix(AVAssetTrack *track, NSString *key) {
    static NSCache<NSString *, MDGain *> *cache;
    if (!cache) {
        cache = [NSCache new];
        cache.countLimit = 500;
    }
    MDGain *slot = [cache objectForKey:key];
    if (!slot) {
        slot = [MDGain new];
        [cache setObject:slot forKey:key];
    }
    Meter *m = calloc(1, sizeof(Meter));
    if (!m) return nil;
    m->slot = (__bridge_retained void *)slot;
    MTAudioProcessingTapCallbacks callbacks = {
        kMTAudioProcessingTapCallbacksVersion_0, m, startTap, endTap, prepareTap, NULL, processTap
    };
    MTAudioProcessingTapRef tap = NULL;
    if (MTAudioProcessingTapCreate(NULL, &callbacks, kMTAudioProcessingTapCreationFlag_PreEffects, &tap) != noErr) {
        CFRelease(m->slot);
        free(m);
        return nil;
    }
    AVMutableAudioMixInputParameters *input = [AVMutableAudioMixInputParameters audioMixInputParametersWithTrack:track];
    input.audioTapProcessor = tap;
    CFRelease(tap);
    AVMutableAudioMix *mix = [AVMutableAudioMix audioMix];
    mix.inputParameters = @[input];
    return mix;
}
