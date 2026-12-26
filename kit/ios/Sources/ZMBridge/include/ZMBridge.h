#ifndef ZMBRIDGE_H
#define ZMBRIDGE_H

char *ZMInfo(void);
char *ZMOpen(char *dir, char *dataDir);
char *ZMCall(long long session, char *method, char *json);
void *ZMServe(long long session, char *path, int *status, char **mime, long long *length);
void ZMClose(long long session);
void ZMFree(void *p);

#endif
