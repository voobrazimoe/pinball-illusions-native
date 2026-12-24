/* What the shared macOS host (trilogy/hosts/macos of the Pinball Fantasies
   repository) needs to know about Pinball Illusions. */
#ifndef PF_GAME_H
#define PF_GAME_H
#define PF_GAME_NAME "Pinball Illusions"
/* The refresh of the 350-line mode, which the game runs at. */
#define PF_GAME_HZ 70.086
#define PF_GAME_WINDOW_WIDTH 960
#define PF_GAME_WINDOW_HEIGHT 720
#define PF_GAME_LOGICAL_HEIGHT(w,h) (h)
/* Tab: next table. */
#define PF_GAME_TAB_KEY 15
#endif
