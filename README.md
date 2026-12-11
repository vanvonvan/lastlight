<p align="center">
  <img src="assets/banner.png" alt="lastlight" width="100%">
</p>

<p align="center">
  <b>Race a ribbon of light round a black hole. Each lap, the last ship is dropped in and the hole grows.</b><br>
  The light really bends: the road, the ships and the stars curve round the hole, you see rivals who are
  behind it, and your lance bends round it to hit them.
</p>

<p align="center">
  <img alt="Go 1.27" src="https://img.shields.io/badge/Go-1.27-e8a24a">
  <img alt="Ebitengine 2.10" src="https://img.shields.io/badge/Ebitengine-2.10-3ac0e8">
  <img alt="macOS and Linux" src="https://img.shields.io/badge/macOS%20%7C%20Linux-ready%20to%20run-3f8f5a">
  <img alt="No image or audio files in the game" src="https://img.shields.io/badge/Image%20%26%20audio%20files-none-101820">
  <img alt="License GPL-2.0-or-later" src="https://img.shields.io/badge/License-GPL--2.0--or--later-blue">
</p>

---

## The race

<p align="center">
  <img src="assets/dive.png" alt="Diving past the hole on a gold road, with rivals alongside and the road ahead bent over the hole" width="100%">
</p>

<p align="center">
  <img src="assets/lance.png" alt="Firing the lance on a red road, with the brackets on a rival seen round the hole" width="49%">
  <img src="assets/last.png" alt="In last place, with a warning that a rival is aiming" width="49%">
  <img src="assets/title.png" alt="The title, over the hole and its road" width="49%">
  <img src="assets/parts.png" alt="Between races: three parts to choose from" width="49%">
</p>

<p align="center">
  <sub>Taken by <code>tools/shot</code>, which draws the real game without a window.</sub>
</p>

## Features

- 🕳️ **A black hole that bends light.** Everything you see follows light's real paths round a black
  hole that isn't spinning. The far side of the disk stands up over the top, and the road folds round the edge.
- 🏁 **Eight start, one finishes.** Each time the pack completes a lap, the ship in last place is
  dropped into the hole. It grows, pulls harder and blots out more of the sky.
- 🎯 **A lance that goes round corners.** It hits the ship in the brackets, even one that is behind the
  hole. Rivals shoot back, and you get a warning in time to swerve.
- ⏳ **Slip time.** Spend flux to slow every ship but yours.
- 🔥 **Dive for speed.** Gravity drags you toward the hole and speeds you up on the way down. Flying
  close fills your coil with flux, which pays for the boost, the lance and slipping.
- 🛠️ **A season of five circuits.** Finish high enough to go on, with three lives. After each circuit
  choose one of three parts, from sixteen, such as Prism, which splits the lance, or Mirror skin,
  which sends lances back.
- 📅 **Today's circuit** is a new road every day, the same for everyone. **Time trials** race your own best lap's ghost.
- 🔊 **All the sound is made as it plays**, engines, music and the hole itself.
- 🖥️ **Sharp at any size**, from a small window to full screen on a Retina display.

And when you lose, don't skip the fall.

## Download

