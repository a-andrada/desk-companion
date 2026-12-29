# Changing the program

Build with `build.cmd`, or by hand:

```powershell
cd companion; go build -ldflags "-H windowsgui -s -w" -o ..\Companion.exe .
```

Close the running character first, or the old file cannot be replaced: `.\Companion.exe quit`

## Where things are

| File in `companion/` | What |
|---|---|
| `main.go` | start and commands |
| `character.go` | what it does: poses, faces, clicks, talking |
| `settings.go`, `menu.go`, `panel.go` | what is remembered, the menu, how the menu looks |
| `picture.go`, `hair.go`, `stream.go` | drawing, hair, the shapes it turns into |
| `chatter.go`, `eggs.go`, `aware.go`, `remind.go` | talking by itself, rare reactions, remarks and trust, reminders |
| `perch.go`, `dance.go`, `music.go`, `selection.go` | sitting on windows, dancing, loudness, reading selected text |
| `sound.go`, `voice.go` | playing sounds, asking the voice program |
| `windows.go` | everything that talks to Windows |
| `trial.go` | extra commands for tests |

Everything about the character runs on one thread, the one that owns its window. Slow work
happens beside it and reports back through `later()`.

Common changes: the menu title is in `menu.go`, the hair colours in `dyeColors` and the trust
levels in `trustLevels`.

## Commands

The running character can be told things from a script:

```powershell
.\Start.cmd say "The build is done"
```

Others: `show`, `hide`, `peek` (minimise), `wave`, `mood happy`, `pose sit-floor`,
`hair bob`, `colour blue`, `size 440`, `play "C:\sound.wav"`, `remind "20 stretch"`,
`type`, `quit`.

## Another voice program

`voice.go` starts a program and talks to it over its input and output. The program writes
`READY`. Then it gets one line per request, `output file<TAB>text` encoded as base64, makes
the sound file, and answers `OK` or `FAIL`. `voice/windows-voice.ps1` is a short example.

## Tests

```powershell
cd companion; go test ./...
```

If something goes wrong, look at `%TEMP%\desk-companion.log`.
