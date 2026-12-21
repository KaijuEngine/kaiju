//go:build ios

#import <UIKit/UIKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#include <sys/stat.h>
#include <fcntl.h>
#include <unistd.h>

// UIDocumentPicker delegates are weak. The Go picker retains this object
// until the result has been consumed, including during coordinated I/O.
@interface KaijuDocumentTransfer : NSObject <UIDocumentPickerDelegate, UIAdaptivePresentationControllerDelegate>
@property(nonatomic, strong) NSDictionary *request;
@property(nonatomic, strong) NSURL *staging;
@property(nonatomic, strong) NSURL *exportDirectory;
@property(nonatomic) BOOL reading;
@property(atomic, copy) NSString *result;
@end

// Stream into the caller's existing, empty staging file. Do not rely on
// size metadata from a remote provider and never truncate a populated file.
static BOOL copyDocument(NSURL *source, NSURL *target, int64_t limit) {
    int inFD = open(source.fileSystemRepresentation, O_RDONLY | O_NOFOLLOW | O_NONBLOCK);
    if (inFD < 0) return NO;
    struct stat info;
    BOOL ok = fstat(inFD, &info) == 0 && S_ISREG(info.st_mode) && info.st_size <= limit;
    int outFD = ok ? open(target.fileSystemRepresentation, O_WRONLY | O_NOFOLLOW | O_NONBLOCK) : -1;
    ok = outFD >= 0 && fstat(outFD, &info) == 0 && S_ISREG(info.st_mode)
        && info.st_size == 0 && info.st_nlink == 1;
    char buffer[32768];
    while (ok) {
        ssize_t n = read(inFD, buffer, sizeof(buffer));
        if (n == 0) break;
        if (n < 0 && errno == EINTR) continue;
        if (n < 0 || n > limit) {
            ok = NO;
            break;
        }
        limit -= n;
        for (ssize_t pos = 0; pos < n;) {
            ssize_t written = write(outFD, buffer + pos, n - pos);
            if (written < 0 && errno == EINTR) continue;
            if (written <= 0) {
                ok = NO;
                break;
            }
            pos += written;
        }
    }
    close(inFD);
    if (outFD >= 0 && close(outFD) != 0) ok = NO;
    return ok;
}

@implementation KaijuDocumentTransfer

- (void)finish:(NSDictionary *)response {
    if (self.result) return;
    if (self.exportDirectory) {
        [NSFileManager.defaultManager removeItemAtURL:self.exportDirectory error:nil];
        self.exportDirectory = nil;
    }
    NSData *data = [NSJSONSerialization dataWithJSONObject:response options:0 error:nil];
    self.result = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
}

- (void)documentPickerWasCancelled:(UIDocumentPickerViewController *)controller {
    [self finish:@{@"canceled": @YES}];
}

- (void)presentationControllerDidDismiss:(UIPresentationController *)controller {
    if (!self.reading) [self finish:@{@"canceled": @YES}];
}

- (void)documentPicker:(UIDocumentPickerViewController *)controller didPickDocumentsAtURLs:(NSArray<NSURL *> *)urls {
    NSURL *source = urls.firstObject;
    if (!source) {
        [self finish:@{@"canceled": @YES}];
        return;
    }
    if (![self.request[@"op"] isEqual:@"open"]) {
        [self finish:@{@"name": source.lastPathComponent ?: @""}];
        return;
    }
    self.reading = YES;
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
        @autoreleasepool {
            BOOL access = [source startAccessingSecurityScopedResource];
            NSFileCoordinator *coordinator = [[NSFileCoordinator alloc] initWithFilePresenter:nil];
            __block BOOL copied = NO;
            NSError *error = nil;
            [coordinator coordinateReadingItemAtURL:source options:0 error:&error byAccessor:^(NSURL *url) {
                copied = copyDocument(url, self.staging, [self.request[@"limit"] longLongValue]);
            }];
            if (access) [source stopAccessingSecurityScopedResource];
            dispatch_async(dispatch_get_main_queue(), ^{
                if (copied && !error) {
                    [self finish:@{@"name": source.lastPathComponent ?: @""}];
                } else {
                    [self finish:@{@"error": @"Cannot read document or document exceeds size limit"}];
                }
            });
        }
    });
}

