// Run on an arm64 iOS simulator, without opening the Files UI.
#import "../../../src/platform/windowing/document_picker_ios.m"
#include <assert.h>

// Intercept presentation to check the provider sees a named private copy.
@interface TestExport : KaijuDocumentTransfer
@end
@implementation TestExport
- (void)present:(CALayer *)layer file:(NSURL *)file {
    assert(NSThread.isMainThread);
    assert(![file isEqual:self.staging]);
    assert([file.lastPathComponent isEqual:self.request[@"name"]]);
    assert([[NSData dataWithContentsOfURL:file] isEqual:[NSData dataWithContentsOfURL:self.staging]]);
    [self finish:@{@"name": file.lastPathComponent}];
}
@end

static NSDictionary *pollTransfer(void *handle) {
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:5];
    char *reply;
    while (!(reply = kaijuDocumentPoll(handle))) {
        assert(deadline.timeIntervalSinceNow > 0);
        [NSRunLoop.currentRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.01]];
    }
    NSData *data = [NSData dataWithBytesNoCopy:reply length:strlen(reply) freeWhenDone:YES];
    return [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
}

int main(void) {
    @autoreleasepool {
        NSFileManager *fm = NSFileManager.defaultManager;
        NSURL *dir = [fm.temporaryDirectory URLByAppendingPathComponent:NSUUID.UUID.UUIDString isDirectory:YES];
        assert([fm createDirectoryAtURL:dir withIntermediateDirectories:NO attributes:nil error:nil]);
        NSURL *source = [dir URLByAppendingPathComponent:@"水 🐳.pxl"];
        NSURL *target = [dir URLByAppendingPathComponent:@"import-1"];
        NSData *data = [NSMutableData dataWithLength:65537];
        assert([data writeToURL:source atomically:YES]);
        assert([NSData.data writeToURL:target atomically:YES]);
        assert(!copyDocument(source, target, data.length - 1));
        assert([NSData dataWithContentsOfURL:target].length == 0);

        KaijuDocumentTransfer *t = [KaijuDocumentTransfer new];
        t.request = @{@"op": @"open", @"limit": @(data.length)};
        t.staging = target;
        void *handle = (__bridge_retained void *)t;
        assert(kaijuDocumentPoll(handle) == NULL);
        id sender = [NSObject new];
        [t documentPicker:sender didPickDocumentsAtURLs:@[source]];
        [t presentationControllerDidDismiss:sender];
        assert([pollTransfer(handle)[@"name"] isEqual:source.lastPathComponent]);
        assert([[NSData dataWithContentsOfURL:target] isEqual:data]);
        assert(!copyDocument(source, target, data.length));

        t = [KaijuDocumentTransfer new];
        [t documentPickerWasCancelled:sender];
        assert([pollTransfer((__bridge_retained void *)t)[@"canceled"] boolValue]);

        for (NSString *op in @[@"create", @"share"]) {
            t = [TestExport new];
            t.request = @{@"op": op, @"name": @"Test file.png"};
            t.staging = target;
            [t start:nil];
            assert([pollTransfer((__bridge_retained void *)t)[@"name"] isEqual:@"Test file.png"]);
            assert(!t.exportDirectory);
            assert([[NSData dataWithContentsOfURL:target] isEqual:data]);
        }
        assert([fm removeItemAtURL:dir error:nil]);
        puts("iOS document transfer checks passed");
    }
    return 0;
}
