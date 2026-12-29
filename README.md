# Desk Companion

A small animated character that lives on your Windows desktop. It stands, sits on your
windows, reacts to clicks, talks, dances to music and reminds you of things. Written in
Go, straight on the Windows API: no browser engine, no accounts, nothing online.

This repository holds the program and a plain stand-in character, a little robot called
**Bolt**. Bring your own artwork and voice: the guides below say how.

<img src="app/art/pose-stand.png" width="260" alt="Bolt, the stand-in robot">

## Quick start

You need Windows 10 or 11 and [Go](https://go.dev/dl/) 1.27 or newer.

1. Download this repository (green **Code** button, *Download ZIP*) and unpack it.
2. Double-click `build.cmd`. It makes `Companion.exe`.
3. Double-click `Start.cmd`.
4. Optional, to give it a voice in seconds, open PowerShell in the folder and run:

```powershell
powershell -ExecutionPolicy Bypass -File voice\windows-lines.ps1
```

It does not start with Windows by itself. To close it, right-click it and quit.

## Make it yours

| Guide | What it covers |
|---|---|
| [Your own character](docs/character.md) | Pictures, faces, the wave and hair colours |
| [Your own voice](docs/voice.md) | Voice lines, recordings, and a voice that says anything |
| [Changing the program](docs/program.md) | How the code is laid out, commands, testing |

## What it does

- **Drag** it with the left mouse button: it breaks up into shapes and comes back in a pose
  that suits the spot. Drop it on the top edge of a window and it sits there.
- **Click, double-click, triple-click** or keep clicking: each has its own face and lines.
- **Right-click** for the menu: poses, moods, size, hair, habits, sound and display.
- **Reminders** such as `20 stretch` or `18:30 call home`, said out loud.
- **Reads selected text** in any program with Ctrl+Alt+R.
- **Idle chatter**, rare reactions, dancing to music and a trust level that grows.
- **Follows the cursor**, minimises to a small cluster of shapes, hides in fullscreen games.

Everything is in the menu and can be turned off. Settings are kept in `settings.json`
beside the program; delete it to start fresh.

**Privacy:** nothing is sent anywhere. For music it only reads how loud the speakers are.
For its remarks it only looks at times and percentages (idle time, processor, battery).
Selected text is read only when you press the shortcut.

## Artwork and voices

Only use pictures and voices you made or are allowed to use, and do not clone a real
person's voice without their consent. The `.gitignore` keeps your voice files out of the
repository; your pictures in `app/art/` are **not** ignored, so think before you push a fork.

## Licence

[MIT](LICENSE): use and change it as you like, and keep the copyright notice. This covers the
code and the Bolt artwork. The voice model that `voice/install.ps1` downloads has its own terms.
