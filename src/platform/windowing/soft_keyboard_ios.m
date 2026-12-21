//go:build ios

#import <UIKit/UIKit.h>
#import <objc/runtime.h>
#import "_cgo_export.h"

// UIKit handles the input method, including marked text. Kaiju owns the
// document, selection and caret. Keep only a space before the insertion
// point so the keyboard can send backspace even on an empty responder.
@interface KaijuKeyboard : UITextView <UITextViewDelegate>
@property(nonatomic) uint64_t session;
@property(nonatomic) BOOL multiline;
@end

@implementation KaijuKeyboard
- (instancetype)init {
    if ((self = [super initWithFrame:CGRectMake(0, 0, 1, 1) textContainer:nil])) {
        self.delegate = self;
        self.alpha = 0.01;
        self.accessibilityElementsHidden = YES;
        self.autocapitalizationType = UITextAutocapitalizationTypeNone;
        self.autocorrectionType = UITextAutocorrectionTypeNo;
        self.spellCheckingType = UITextSpellCheckingTypeNo;
        self.smartQuotesType = UITextSmartQuotesTypeNo;
        self.smartDashesType = UITextSmartDashesTypeNo;
        self.smartInsertDeleteType = UITextSmartInsertDeleteTypeNo;
        UIToolbar *bar = [UIToolbar new];
        bar.items = @[[[UIBarButtonItem alloc] initWithBarButtonSystemItem:UIBarButtonSystemItemFlexibleSpace target:nil action:nil],
                      [[UIBarButtonItem alloc] initWithBarButtonSystemItem:UIBarButtonSystemItemDone target:self action:@selector(done)]];
        [bar sizeToFit];
        self.inputAccessoryView = bar;
    }
    return self;
}

- (BOOL)pointInside:(CGPoint)point withEvent:(UIEvent *)event { return NO; }

- (void)resetBuffer {
    self.text = @" ";
    self.selectedRange = NSMakeRange(1, 0);
}

- (void)done {
    if (!self.session) return;
    kaijuKeyboardEdit(self.session, KaijuDone, NULL, 0);
    self.session = 0;
    [self resignFirstResponder];
}

- (void)textViewDidEndEditing:(UITextView *)view {
    if (self.session) kaijuKeyboardEdit(self.session, KaijuDismiss, NULL, 0);
    self.session = 0;
}

- (BOOL)textView:(UITextView *)view shouldChangeTextInRange:(NSRange)range replacementText:(NSString *)text {
    if (!self.multiline && !view.markedTextRange && [text isEqual:@"\n"]) {
        [self done];
        return NO;
    }
    return YES;
}

- (void)textViewDidChange:(UITextView *)view {
    if (!self.session || view.markedTextRange) return;
    NSString *value = view.text;
    if (!value.length) {
        kaijuKeyboardEdit(self.session, KaijuBackspace, NULL, 0);
    } else {
        if ([value hasPrefix:@" "]) value = [value substringFromIndex:1];
        if (value.length) {
            NSData *utf8 = [value dataUsingEncoding:NSUTF8StringEncoding];
            kaijuKeyboardEdit(self.session, KaijuInsert, (char *)utf8.bytes, (int)utf8.length);
        }
    }
    [self resetBuffer];
}
@end

static char keyboardKey;
void kaijuShowKeyboard(void *layer, uint64_t session, const char *mode, int multiline, int secure) {
    CALayer *surface = (__bridge CALayer *)layer;
    NSString *hint = [[NSString alloc] initWithUTF8String:mode];
    dispatch_async(dispatch_get_main_queue(), ^{
        UIView *view = (UIView *)surface.delegate;
        KaijuKeyboard *keyboard = objc_getAssociatedObject(view, &keyboardKey);
        if (!keyboard) {
            keyboard = [KaijuKeyboard new];
            [view addSubview:keyboard];
            objc_setAssociatedObject(view, &keyboardKey, keyboard, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
        }
        if (keyboard.session == session && keyboard.isFirstResponder) return;
        keyboard.session = 0;
        [keyboard unmarkText];
        keyboard.multiline = multiline;
        keyboard.secureTextEntry = secure;
        keyboard.returnKeyType = multiline ? UIReturnKeyDefault : UIReturnKeyDone;
        keyboard.keyboardType = [hint isEqual:@"numeric"] ? UIKeyboardTypeNumberPad :
            [hint isEqual:@"decimal"] ? UIKeyboardTypeDecimalPad :
            [hint isEqual:@"tel"] ? UIKeyboardTypePhonePad :
            [hint isEqual:@"email"] ? UIKeyboardTypeEmailAddress :
            [hint isEqual:@"url"] ? UIKeyboardTypeURL :
            [hint isEqual:@"number"] ? UIKeyboardTypeNumbersAndPunctuation : UIKeyboardTypeDefault;
        [keyboard resetBuffer];
        keyboard.session = session;
        if (keyboard.isFirstResponder) [keyboard reloadInputViews];
        else [keyboard becomeFirstResponder];
    });
}

void kaijuHideKeyboard(void *layer, uint64_t session) {
    CALayer *surface = (__bridge CALayer *)layer;
    dispatch_async(dispatch_get_main_queue(), ^{
        KaijuKeyboard *keyboard = objc_getAssociatedObject(surface.delegate, &keyboardKey);
        if (keyboard.session != session) return;
        keyboard.session = 0;
        [keyboard resignFirstResponder];
        [keyboard resetBuffer];
    });
}
