#include <assert.h>
#include "../webresume.h"

int main(void) {
    DLResume s = {0};
    assert(DLActive(&s) == DLWait); // cold start
    DLBackground(&s);
    assert(DLActive(&s) == DLProbe);
    unsigned first = s.ticket;
    assert(DLActive(&s) == DLWait); // duplicate activation
    assert(DLResult(&s, first, true) == DLWait); // live page / music
    assert(DLResult(&s, first, false) == DLWait); // late timeout
    assert(s.reloads == 0);

    DLBackground(&s);
    assert(DLActive(&s) == DLProbe);
    first = s.ticket;
    assert(DLResult(&s, first, false) == DLProbe);
    assert(DLResult(&s, first, false) == DLWait);
    assert(DLResult(&s, s.ticket, true) == DLWait); // slow wake
    assert(s.reloads == 0);

    DLBackground(&s);
    assert(DLActive(&s) == DLProbe);
    first = s.ticket;
    DLBackground(&s);
    assert(DLResult(&s, first, false) == DLWait);
    assert(DLTerminated(&s) == DLWait); // never reload in background
    assert(DLActive(&s) == DLReload);
    assert(DLResult(&s, first, true) == DLWait);
    assert(s.reloads == 1);
    assert(DLResult(&s, s.ticket, true) == DLWait);
    assert(s.reloads == 0);

    DLBackground(&s);
    assert(DLActive(&s) == DLProbe);
    assert(DLResult(&s, s.ticket, false) == DLProbe);
    assert(DLResult(&s, s.ticket, false) == DLReload); // previous page
    assert(DLResult(&s, s.ticket, false) == DLReload); // home
    assert(DLResult(&s, s.ticket, false) == DLExhausted);
    assert(DLTerminated(&s) == DLWait); // don't loop on a failing error page
    DLBackground(&s);
    assert(DLActive(&s) == DLReload);
    assert(DLResult(&s, s.ticket, true) == DLWait);
    assert(DLTerminated(&s) == DLReload); // killed in foreground
    assert(DLResult(&s, s.ticket, true) == DLWait);
    return 0;
}
