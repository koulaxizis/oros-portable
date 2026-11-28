//go:build darwin

// The reopen event of orOS.app (macos_darwin.go).

#import <Cocoa/Cocoa.h>

extern void orosReopen(void);

@interface OrosReopen : NSObject
@end

@implementation OrosReopen
- (void)reopen:(NSAppleEventDescriptor *)event withReply:(NSAppleEventDescriptor *)reply {
	orosReopen();
}
@end

static OrosReopen *orosReopenHandler;

// Opening orOS.app again while it runs sends the running app a reopen
// event (Finder, the Dock, Spotlight, Launchpad). AppKit installs its own
// handler while it starts, so this one goes in after that, on the main
// thread.
void orosInstallReopen(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		orosReopenHandler = [OrosReopen new];
		[[NSAppleEventManager sharedAppleEventManager]
			setEventHandler:orosReopenHandler
			andSelector:@selector(reopen:withReply:)
			forEventClass:kCoreEventClass
			andEventID:kAEReopenApplication];
	});
}
