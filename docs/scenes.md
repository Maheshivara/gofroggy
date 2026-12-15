# Scenes and the application loop

An application is a stack of scenes. A **scene** is one screen: a menu, a level,
a dialog. The top scene is the active one; pushing a scene pauses the one below
it, and popping returns to it.

## Writing a scene

Embed `scene.Base`, which does nothing, and override what you need:

| Method | When |
| --- | --- |
| `Init(mgr)` | once, when the scene is pushed; load resources here and return an error if that fails |
| `Update(dt, in)` | every frame, only while the scene is on top; `dt` is in seconds |
| `Draw(d)` | every frame, for every scene on the stack, bottom first, so a dialog can sit over a game |
| `HandleInput(btn, pressed)` | when a button goes down or up, only for the top scene; return true if you used it |
| `Pause()`, `Resume()` | when another scene covers this one, and when it is uncovered |
| `Destroy()` | when the scene is removed; release resources here |

`Init` gets the `SceneManager`, which gives the scene what it needs without
globals:

- `mgr.Drawer()` is the drawing helpers of the current display, and
  `mgr.Drawer().DisplayController` is the display itself, for the size and the
  statistics. Ask for it when needed instead of keeping it, because a
  reconfiguration replaces it.
- `mgr.Push`, `mgr.Pop` and `mgr.Switch` move between scenes. Do not call them
  from `Draw`, `Pause` or `Resume`.
- `mgr.Logf` writes a timestamped line to the application log.
- `mgr.Screenshot` saves the current frame in the background, in the configured directory.
- `mgr.Reconfigure` changes the display configuration while running.

`Draw` should not clear the screen: the loop does that before every frame, with
the background color of the options.

## Running

```go
func main() {
    opts := scene.Options{
        Display:       display.Config{},
        Screenshot: scene.Screenshot{
            Dir:     "/mnt/sdcard/screenshots",
            Buttons: []mapping.InputButton{mapping.L1, mapping.R1},
        },
        LogPath:       "/mnt/sdcard/app.log",
    }
    if err := scene.Run(opts, &menuScene{}); err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }
}
```

`scene.Run` opens the display and the buttons, pushes the first scene and runs
frames at a fixed rate (60 per second unless `FPS` says otherwise). Each frame
it reads the buttons, sends the changes to the top scene, updates it, clears the
screen, draws all scenes and shows the frame. It stops, and restores the
display, when:

- the last scene is popped;
- the quit buttons are held together (SELECT and START unless `Quit` says
  otherwise);
- a scene returns an error from `Update`;
- a scene panics, in which case the panic becomes the error returned by `Run`.

The time passed to `Update` is capped at a tenth of a second, so a stall does not
make animations jump. Screenshots are off unless the application asks for
them, because every game has its own idea of which buttons are free:
`Options.Screenshot.Dir` is where they are saved, and `Options.Screenshot.Buttons`
is the combination that takes one, once per press. Leave `Buttons` empty to bind
it yourself: a scene can call `mgr.Screenshot()` on any event, for example a
menu entry. Setting `Buttons` without `Dir` is an error. With `LogPath` set, log lines also go to that file,
which starts empty on every run and is synced after each line, because the
device has no terminal and can be switched off at any moment.

## Changing the display while running

`mgr.Reconfigure` takes a function that edits a copy of the display
configuration. The display is closed and opened again with the change; if that
fails, the previous configuration is opened again and the error is returned. If
even that fails the application stops with an error. Use it from `Update` or
`HandleInput`. The `pixeltest` example uses it to switch between framebuffer
layers while it runs.

## Without `Run`

`scene.NewSceneManager(drawer)` gives a manager without the loop, for programs
that need their own. It then has no `Reconfigure`.

## Examples

Every example is one scene and a `main` that calls `scene.Run`:

| Example | Shows |
| --- | --- |
| `fps` | animation driven by `dt`, the frame rate and the display timings in the log |
| `input` | button events turned into state with `HandleInput` |
| `font` | loading fonts in `Init` and on demand, changing them with the d-pad |
| `primitives` | the shapes and a settings menu |
| `sprites` | sheet animation, with scenes loaded from embedded files |
| `pixeltest` | `Reconfigure` and the display diagnostics |
