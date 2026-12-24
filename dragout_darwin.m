#import <Cocoa/Cocoa.h>
#include "dragout_darwin.h"
#include "_cgo_export.h"

// 往窗口外面拖。交给系统以后收不回来，所以回到自己窗口里时也由系统拖着，
// 把鼠标在哪告诉页面，由页面标出会放进哪个文件夹。
@interface DeckDrag : NSObject <NSDraggingSource, NSFilePromiseProviderDelegate>
@property(nonatomic) int turn;
@property(nonatomic, copy) NSString *file;
@property(nonatomic) BOOL remote;
@property(nonatomic) BOOL folder;
@property(nonatomic) BOOL inside; // 又回到自己窗口里了
@property(nonatomic, weak) NSWindow *home;
@end

static id watching;       // 盯着鼠标的
static DeckDrag *current; // 在系统手里的

// 跟着鼠标的那张图也是一个窗口，不能算
static BOOL isDragImage(NSInteger window) {
	NSArray *all = CFBridgingRelease(CGWindowListCopyWindowInfo(kCGWindowListOptionIncludingWindow, (CGWindowID)window));
	NSNumber *layer = [all.firstObject objectForKey:(__bridge NSString *)kCGWindowLayer];
	return layer != nil && layer.intValue == CGWindowLevelForKey(kCGDraggingWindowLevelKey);
}

// 鼠标下面是不是自己的主窗口。别的窗口可能就盖在它上面，只看位置不行
static BOOL isOver(NSWindow *home, NSPoint at) {
	if (home == nil) return NO;
	NSInteger below = 0;
	for (int i = 0; i < 4; i++) {
		NSInteger n = [NSWindow windowNumberAtPoint:at belowWindowWithWindowNumber:below];
		if (n == home.windowNumber) return YES;
		if (n <= 0 || !isDragImage(n)) return NO;
		below = n;
	}
	return NO;
}

@implementation DeckDrag

- (void)begin:(NSEvent *)event {
	id<NSPasteboardWriting> what = [NSURL fileURLWithPath:self.file];
	if (self.remote) {
		NSFilePromiseProvider *promise = [[NSFilePromiseProvider alloc] initWithFileType:self.folder ? @"public.folder" : @"public.data" delegate:self];
		promise.userInfo = self; // 它不留住 delegate，放下以后还要用
		what = promise;
	}
	NSView *view = self.home.contentView;
	NSPoint at = [view convertPoint:event.locationInWindow fromView:nil];
	NSDraggingItem *item = [[NSDraggingItem alloc] initWithPasteboardWriter:what];
	[item setDraggingFrame:NSMakeRect(at.x - 16, at.y - 16, 32, 32) contents:[NSWorkspace.sharedWorkspace iconForFile:self.file]];
	current = self;
	NSDraggingSession *session = [view beginDraggingSessionWithItems:@[ item ] event:event source:self];
	session.animatesToStartingPositionsOnCancelOrFail = NO;
}

// 告诉页面的位置：从网页左上角量
- (NSPoint)onPage:(NSPoint)screen {
	NSView *view = self.home.contentView;
	NSPoint at = [view convertPoint:[self.home convertPointFromScreen:screen] fromView:nil];
	return NSMakePoint(at.x, view.isFlipped ? at.y : NSHeight(view.bounds) - at.y);
}

- (BOOL)copying { return (NSEvent.modifierFlags & NSEventModifierFlagOption) != 0; }

// 只让对方复制，不让移走。自己的窗口不走系统的「放下」，由页面来放
- (NSDragOperation)draggingSession:(NSDraggingSession *)session sourceOperationMaskForDraggingContext:(NSDraggingContext)context {
	return context == NSDraggingContextOutsideApplication ? NSDragOperationCopy : NSDragOperationNone;
}

- (BOOL)ignoreModifierKeysForDraggingSession:(NSDraggingSession *)session { return YES; }

- (void)draggingSession:(NSDraggingSession *)session movedToPoint:(NSPoint)screen {
	if (isOver(self.home, screen)) {
		self.inside = YES;
		NSPoint at = [self onPage:screen];
		deckDragOver(self.turn, (int)at.x, (int)at.y, [self copying]);
	} else if (self.inside) {
		self.inside = NO;
		deckDragOut(self.turn);
	}
}

- (void)draggingSession:(NSDraggingSession *)session endedAtPoint:(NSPoint)screen operation:(NSDragOperation)operation {
	current = nil;
	int how = deckDragQuit;
	if (operation != NSDragOperationNone) how = deckDragLanded;
	else if ((NSEvent.pressedMouseButtons & 1) == 0 && isOver(self.home, screen)) how = deckDragHome; // 还按着的是按了 Esc
	NSPoint at = [self onPage:screen];
	deckDragEnded(self.turn, how, (int)at.x, (int)at.y, [self copying]);
	// 松手被系统收走了，网页还以为按着。补一下，放在窗口外面，不算点了什么
	NSEvent *up = [NSEvent mouseEventWithType:NSEventTypeLeftMouseUp
	                                 location:NSMakePoint(-10000, -10000)
	                            modifierFlags:0
	                                timestamp:NSProcessInfo.processInfo.systemUptime
	                             windowNumber:self.home.windowNumber
	                                  context:nil
	                              eventNumber:0
	                               clickCount:1
	                                 pressure:0];
	[self.home sendEvent:up];
}

- (NSString *)filePromiseProvider:(NSFilePromiseProvider *)provider fileNameForType:(NSString *)type { return self.file.lastPathComponent; }

// 不占主线程，下载多久都行
- (NSOperationQueue *)operationQueueForFilePromiseProvider:(NSFilePromiseProvider *)provider {
	static NSOperationQueue *queue;
	static dispatch_once_t once;
	dispatch_once(&once, ^{ queue = [NSOperationQueue new]; });
	return queue;
}

- (void)filePromiseProvider:(NSFilePromiseProvider *)provider writePromiseToURL:(NSURL *)url completionHandler:(void (^)(NSError *))done {
	// 没做成的原因由 Deck 自己说，这里只让对方知道别等了
	bool ok = deckDragFill(self.turn, (char *)url.fileSystemRepresentation);
	done(ok ? nil : [NSError errorWithDomain:NSCocoaErrorDomain code:NSUserCancelledError userInfo:nil]);
}

@end

void deckDragWatch(uintptr_t window, int turn, const char *file, bool remote, bool folder) {
	deckDragUnwatch();
	DeckDrag *drag = [DeckDrag new];
	drag.turn = turn;
	drag.file = [NSFileManager.defaultManager stringWithFileSystemRepresentation:file length:strlen(file)];
	drag.remote = remote;
	drag.folder = folder;
	drag.home = (__bridge NSWindow *)(void *)window;
	// 按着鼠标时，出了窗口也还是发给这个窗口
	watching = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskLeftMouseDragged handler:^NSEvent *(NSEvent *e) {
		if (current != nil || e.window == nil || e.window != drag.home || isOver(drag.home, NSEvent.mouseLocation)) return e;
		DeckDrag *mine = drag; // 移除以后这个 block 就没了，先留住
		if (watching != nil) [NSEvent removeMonitor:watching];
		watching = nil;
		if (deckDragLeft(mine.turn)) [mine begin:e];
		return nil;
	}];
}

bool deckDragUnwatch(void) {
	if (watching != nil) [NSEvent removeMonitor:watching];
	watching = nil;
	return current != nil;
}
