#import <Cocoa/Cocoa.h>
#include "native_darwin.h"

bool deckFullscreen(void) {
	return (NSApp.currentSystemPresentationOptions & NSApplicationPresentationFullScreen) != 0;
}

bool deckAlert(const char *title, const char *text, bool confirm) {
	NSAlert *a = [NSAlert new];
	a.messageText = @(title);
	a.informativeText = @(text);
	a.alertStyle = NSAlertStyleWarning;
	if (confirm) {
		[a addButtonWithTitle:@"取消"]; // 第一个是默认的，直接按回车不会退出
		[a addButtonWithTitle:@"退出"];
	} else {
		[a addButtonWithTitle:@"好"];
	}
	[NSApp activateIgnoringOtherApps:YES];
	return [a runModal] == NSAlertSecondButtonReturn;
}

bool deckSetFiles(const char *paths, int length) {
	NSString *all = [[NSString alloc] initWithBytes:paths length:length encoding:NSUTF8StringEncoding];
	if (all == nil) return false;
	NSMutableArray<NSURL *> *urls = [NSMutableArray array];
	for (NSString *p in [all componentsSeparatedByString:@"\0"]) [urls addObject:[NSURL fileURLWithPath:p]];
	NSPasteboard *board = NSPasteboard.generalPasteboard;
	[board clearContents];
	return [board writeObjects:urls];
}

char *deckFiles(int *length) {
	*length = 0;
	NSArray<NSURL *> *urls = [NSPasteboard.generalPasteboard readObjectsForClasses:@[ NSURL.class ]
	                                                                        options:@{NSPasteboardURLReadingFileURLsOnlyKey : @YES}];
	if (urls.count == 0) return NULL;
	NSMutableArray<NSString *> *paths = [NSMutableArray array];
	for (NSURL *u in urls) [paths addObject:u.path];
	NSData *data = [[paths componentsJoinedByString:@"\0"] dataUsingEncoding:NSUTF8StringEncoding];
	char *out = malloc(data.length);
	if (out == NULL) return NULL;
	memcpy(out, data.bytes, data.length);
	*length = (int)data.length;
	return out;
}

int deckPasteboardSerial(void) { return (int)NSPasteboard.generalPasteboard.changeCount; }

void deckFree(char *data) { free(data); }
