//go:build darwin && cgo

// 中文说明：使用 NSOpenPanel 选择文件或文件夹，仅返回选择结果，不创建业务文件或修改配置。
#import <AppKit/AppKit.h>
#include <string.h>

char *chroniclePickPath(const char *directory, const char *title, int folders, int *cancelled) {
    @autoreleasepool {
        *cancelled = 0;
        if (![NSThread isMainThread]) return NULL;
        @try {
            [NSApplication sharedApplication];
            [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
            NSOpenPanel *panel = [NSOpenPanel openPanel];
            panel.title = [NSString stringWithUTF8String:title] ?: @"选择位置";
            panel.prompt = @"选择";
            panel.canChooseDirectories = folders != 0;
            panel.canChooseFiles = folders == 0;
            panel.allowsMultipleSelection = NO;
            panel.canCreateDirectories = YES;
            panel.showsHiddenFiles = YES;
            panel.resolvesAliases = YES;
            NSString *initial = [NSString stringWithUTF8String:directory];
            if (initial.length) panel.directoryURL = [NSURL fileURLWithPath:initial isDirectory:YES];
            [NSApp activateIgnoringOtherApps:YES];
            if ([panel runModal] != NSModalResponseOK) {
                *cancelled = 1;
                return NULL;
            }
            const char *path = panel.URL.fileSystemRepresentation;
            return path ? strdup(path) : NULL;
        } @catch (NSException *exception) {
            return NULL;
        }
    }
}
