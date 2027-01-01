# Changes from the original

The port plays as the DOS CD version does. What it does differently, on purpose:

- **Enter starts a game** and adds a player until the first ball is launched, as
  in Pinball Fantasies. The original has the number pad's Enter for that, and
  this one launches the ball, as it still does with the later balls.
- **M has three steps**: music and jingles, jingles, effects only. The original
  has on and off.
- **CD tracks play to their end.** The original counts at most 61 of its 70
  frames a second and would cut each one short.
- **Music comes back after a game** on Babewatch and The Vikings, whose end
  tunes stop for good in the original.
- **The Vikings do not hang** when one ball gets more than eight of the random
  awards. The original gives each of them once per ball and then looks for
  another one forever; here they start over.
- **A ball that flies over the side of the table comes back** to the plunger. In
  a multiball one can be knocked off a ramp; the original loses its way then.
- **The high resolutions always work**, so there is no message about the SVGA
  card after the options.
- **F10 opens the options.** In the original they are shown when it starts with
  `/O`.
- **The whole table** can be shown at once, and the score display put at the top
  or the bottom.
- **The picture can be turned** by 90 degrees for a monitor on its side while
  the desktop stays wide. That brings the whole table with it.
- **Leaving the window or the app pauses the ball**, as in Pinball Fantasies. If
  the system ends the app before the player comes back, the next start goes on
  with the game that was suspended. That works once, so it does not take a game
  back in time (`internal/engine/suspend.go`).
- **Softer stereo for headphones.** HEADPHONES in the options, or H, gives each
  side the lows of the other. It is off at first, and then the sound is as before.

The options have rows for these: VIEW, MATRIX, MUSIC, TRACKS, HEADPHONES,
CRT and ROTATE.
