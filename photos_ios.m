//go:build ios

// Photo and video picker for iOS, used by "Photos…" on a device card.
//
// PHPickerViewController is the system picker: it runs outside the app, so
// no photo-library permission is needed and the app only ever sees what the
// user picked. The picked items are copied to a temporary folder (the system
// deletes its own copy as soon as the load handler returns) and their paths
// are handed to Go, which sends them and then deletes the copies.
//
// By default the originals are sent. Converting to JPEG / H.264 is an option
// in the settings ("Convert photos and videos").

#import <UIKit/UIKit.h>
#import <PhotosUI/PhotosUI.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>

// Implemented in photos_ios.go. paths: newline-separated, "" if nothing was
// picked.
extern void nitrogoPhotosPicked(char *paths);

@interface NitroGoPhotoPicker : NSObject <PHPickerViewControllerDelegate, UIAdaptivePresentationControllerDelegate>
// YES from the moment the picker is shown until its result is reported, so
// the result is reported exactly once whichever way the picker goes away.
@property (atomic, assign) BOOL pending;
@end

static NitroGoPhotoPicker *nitrogoPhotoPicker;

// Also used by preview_ios.m.
UIViewController *nitrogoTopViewController(void) {
    UIWindow *window = nil;
    id<UIApplicationDelegate> appDelegate = UIApplication.sharedApplication.delegate;
    if ([appDelegate respondsToSelector:@selector(window)]) {
        window = appDelegate.window;
    }
    if (window == nil) {
        for (UIScene *scene in UIApplication.sharedApplication.connectedScenes) {
            if (![scene isKindOfClass:[UIWindowScene class]]) {
                continue;
            }
            for (UIWindow *w in ((UIWindowScene *)scene).windows) {
                if (w.isKeyWindow) {
                    window = w;
                    break;
                }
            }
        }
    }
    UIViewController *vc = window.rootViewController;
    while (vc.presentedViewController != nil) {
        vc = vc.presentedViewController;
    }
    return vc;
}

// A path in dir for name that is not taken yet ("IMG_1.jpg", "IMG_1-2.jpg").
static NSString *nitrogoUniquePath(NSString *dir, NSString *name) {
    NSFileManager *fm = [NSFileManager defaultManager];
    NSString *path = [dir stringByAppendingPathComponent:name];
    NSString *stem = [name stringByDeletingPathExtension];
    NSString *ext = [name pathExtension];
    for (int n = 2; [fm fileExistsAtPath:path]; n++) {
        NSString *candidate = [NSString stringWithFormat:@"%@-%d", stem, n];
        if (ext.length > 0) {
            candidate = [candidate stringByAppendingPathExtension:ext];
        }
        path = [dir stringByAppendingPathComponent:candidate];
    }
    return path;
}

@implementation NitroGoPhotoPicker

- (void)report:(NSString *)paths {
    @synchronized(self) {
        if (!self.pending) {
            return;
        }
        self.pending = NO;
    }
    nitrogoPhotosPicked((char *)paths.UTF8String);
}

- (void)picker:(PHPickerViewController *)picker didFinishPicking:(NSArray<PHPickerResult *> *)results {
    [picker dismissViewControllerAnimated:YES completion:nil];
    if (results.count == 0) {
        [self report:@""];
        return;
    }

    NSFileManager *fm = [NSFileManager defaultManager];
    NSString *dir = [[NSTemporaryDirectory() stringByAppendingPathComponent:@"nitrogo-photos"]
        stringByAppendingPathComponent:[NSUUID UUID].UUIDString];
    [fm createDirectoryAtPath:dir withIntermediateDirectories:YES attributes:nil error:nil];

    NSMutableArray<NSString *> *paths = [NSMutableArray array];
    dispatch_group_t group = dispatch_group_create();
    NSUInteger index = 0;
    for (PHPickerResult *result in results) {
        NSItemProvider *provider = result.itemProvider;
        NSString *type = nil;
        if ([provider hasItemConformingToTypeIdentifier:UTTypeMovie.identifier]) {
            type = UTTypeMovie.identifier;
        } else if ([provider hasItemConformingToTypeIdentifier:UTTypeImage.identifier]) {
            type = UTTypeImage.identifier;
        } else {
            type = provider.registeredTypeIdentifiers.firstObject;
        }
        if (type == nil) {
            continue;
        }
        index++;
        NSString *base = provider.suggestedName;
        if (base.length == 0) {
            base = [NSString stringWithFormat:@"photo-%lu", (unsigned long)index];
        }

        dispatch_group_enter(group);
        [provider loadFileRepresentationForTypeIdentifier:type
                                        completionHandler:^(NSURL *url, NSError *error) {
            // The file at url is deleted when this block returns: copy it now.
            if (url != nil) {
                NSString *name = base;
                NSString *ext = url.pathExtension;
                if (ext.length > 0 && [[name pathExtension] caseInsensitiveCompare:ext] != NSOrderedSame) {
                    name = [name stringByAppendingPathExtension:ext];
                }
                @synchronized(paths) {
                    NSString *dst = nitrogoUniquePath(dir, name);
                    if ([fm copyItemAtURL:url toURL:[NSURL fileURLWithPath:dst] error:nil]) {
                        [paths addObject:dst];
                    }
                }
            }
            dispatch_group_leave(group);
        }];
    }
    dispatch_group_notify(group, dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
        NSString *joined;
        @synchronized(paths) {
            joined = [paths componentsJoinedByString:@"\n"];
        }
        [self report:joined];
    });
}

// Swiping the picker down does not always call the method above.
- (void)presentationControllerDidDismiss:(UIPresentationController *)presentationController {
    [self report:@""];
}

@end

// compatible: 0 = the originals as they are in the library (HEIC, HEVC, …);
// 1 = converted by the system to JPEG and H.264, which any computer opens.
void nitrogoPickPhotos(int compatible) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (nitrogoPhotoPicker == nil) {
            nitrogoPhotoPicker = [[NitroGoPhotoPicker alloc] init];
        }
        nitrogoPhotoPicker.pending = YES;

        UIViewController *top = nitrogoTopViewController();
        if (top == nil) {
            [nitrogoPhotoPicker report:@""];
            return;
        }

        PHPickerConfiguration *config = [[PHPickerConfiguration alloc] init];
        config.selectionLimit = 0; // as many as the user wants
        config.filter = [PHPickerFilter anyFilterMatchingSubfilters:@[
            PHPickerFilter.imagesFilter, PHPickerFilter.videosFilter
        ]];
        // "Current" hands over the files untouched: no quality loss and no
        // waiting for a conversion. "Compatible" is the user's opt-in.
        config.preferredAssetRepresentationMode = compatible
            ? PHPickerConfigurationAssetRepresentationModeCompatible
            : PHPickerConfigurationAssetRepresentationModeCurrent;

        PHPickerViewController *picker = [[PHPickerViewController alloc] initWithConfiguration:config];
        picker.delegate = nitrogoPhotoPicker;
        picker.presentationController.delegate = nitrogoPhotoPicker;
        [top presentViewController:picker animated:YES completion:nil];
    });
}
