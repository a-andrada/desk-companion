# Your own character

Everything you see comes from `app/art/`. Replace the pictures there, keep the names, and
start the program again. Bolt's files show what is expected; to get them back at any time:

```powershell
cd tools\sample-art; go run . ..\..\app\art
```

This overwrites the pictures in `app/art/`, so keep your own somewhere safe.

## The files

| Files | Size | What |
|---|---|---|
| `pose-*.png` | square, 836 × 836 | the nine poses, with the relaxed face |
| `face-*.png` | small, any size | 28 faces, laid over the poses |
| `layout.json` | | where the face sits in every pose |
| `wave/01.png` to `40.png` | square, 627 × 627 | the wave when it arrives (optional) |
| `hair/…` | same size as its picture | which pixels are hair (optional) |

All pictures are PNG with a transparent background.

## 1. Draw on a square of 1254

Places are counted on a square canvas of **1254 × 1254**, whatever size you save. Draw at
that size and shrink to 836 at the end. Keep these fixed points:

| What | Place on the canvas |
|---|---|
| Middle of the figure | x = 627 |
| The floor, where feet touch | y = 1166 |
| The seat in `sit-edge`, where it sits on a window | y = 783 |
| The hands or feet that hold on in both `ceiling` poses | y = about 100 |
| Middle of the face in `sleep` | x = 394, y = 1047, turned 7° to the left |

The nine poses: `stand`, `sit-floor`, `sit-edge`, `crouch`, `sleep`, `ceiling` (hangs by the
hands), `ceiling-upside-down`, `dock-left` and `dock-right` (holds on to a side).

**Starting small?** Make only `pose-stand.png` and copy it under the other eight names. Give
all of them the same place in `layout.json`, and add real poses later.

## 2. Cut out the faces

A face is a small picture laid over the pose, so only the part that changes has to be in it:
eyes, brows and mouth.

1. Choose a rectangle around the face in `pose-stand`, for example 170 × 130.
2. Draw each expression in that place at full (1254) size.
3. Save just that rectangle as `face-NAME.png`. Everything outside the face transparent.

The program covers the relaxed face with it, so the old eyes and mouth must be painted over.

| Used for | Names |
|---|---|
| Moods | `relaxed` `happy` `attentive` `smirk` `flirty` `excited` `laughing` `thinking` `focused` `skeptical` `surprised` `embarrassed` `concerned` `sad` `annoyed` `sleepy` |
| Blinking | `blink_half` `blink_closed` `wink_half` `wink_closed` `surprised_closed` |
| Looking around | `look_left` `look_right` `look_up` `look_down` |
| Talking | `mouth_small` `mouth_round` `mouth_wide` |

## 3. Say where the face goes

In `layout.json`, each pose has the **middle** of the face, its turn and its scale:

```json
"sit-floor": { "at": [627, 740], "angle": 0, "scale": 1 }
```

- `at`: x and y on the 1254 canvas.
- `angle`: in radians, clockwise. Upside down is `3.14159`.
- `scale`: 1 means as big as in `stand`.
- `sleep` stays as it is, with no `at`: that face never changes.

If blinking looks shifted in a pose, change its `at` by a few units and start again.

## 4. Optional: the wave

40 frames of `stand` waving, played in about 3.4 seconds. Without the `wave` folder the
character simply appears.

## 5. Optional: hair colours and cuts

The menu recolours hair and gives it other cuts. For that:

- Paint the hair in exactly `#FF0033`. Darker reds work too; white highlights stay white.
- For every pose make a grey picture of the same size in `hair/`, with the same name:
  **255** where there is only hair, **200** on edges where hair touches something else,
  **0** everywhere else. Frames of the wave go in `hair/wave/`.

Without `hair/`, the hair in the poses keeps the look you drew. The cuts are outlines around
the face, in `cutShapes` in `companion/hair.go`. They suit a head about 250 units wide.

## If something is wrong

A missing or broken picture is written down in `desk-companion.log` in the Windows temp
folder: press Win+R and enter `%TEMP%\desk-companion.log`.
