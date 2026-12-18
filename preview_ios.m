//go:build ios

// Quick Look preview of received files, for "Show" on iOS. The system
// viewer shows photos, videos, PDFs and documents, swipes between several
// files, and its Share button saves to Photos or Files, prints and so on.

#import <UIKit/UIKit.h>
#import <QuickLook/QuickLook.h>

extern UIViewController *nitrogoTopViewController(void); // photos_ios.m

@interface NitroGoPreview : NSObject <QLPreviewControllerDataSource>
@property (nonatomic, strong) NSArray<NSURL *> *urls;
@end

@implementation NitroGoPreview
- (NSInteger)numberOfPreviewItemsInPreviewController:(QLPreviewController *)controller {
    return (NSInteger)self.urls.count;
}
- (id<QLPreviewItem>)previewController:(QLPreviewController *)controller previewItemAtIndex:(NSInteger)index {
    return self.urls[(NSUInteger)index];
}
@end

// The controller only holds its data source weakly.
static NitroGoPreview *nitrogoPreviewSource;

// paths: newline-separated. Returns at once; the preview opens on the main
// thread.
void nitrogoPreview(char *paths, int start) {
    NSString *list = [NSString stringWithUTF8String:paths];
    dispatch_async(dispatch_get_main_queue(), ^{
        NSMutableArray<NSURL *> *urls = [NSMutableArray array];
        for (NSString *p in [list componentsSeparatedByString:@"\n"]) {
            if (p.length > 0) {
                [urls addObject:[NSURL fileURLWithPath:p]];
            }
        }
        UIViewController *top = nitrogoTopViewController();
        if (urls.count == 0 || top == nil) {
            return;
        }
        nitrogoPreviewSource = [[NitroGoPreview alloc] init];
        nitrogoPreviewSource.urls = urls;
        QLPreviewController *ql = [[QLPreviewController alloc] init];
        ql.dataSource = nitrogoPreviewSource;
        ql.currentPreviewItemIndex = MIN((NSInteger)start, (NSInteger)urls.count - 1);
        [top presentViewController:ql animated:YES completion:nil];
    });
}