Get the file for your computer from the [latest release](https://github.com/vanvonvan/lastlight/releases/latest).
There is nothing else to install.

| Computer | File |
|---|---|
| Mac, Apple Silicon or Intel, macOS 13 or newer | `Lastlight-…-macos.zip` |
| Linux, most PCs | `Lastlight-…-linux-x86_64.tar.gz` |
| Linux on ARM | `Lastlight-…-linux-arm64.tar.gz` |

**On a Mac**

1. Double-click the zip, and drag **Lastlight** to your Applications folder.
2. Open it. The first time, macOS says it can't check the app, because it isn't registered with Apple.
   Click **Done**.
3. Open **System Settings → Privacy & Security**, scroll down, and click **Open Anyway** next to Lastlight.
   You only do this once.

**On Linux**

```sh
tar xzf Lastlight-*-linux-*.tar.gz
cd Lastlight-*-linux-*/
./lastlight
```

Lastlight needs a desktop with OpenGL and a real graphics card. Without working sound it plays silently.

<sub>Tested on an Apple Silicon Mac, with the Intel version started through Rosetta, and on Debian in a virtual machine without a graphics card: the ARM version natively and the x86-64 version under emulation, each raced and closed with its season saved.</sub>

## Build it yourself

You need [Go](https://go.dev/dl) 1.27 or newer and `make`. On a Mac, `brew install go` and
`xcode-select --install` provide them.

```sh
git clone https://github.com/vanvonvan/lastlight.git
cd lastlight

make run                              # play without installing
make install                          # put Lastlight.app in /Applications (macOS)
make install APPDIR=~/Applications    # or somewhere else
```

To update, run `git pull` and `make install` again. Your settings and records are kept.

## How to play

Every bend throws you outward, harder the faster you go, and there is no rail: steer into it, and brake for
the sharpest. Stay on the road, stay out of last place, and be the last ship left. The line at the top shows the
pack, with the hole at its left end waiting for whoever is last.

| Key | |
|---|---|
| A D or ← → | Steer |
| W or ↑ (hold) | Boost, while there is flux |
| S or ↓ (hold) | Brake, and turn harder |
| Space or J | Fire the lance |
| Shift or K | Slip time |
| Esc or P | Pause |
| M | Mute |
| F11, Alt Enter or Ctrl ⌘ F | Full screen |
| 1, 2, 3 | Choose a part between races |

Driving and lance keys can be changed, two each, under **Settings → Controls**. Your choices are
saved, and the help and the screen show your keys. **Shake and flash** can be turned off in Settings too.

A season asks for 4th, 3rd, 3rd, 2nd and then 1st place. Places score 100, 60, 40, 25, 15, 10, 5 and 0
points, each lance that lands scores 2, and winning the season adds 200 and 100 for each life left.

## Uninstall

On a Mac, drag Lastlight from Applications to the Trash, or run `make uninstall`. On Linux, delete the folder.

Your settings and records stay in `~/Library/Application Support/Lastlight` on a Mac and
`~/.config/Lastlight` on Linux. Delete that folder to forget them.

## How it works

**The light** (`internal/lens`) is worked out ahead. For the camera's distance from the hole, a
table holds the path of light at every angle of view, from the equation for light round a black hole
that isn't spinning. Building one takes about 0.6 ms. The sky shader looks up where each pixel's
light crossed the disk or escaped to the stars, with no stepping along rays. The same table read
backwards says where to draw any point of the road and ships, and gives each ship its second image
round the other side of the hole.

**The race** (`internal/race`) runs without a window in fixed steps. Roads are closed curves round the
hole. Gravity is resolved along and across the road, so dives speed you up and bends pull you off.
Rivals drive by the same rules as you. Their pace rises through the season.

**The picture** (`internal/render`) is made with Kage shaders: sky, disk, road, ships and bloom. A
3440 × 1440 frame takes about 7 ms on an Apple Silicon Mac.

**The sound** (`internal/sound`) is a small synthesiser that follows the race: speed, danger and how
near the hole is.

The bent light follows the physics. Speeds, the size of the ships and how gravity feels are chosen to be fun.
Lastlight doesn't use the network. Its settings and records are one JSON file.

## Development

```sh
make test         # light paths, race rules, rivals, season, saving, sound and every menu
make e2e          # start the finished game, play it with real keys, look at it and listen to it
make check        # formatting, vet, and the tests with the race detector
make dist         # make the downloads for a release (on macOS)
make screenshot   # take the README's pictures again
make art          # paint the icon, banner and social preview
```

`go run ./tools/shot -perf race-4-11` times a frame. `LASTLIGHT_BALANCE=0.6 go test -run Balance -v ./internal/race`
plays many races with a bot to check the difficulty. The tests never touch your records. Set
`LASTLIGHT_DATA` to a folder to make the game keep its files there.

## Project layout

```
main.go              starts the game
internal/lens        how light bends round the hole
internal/race        roads, ships, gravity, rivals, parts and the season
internal/render      the shaders, models and cameras
internal/sound       the synthesiser
internal/speaker     sends the sound to the speakers, and stays quiet without them
internal/store       settings, records, ghosts and the saved season
internal/ui          the screens, menus, controls, and the icon and banner
internal/vec         3D vectors
tools/               screenshots and art, end-to-end test
packaging/           scripts that make the Mac app and the downloads
assets/              README art and the app icon
```

## License

GPL-2.0-or-later. See [LICENSE](LICENSE). The font, Saira, is under the SIL Open Font License,
included in `internal/ui/fonts`.
