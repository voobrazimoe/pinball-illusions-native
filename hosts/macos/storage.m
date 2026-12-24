#import <AppKit/AppKit.h>
#import "storage.h"

// From cmd/piengine. The strings that they return are allocated: an error
// message or NULL, and the game's folder in data.
extern char *pi_import(char *chosen, char *to);
extern int pi_game_ready(char *folder);
extern char *pi_launcher_prepare(char *source, char *state, char **data);
extern int pi_launcher_fullscreen(char *state);
extern int pi_launcher_save_fullscreen(char *state, int on);

static NSString *const folderPreference=@"GameFolder";

static BOOL pi_valid_game_folder(NSString *folder) {
    return folder.length && pi_game_ready((char *)folder.fileSystemRepresentation);
}
BOOL pf_storage_prepare(NSString **data,NSString **state,NSError **error) {
    NSFileManager *fm=NSFileManager.defaultManager;
    NSURL *base=[fm URLForDirectory:NSApplicationSupportDirectory inDomain:NSUserDomainMask
                    appropriateForURL:nil create:YES error:error];
    if (!base) return NO;
    NSString *root=[base.path stringByAppendingPathComponent:@"Pinball Illusions"];
    *state=[root stringByAppendingPathComponent:@"State"];
    if (![fm createDirectoryAtPath:*state withIntermediateDirectories:YES
                        attributes:@{NSFilePosixPermissions:@0700} error:error]) return NO;
    NSString *saved=[NSUserDefaults.standardUserDefaults stringForKey:folderPreference];
    NSString *env=NSProcessInfo.processInfo.environment[@"PI_GAME_DIR"];
    NSString *standard=[root stringByAppendingPathComponent:@"Data"];
    BOOL choose=([NSEvent modifierFlags] & NSEventModifierFlagOption)!=0;
    NSString *folder=env.length ? env : nil;
    if (!folder && !choose) {
        if (pi_valid_game_folder(saved)) { *data=saved; return YES; }
        if (pi_valid_game_folder(standard)) { *data=standard; return YES; }
    }
    while (YES) {
        if (!folder) {
            NSOpenPanel *panel=[NSOpenPanel openPanel];
            panel.canChooseDirectories=YES; panel.canChooseFiles=YES; panel.allowsMultipleSelection=NO;
            panel.message=@"Choose the game's DOS or CD folder, a CD image, a GOG installation or the GOG installer.";
            panel.prompt=@"Choose";
            if ([panel runModal]!=NSModalResponseOK) return NO;
            folder=panel.URL.path;
        }
        if (pi_valid_game_folder(folder)) {
            if (!env.length) [NSUserDefaults.standardUserDefaults setObject:folder forKey:folderPreference];
            *data=folder;
            return YES;
        }
        char *failure=pi_import((char *)folder.fileSystemRepresentation,(char *)standard.fileSystemRepresentation);
        if (!failure) {
            if (!env.length) [NSUserDefaults.standardUserDefaults removeObjectForKey:folderPreference];
            *data=standard;
            return YES;
        }
        NSAlert *alert=[NSAlert new];
        alert.messageText=@"Could not import Pinball Illusions";
        alert.informativeText=[NSString stringWithUTF8String:failure];
        free(failure);
        folder=nil;
        [alert runModal];
    }
}
NSString *pf_launcher_directory(void) {
    const char *value=getenv("RECOMPLAUNCHER_DATA");
    return value && *value ? [NSString stringWithUTF8String:value] : nil;
}
// Under the launcher the imported game, saves and settings.ini all live in
// its folder.
BOOL pf_storage_prepare_launcher(NSString *root,NSString *source,NSString *resources,
                                 NSString **data,NSString **state,NSError **error) {
    (void)resources;
    char *path=NULL;
    char *failure=pi_launcher_prepare((char *)(source.length ? source.fileSystemRepresentation : ""),
                                      (char *)root.fileSystemRepresentation,&path);
    if (failure) {
        if (error) *error=[NSError errorWithDomain:@"PinballIllusions" code:1
            userInfo:@{NSLocalizedDescriptionKey:[NSString stringWithUTF8String:failure] ?: @"The game could not be imported"}];
        free(failure);
        return NO;
    }
    *data=[NSFileManager.defaultManager stringWithFileSystemRepresentation:path length:strlen(path)];
    free(path);
    *state=root;
    return YES;
}
BOOL pf_launcher_fullscreen(NSString *state,BOOL *fullscreen) {
    int on=pi_launcher_fullscreen((char *)state.fileSystemRepresentation);
    if (on<0) return NO;
    *fullscreen=on!=0;
    return YES;
}
BOOL pf_launcher_save_fullscreen(NSString *state,BOOL fullscreen) {
    return pi_launcher_save_fullscreen((char *)state.fileSystemRepresentation,fullscreen)!=0;
}
