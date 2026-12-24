#pragma once
#include <stdbool.h>
#include <stdint.h>

// 都要在主线程里调用。
// deckDragWatch 从现在起盯着，鼠标按着出了 window 就交给系统去拖。
// remote：文件还在服务器上，放下以后才下载；folder 是文件夹。
void deckDragWatch(uintptr_t window, int turn, const char *file, bool remote, bool folder);
// deckDragUnwatch 不用盯了。已经交给系统的收不回来，这时返回 true。
bool deckDragUnwatch(void);

// deckDragEnded 的 how
enum { deckDragQuit, deckDragLanded, deckDragHome };
