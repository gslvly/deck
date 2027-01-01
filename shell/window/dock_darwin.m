#import <Cocoa/Cocoa.h>
#include "dock_darwin.h"

// macOS 不能只让窗口的一部分接鼠标，所以盯着鼠标：在面板上才接，移开就整个放过去。
static __weak NSWindow *clipped;
static NSSize panel;
static id outside, inside;

static void follow(void) {
	NSWindow *w = clipped;
	if (w == nil) return;
	NSRect f = w.frame;
	NSRect box = NSMakeRect(NSMaxX(f) - panel.width, NSMinY(f), panel.width, panel.height);
	BOOL away = !NSPointInRect(NSEvent.mouseLocation, box);
	// 按着键时不变：正在拖面板，或者从别处拖着东西经过
	if (w.ignoresMouseEvents != away && NSEvent.pressedMouseButtons == 0) w.ignoresMouseEvents = away;
}

void deckMove(uintptr_t window, int x, int y, int width, int height) {
	NSWindow *w = (__bridge NSWindow *)(void *)window;
	CGFloat top = NSMaxY(NSScreen.screens.firstObject.frame); // 系统的纵坐标是从下往上的
	[w setFrame:NSMakeRect(x, top - y - height, width, height) display:YES];
}

void deckClip(uintptr_t window, int width, int height) {
	clipped = (__bridge NSWindow *)(void *)window;
	panel = NSMakeSize(width, height);
	if (outside == nil) {
		NSEventMask mask = NSEventMaskMouseMoved | NSEventMaskLeftMouseUp;
		outside = [NSEvent addGlobalMonitorForEventsMatchingMask:mask handler:^(NSEvent *e) { follow(); }];
		inside = [NSEvent addLocalMonitorForEventsMatchingMask:mask handler:^NSEvent *(NSEvent *e) { follow(); return e; }];
	}
	follow();
}

void deckUnclip(void) {
	if (outside != nil) [NSEvent removeMonitor:outside];
	if (inside != nil) [NSEvent removeMonitor:inside];
	outside = inside = nil;
}
