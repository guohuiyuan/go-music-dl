#pragma once
// UTF-8 path arguments are borrowed. The JSON result is owned by the caller.
char *MusicDLStart(const char *support, const char *cache, const char *documents);
void MusicDLProbe(void);
void MusicDLFree(char *result);
