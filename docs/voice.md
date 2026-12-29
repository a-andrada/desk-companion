# Your own voice

There are two separate things: **voice lines**, which are sound files, and the **voice**
that reads reminders, selected text and whatever you type.

## Voice lines

`voice-lines/` has one folder per occasion. The character plays the sounds in a folder in
random order. Pick one of three ways to fill them:

1. **Your own recordings.** Put `wav`, `mp3` or `ogg` files in the folder for the occasion,
   for example `voice-lines/click/hello.wav`. Any name works.
2. **The Windows voice.** Takes seconds:

   ```powershell
   powershell -ExecutionPolicy Bypass -File voice\windows-lines.ps1
   ```
3. **The voice model** below: much more natural, but a large download.

The texts and the face for each occasion are in `voice-lines/lines.json`. Change them as you
like. Ways 2 and 3 only make sounds that are missing, so delete a file to have it made again.

| Folders | When |
|---|---|
| `greet`, `greet_close` | it starts; the second once it trusts you |
| `click`, `double_click`, `triple_click`, `many_clicks` | clicks |
| `pick_up`, `put_down`, `wake` | dragging and waking it |
| `idle_short`, `idle_story`, `idle_rant`, `idle_secret` | talking by itself |
| `aware_long`, `aware_back`, `aware_late`, `aware_morning` | long work, a break, late, morning |
| `pc_hot`, `pc_low_battery` | busy processor, low battery |
| `reminder`, `reminder_set` | reminders |
| `window_sit`, `window_fell` | sitting on a window and losing it |
| `music`, `reading`, `glitch`, `trust_1` to `trust_4` | dancing, reading aloud, glitches, trust |
| `egg_…` | rare reactions: shaking, holding, ten quick clicks and so on |

An empty folder is fine: it then only changes its face.

## A voice that says anything

Without setup the Windows voice does this. For a better one, install Chatterbox Turbo, an
open model that runs on your own processor.

You need [uv](https://docs.astral.sh/uv/getting-started/installation/) and about 5 GB of free
space; the download is about 3.5 GB. Everything stays inside the `voice` folder.

1. Optional: save a recording of the voice you want as `voice/reference.wav`. It must be
   longer than 5 seconds; 10 to 15 seconds of clear, calm speech without music works best.
   Without it you get the voice that comes with the model.
2. Install. This also makes the missing voice lines, which takes a while:

   ```powershell
   powershell -ExecutionPolicy Bypass -File voice\install.ps1
   ```
3. Right-click the character, choose *Type something to say* and try it.

**Only use a voice you have permission for**: your own, or someone's who agreed.

After changing `reference.wav`, delete the sound files you want again and run:

```powershell
voice\env\Scripts\python.exe voice\speak.py --new
```

`--lines` instead of `--new` makes **all** of them again and replaces numbered files such as
`01.wav`, including your own recordings with such a name.

**Speed:** loading takes up to a minute or more the first time. After that expect roughly
three seconds of work for each second of speech on a mid-range processor.

**Trained voices:** if you have a LoRA adapter for Chatterbox Turbo's text model, put
`adapter.safetensors` and `adapter.json` in `voice/adapter/`. The JSON needs
`{"adapter": {"alpha": …, "rank": …}}`.
