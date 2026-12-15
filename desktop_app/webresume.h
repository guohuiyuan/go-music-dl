// Main-thread state. Every asynchronous callback carries its original ticket.
#pragma once
#include <stdbool.h>

typedef struct {
    unsigned ticket;
    unsigned probes;
    unsigned reloads;
    bool background;
    bool terminated;
} DLResume;

typedef enum { DLWait, DLProbe, DLReload, DLExhausted } DLAction;

static inline void DLBackground(DLResume *s) {
    s->ticket++;
    s->background = true;
    s->probes = s->reloads = 0;
}

static inline DLAction DLRequestReload(DLResume *s) {
    s->ticket++;
    s->probes = 0;
    if (s->background) return DLWait;
    if (s->reloads > 2) return DLWait;
    if (s->reloads == 2) {
        s->reloads++;
        s->terminated = false;
        return DLExhausted;
    }
    s->reloads++;
    s->terminated = false;
    return DLReload;
}

static inline DLAction DLTerminated(DLResume *s) {
    s->terminated = true;
    return DLRequestReload(s);
}

static inline DLAction DLActive(DLResume *s) {
    // Ignore initial activation, notification center and duplicate events.
    if (!s->background) return DLWait;
    s->background = false;
    if (s->terminated) return DLRequestReload(s);
    s->ticket++;
    s->probes = 1;
    return DLProbe;
}

static inline DLAction DLResult(DLResume *s, unsigned ticket, bool alive) {
    if (ticket != s->ticket || s->background) return DLWait;
    s->ticket++;
    if (alive) {
        s->probes = s->reloads = 0;
        s->terminated = false;
        return DLWait;
    }
    if (s->probes == 1) {
        s->probes++;
        return DLProbe;
    }
    return DLRequestReload(s);
}
