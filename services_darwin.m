//go:build darwin && !ios

// Provider for the macOS Services menu entry "Send with NitroGo".
#import <Cocoa/Cocoa.h>

extern void nitrogoServiceFiles(char *paths);

@interface NitroGoServices : NSObject
- (void)sendFiles:(NSPasteboard *)pboard userData:(NSString *)userData error:(NSString **)error;
@end

@implementation NitroGoServices
- (void)sendFiles:(NSPasteboard *)pboard userData:(NSString *)userData error:(NSString **)error {
    NSArray<NSURL *> *urls = [pboard readObjectsForClasses:@[ [NSURL class] ]
                                                   options:@{NSPasteboardURLReadingFileURLsOnlyKey : @YES}];
    NSMutableArray<NSString *> *paths = [NSMutableArray array];
    for (NSURL *url in urls) {
        if (url.path.length > 0) {
            [paths addObject:url.path];
        }
    }
    if (paths.count == 0) {
        if (error != NULL) {
            *error = @"NitroGo: no files to send.";
        }
        return;
    }
    nitrogoServiceFiles((char *)[[paths componentsJoinedByString:@"\n"] UTF8String]);
}
@end

static NitroGoServices *nitrogoServices;

void nitrogoRegisterServices(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        nitrogoServices = [[NitroGoServices alloc] init];
        [NSApp setServicesProvider:nitrogoServices];
        NSUpdateDynamicServices();
    });
}
