#import <AppKit/AppKit.h>
#import "storage.h"

// A development build plays the game that tools/pmax.py unpacked: the folder
// in PI_GAME_DIR, "game" beside the app, or one that the player chooses.
static NSString *const folderPreference=@"GameFolder";

static BOOL valid_game_folder(NSString *folder) {
    return folder.length && [NSFileManager.defaultManager
        fileExistsAtPath:[folder stringByAppendingPathComponent:@"ILLUSION.386"]];
}
BOOL pf_storage_prepare(NSString **data,NSString **state,NSError **error) {
    NSFileManager *fm=NSFileManager.defaultManager;
    NSURL *base=[fm URLForDirectory:NSApplicationSupportDirectory inDomain:NSUserDomainMask
                    appropriateForURL:nil create:YES error:error];
    if (!base) return NO;
    *state=[base.path stringByAppendingPathComponent:@"Pinball Illusions/State"];
    if (![fm createDirectoryAtPath:*state withIntermediateDirectories:YES
                        attributes:@{NSFilePosixPermissions:@0700} error:error]) return NO;
    NSUserDefaults *defaults=NSUserDefaults.standardUserDefaults;
    NSString *env=NSProcessInfo.processInfo.environment[@"PI_GAME_DIR"];
    NSString *beside=[NSBundle.mainBundle.bundlePath.stringByDeletingLastPathComponent
        stringByAppendingPathComponent:@"game"];
    for (NSString *folder in @[env ?: @"",beside,[defaults stringForKey:folderPreference] ?: @""])
        if (valid_game_folder(folder)) { *data=folder; return YES; }
    while (YES) {
        NSOpenPanel *panel=[NSOpenPanel openPanel];
        panel.canChooseDirectories=YES; panel.canChooseFiles=NO; panel.allowsMultipleSelection=NO;
        panel.message=@"Choose the folder of the unpacked game (it holds ILLUSION.386).";
        panel.prompt=@"Choose";
        if ([panel runModal]!=NSModalResponseOK) return NO;
        if (valid_game_folder(panel.URL.path)) {
            [defaults setObject:panel.URL.path forKey:folderPreference];
            *data=panel.URL.path;
            return YES;
        }
    }
}
// RecompLauncher is not supported yet.
NSString *pf_launcher_directory(void) { return nil; }
BOOL pf_storage_prepare_launcher(NSString *root,NSString *source,NSString *resources,
                                 NSString **data,NSString **state,NSError **error) {
    (void)root; (void)source; (void)resources; (void)data; (void)state; (void)error;
    return NO;
}
BOOL pf_launcher_fullscreen(NSString *state,BOOL *fullscreen) { (void)state; (void)fullscreen; return NO; }
BOOL pf_launcher_save_fullscreen(NSString *state,BOOL fullscreen) { (void)state; (void)fullscreen; return NO; }
