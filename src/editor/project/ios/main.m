// Shared by the editor and the standalone sphere test.
#import <UIKit/UIKit.h>
#import <QuartzCore/CAMetalLayer.h>
#import "Kaiju.h"

@interface KaijuView : UIView
@end
@implementation KaijuView
+ (Class)layerClass { return CAMetalLayer.class; }
- (instancetype)initWithFrame:(CGRect)frame {
    if ((self = [super initWithFrame:frame])) {
        self.multipleTouchEnabled = YES;
        UIHoverGestureRecognizer *hover = [[UIHoverGestureRecognizer alloc]
            initWithTarget:self action:@selector(pencilHover:)];
        hover.allowedTouchTypes = @[@(UITouchTypePencil)];
        hover.cancelsTouchesInView = NO;
        [self addGestureRecognizer:hover];
    }
    return self;
}

- (void)sendTouches:(NSSet<UITouch *> *)touches phase:(KaijuPhase)phase {
    CGRect bounds = self.bounds;
    if (CGRectIsEmpty(bounds)) return;
    for (UITouch *touch in touches) {
        BOOL pencil = touch.type == UITouchTypePencil;
        if (!pencil && touch.type != UITouchTypeDirect) continue;
        CGPoint p = [touch preciseLocationInView:self];
        CGFloat pressure = 0;
        if (phase == KaijuDown || phase == KaijuMove) {
            CGFloat limit = touch.maximumPossibleForce;
            pressure = pencil && limit > 0 ? MIN(1, MAX(0, touch.force / limit)) : 1;
        }
        // UITouch identity is stable for the contact. Only the numeric token
        // crosses the bridge, never a retained UIKit object.
        KaijuPointer((uintptr_t)(__bridge void *)touch, phase, pencil,
                     (p.x - bounds.origin.x) / bounds.size.width,
                     (p.y - bounds.origin.y) / bounds.size.height, pressure, 0);
    }
}

- (void)touchesBegan:(NSSet<UITouch *> *)touches withEvent:(UIEvent *)event {
    [self sendTouches:touches phase:KaijuDown];
}
- (void)touchesMoved:(NSSet<UITouch *> *)touches withEvent:(UIEvent *)event {
    [self sendTouches:touches phase:KaijuMove];
}
- (void)touchesEnded:(NSSet<UITouch *> *)touches withEvent:(UIEvent *)event {
    [self sendTouches:touches phase:KaijuUp];
}
- (void)touchesCancelled:(NSSet<UITouch *> *)touches withEvent:(UIEvent *)event {
    [self sendTouches:touches phase:KaijuCancel];
}

- (void)pencilHover:(UIHoverGestureRecognizer *)hover {
    KaijuPhase phase;
    switch (hover.state) {
        case UIGestureRecognizerStateBegan: phase = KaijuHoverEnter; break;
        case UIGestureRecognizerStateChanged: phase = KaijuHoverMove; break;
        case UIGestureRecognizerStateCancelled:
        case UIGestureRecognizerStateEnded: phase = KaijuHoverExit; break;
        default: return;
    }
    CGRect bounds = self.bounds;
    if (CGRectIsEmpty(bounds)) return;
    CGPoint p = [hover locationInView:self];
    CGFloat distance = 0;
    if (@available(iOS 16.1, *)) distance = hover.zOffset;
    KaijuPointer(0, phase, YES, (p.x - bounds.origin.x) / bounds.size.width,
                 (p.y - bounds.origin.y) / bounds.size.height, 0, distance);
}

- (void)layoutSubviews {
    [super layoutSubviews];
    CAMetalLayer *layer = (CAMetalLayer *)self.layer;
    CGFloat scale = self.window.screen.scale;
    if (scale == 0) return;
    layer.contentsScale = scale;
    CGSize size = CGSizeMake(round(self.bounds.size.width * scale),
                             round(self.bounds.size.height * scale));
    if (!CGSizeEqualToSize(layer.drawableSize, size)) {
        KaijuCancelInput();
        layer.drawableSize = size;
    }
}
@end

@interface KaijuController : UIViewController
@property(nonatomic, strong) KaijuView *surface;
@property(nonatomic, strong) CADisplayLink *displayLink;
@property(nonatomic) BOOL started;
@end
@implementation KaijuController
- (void)loadView {
    self.view = [UIView new];
    self.surface = [KaijuView new];
    self.surface.translatesAutoresizingMaskIntoConstraints = NO;
    [self.view addSubview:self.surface];
    UIKeyboardLayoutGuide *keyboard = self.view.keyboardLayoutGuide;
    if (@available(iOS 17.0, *)) keyboard.usesBottomSafeArea = NO;
    [NSLayoutConstraint activateConstraints:@[
        [self.surface.leadingAnchor constraintEqualToAnchor:self.view.leadingAnchor],
        [self.surface.trailingAnchor constraintEqualToAnchor:self.view.trailingAnchor],
        [self.surface.topAnchor constraintEqualToAnchor:self.view.topAnchor],
        [self.surface.bottomAnchor constraintEqualToAnchor:keyboard.topAnchor],
    ]];
}
- (BOOL)prefersStatusBarHidden { return YES; }
- (void)viewDidAppear:(BOOL)animated {
    [super viewDidAppear:animated];
    if (self.displayLink) return;
    self.displayLink = [CADisplayLink displayLinkWithTarget:self selector:@selector(frame:)];
    [self.displayLink addToRunLoop:NSRunLoop.mainRunLoop forMode:NSRunLoopCommonModes];
}
- (void)frame:(CADisplayLink *)link {
    if (UIApplication.sharedApplication.applicationState != UIApplicationStateActive) return;
    CAMetalLayer *layer = (CAMetalLayer *)self.surface.layer;
    CGSize size = layer.drawableSize;
    if (size.width < 1 || size.height < 1) return;
    if (!self.started) {
        self.started = YES;
        CGFloat scale = layer.contentsScale;
        // The Go host owns its render thread. Keep UIKit free to service Metal.
        dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INTERACTIVE, 0), ^{
            @autoreleasepool {
                KaijuStart((__bridge void *)layer, size.width, size.height, scale);
            }
        });
    }
    KaijuFrame(size.width, size.height);
}
@end

@interface AppDelegate : UIResponder <UIApplicationDelegate>
@property(nonatomic, strong) UIWindow *window;
@end
@implementation AppDelegate
- (void)applicationWillResignActive:(UIApplication *)application {
    KaijuCancelInput();
}
- (BOOL)application:(UIApplication *)application didFinishLaunchingWithOptions:(NSDictionary *)options {
    if (![NSFileManager.defaultManager changeCurrentDirectoryPath:NSBundle.mainBundle.resourcePath]) return NO;
    self.window = [[UIWindow alloc] initWithFrame:UIScreen.mainScreen.bounds];
    self.window.rootViewController = [KaijuController new];
    [self.window makeKeyAndVisible];
    return YES;
}
@end

int main(int argc, char **argv) {
    @autoreleasepool {
        return UIApplicationMain(argc, argv, nil, NSStringFromClass(AppDelegate.class));
    }
}
