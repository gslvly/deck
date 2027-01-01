#include <stdbool.h>
#include <stdint.h>

// 都要在主线程里调用。
void deckMove(uintptr_t window, int x, int y, int width, int height); // 左上角为准，从主屏幕左上角量
void deckClip(uintptr_t window, int width, int height);
void deckUnclip(void);
