/* What the shared macOS host (trilogy/hosts/macos of the Pinball Fantasies
   repository) needs to know about Pinball Illusions. */
#ifndef PF_GAME_H
#define PF_GAME_H
#define PF_GAME_NAME "Pinball Illusions"
/* The refresh of the menu and the 350-line mode; the others run at 60. */
#define PF_GAME_HZ 70.086
#define PF_GAME_WINDOW_WIDTH 960
#define PF_GAME_WINDOW_HEIGHT 720
/* As Shape in internal/engine. */
#define PF_GAME_LOGICAL_HEIGHT(w,h) \
    ((w)==320&&(h)==400 ? 240 : (w)==640&&(h)==240 ? 480 : (h)==290 ? 145 : (h)==224 ? 269 : (h)==200 || (h)==400 ? (h)*6/5 : (h))
/* Tab, Caps Lock, Shift and Ctrl, for the hidden greetings. */
#define PF_GAME_TAB_KEY 15
#define PF_GAME_MODIFIER_KEYS 1
#endif
