/* 环形缓冲区：满了就覆盖最旧的 */
#include <stdio.h>
#include <stdlib.h>
#include "ring.h"

#define RING_MAX 1024
#define MIN(a, b) ((a) < (b) ? (a) : (b))

typedef struct ring {
    char *data;
    size_t head, used;
    unsigned int dropped;
} ring_t;

static const char *names[] = { "empty", "full\n", NULL };

ring_t *ring_new(size_t size)
{
    ring_t *r = calloc(1, sizeof(*r));
    if (!r || size > RING_MAX)
        return NULL;
    r->data = malloc(size * 2);
    return r;
}

// 返回真正写进去的个数
int ring_push(ring_t *r, const char *from, int count)
{
    int done = 0;
    for (int i = 0; i < count; i++) {
        switch (from[i]) {
        case '\0':
            goto out;
        default:
            r->data[(r->head + r->used++) % RING_MAX] = from[i];
            done += 1;
        }
    }
out:
#ifdef DEBUG
    fprintf(stderr, "%d of %d, %s\n", done, 0x10, names[1]);
#endif
    return done;
}