- (void)present:(CALayer *)layer file:(NSURL *)file {
    UIView *view = (UIView *)layer.delegate;
    UIViewController *host = view.window.rootViewController;
    if (!host || !host.view.window || host.presentedViewController) {
        [self finish:@{@"error": @"Document presenter unavailable"}];
        return;
    }
    if ([self.request[@"op"] isEqual:@"share"]) {
        UIActivityViewController *sheet = [[UIActivityViewController alloc]
            initWithActivityItems:@[file] applicationActivities:nil];
        sheet.popoverPresentationController.sourceView = view;
        sheet.popoverPresentationController.sourceRect = CGRectMake(CGRectGetMidX(view.bounds), CGRectGetMidY(view.bounds), 1, 1);
        sheet.completionWithItemsHandler = ^(UIActivityType type, BOOL completed, NSArray *items, NSError *error) {
            if (error) [self finish:@{@"error": error.localizedDescription}];
            else [self finish:completed ? @{} : @{@"canceled": @YES}];
        };
        [host presentViewController:sheet animated:YES completion:nil];
        return;
    }
    UIDocumentPickerViewController *picker;
    if (file) {
        picker = [[UIDocumentPickerViewController alloc] initForExportingURLs:@[file] asCopy:YES];
    } else {
        NSString *mime = self.request[@"mime"];
        UTType *type = [mime isEqual:@"*/*"] ? UTTypeData :
            [mime isEqual:@"image/*"] ? UTTypeImage : [UTType typeWithMIMEType:mime];
        picker = [[UIDocumentPickerViewController alloc] initForOpeningContentTypes:@[type ?: UTTypeData] asCopy:NO];
    }
    picker.delegate = self;
    [host presentViewController:picker animated:YES completion:nil];
    picker.presentationController.delegate = self;
}

// Use a named copy for both export and sharing. A provider never gets a
// handle to the application's original file or its containing directory.
- (void)start:(CALayer *)layer {
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
        @autoreleasepool {
            NSURL *file = nil;
            if (![self.request[@"op"] isEqual:@"open"]) {
                NSFileManager *manager = NSFileManager.defaultManager;
                NSURL *dir = [manager.temporaryDirectory URLByAppendingPathComponent:NSUUID.UUID.UUIDString isDirectory:YES];
                file = [dir URLByAppendingPathComponent:self.request[@"name"]];
                NSError *error = nil;
                if ([manager createDirectoryAtURL:dir withIntermediateDirectories:NO attributes:nil error:&error]) {
                    self.exportDirectory = dir;
                    [manager copyItemAtURL:self.staging toURL:file error:&error];
                }
                if (error) {
                    [self finish:@{@"error": error.localizedDescription}];
                    return;
                }
            }
            dispatch_async(dispatch_get_main_queue(), ^{ [self present:layer file:file]; });
        }
    });
}
@end

void *kaijuDocumentStart(void *layer, const char *request) {
    @autoreleasepool {
        NSData *data = [NSData dataWithBytes:request length:strlen(request)];
        NSDictionary *args = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
        NSString *path = args[@"path"];
        NSString *name = args[@"name"];
        NSString *home = [NSHomeDirectory().stringByResolvingSymlinksInPath stringByAppendingString:@"/"];
        if (!path.isAbsolutePath || ![path.stringByResolvingSymlinksInPath hasPrefix:home]) return NULL;
        NSDictionary *attrs = [NSFileManager.defaultManager attributesOfItemAtPath:path error:nil];
        if (![attrs.fileType isEqual:NSFileTypeRegular]) return NULL;
        if (![args[@"op"] isEqual:@"open"] && (![name isEqual:name.lastPathComponent] ||
            [name isEqual:@"."] || [name isEqual:@".."] || [name containsString:@"\0"])) return NULL;
        KaijuDocumentTransfer *transfer = [KaijuDocumentTransfer new];
        transfer.request = args;
        transfer.staging = [NSURL fileURLWithPath:path];
        [transfer start:(__bridge CALayer *)layer];
        return (__bridge_retained void *)transfer;
    }
}

char *kaijuDocumentPoll(void *handle) {
    @autoreleasepool {
        KaijuDocumentTransfer *transfer = (__bridge KaijuDocumentTransfer *)handle;
        NSString *result = transfer.result;
        if (!result) return NULL;
        char *copy = strdup(result.UTF8String);
        if (copy) CFRelease(handle);
        return copy;
    }
}
