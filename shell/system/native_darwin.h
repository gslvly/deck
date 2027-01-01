#include <stdbool.h>
#include <stdint.h>

// 除 deckFree 外都要在主线程里调用。返回的内存由调用者用 deckFree 放掉。
bool deckFullscreen(void);
bool deckAlert(const char *title, const char *text, bool confirm);
bool deckSetFiles(const char *paths, int length); // 路径之间用 0 隔开
char *deckFiles(int *length);
int deckPasteboardSerial(void); // 剪贴板内容每变一次加一
void deckFree(char *data);
