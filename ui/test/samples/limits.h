#ifndef DEMO_LIMITS_H
#define DEMO_LIMITS_H
#include <stdint.h>

/* 常用的数 */
#define MAX_ITEMS 128
#define MASK (0x1FU << 3)
#define APP_NAME "demo" /* 显示用 */
#define DER_ID 7, 0x2A, 0x86, 0x48
#define MIN(a, b) ((a) < (b) ? (a) : (b))
#define CHECK(x, msg) \
    do { \
        if (!(x)) { log_error(msg, __LINE__); return -1; } \
    } while (0)
#define ITEM_NAME(p) ((const char *)item_get((p)->name, sizeof(int)))

typedef struct item_st ITEM;
DECLARE_LIST(ITEM)
DECLARE_COPY(ITEM, "deep")

struct item_st {
    char name[MAX_ITEMS];
    uint32_t flags;
};

extern const unsigned char item_id[4];
int item_add(ITEM *list, const char *name);

#endif
