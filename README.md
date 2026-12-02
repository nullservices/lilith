<div align="center">

<img src="docs/lilith-crest.png" alt="Lilith" width="120">

# Lilith

**An open-source automation bot and control panel for Diablo II: Resurrected**

[![Platform](https://img.shields.io/badge/platform-Windows%2010%20%7C%2011-0b6aa2)](#requirements)
[![Go](https://img.shields.io/badge/Go-1.26%2B-00add8?logo=go&logoColor=white)](#building-from-source)
[![License](https://img.shields.io/badge/license-MIT-c9a227)](LICENSE)
[![Game](https://img.shields.io/badge/D2R-3.4%20%C2%B7%20Reign%20of%20the%20Warlock-8b1e2b)](#requirements)

[Features](#features) ·
[Screenshots](#screenshots) ·
[Getting started](#getting-started) ·
[Configuration](#configuration) ·
[Building](#building-from-source) ·
[Roadmap](#roadmap) ·
[FAQ](#faq)

<br>

<img src="docs/screenshots/lilith-dashboard.png" alt="Lilith dashboard" width="880">

</div>

---

Lilith attaches to a Diablo II: Resurrected game you already have open and plays it for you:
leveling from Act 1 through Hell, farming bosses and areas, picking up and stashing loot,
managing potions, the mercenary and your gear — all driven from a fast, dark control panel in
your browser. It runs in the background, so you can keep using your PC while it plays.

Lilith targets the **retail** game: Diablo II: Resurrected 3.4 with the *Reign of the Warlock*
expansion, launched from Battle.net.

> [!WARNING]
> Using a bot on Battle.net breaks Blizzard's Terms of Service and **can get your account banned**.
> Lilith is provided for educational purposes, as is, with no warranty. Use it at your own risk —
> ideally on accounts you can afford to lose.

## Features

**Gameplay**
- **Leveling** from a fresh character to Hell, including quests, act transitions, skill and stat
  allocation, and gear upgrades — with per-class leveling builds.
- **70+ routes**: Countess, Andariel, Summoner, Mephisto, Chaos Sanctuary, Baal, Pindleskin,
  Nihlathak, Cows, Ancient Tunnels, Pits, terror zones, key runs, Ubers and more.
- **Class builds** for every class, including both Warlock builds (Abyss and Mirrored Blades).
- **Companion modes**: leader, follower, close follower, and **auto-follow** — join a public or
  hosted Baal/Chaos game and it reads the game name from memory, takes any player's portal,
  clears, then rolls into the host's next numbered game.
- **Survival**: potion and rejuvenation handling, chicken thresholds, mercenary care,
  town trips when supplies run low.

**Items**
- **NIP pickit** rules with a visual editor and a plain-language
  *"What gets picked up"* overview that shows which valuables your rules cover.
- **Stashing** across the personal stash, all shared pages and the gems / materials / runes tabs.
- **Cube recipes, runeword crafting** and a runeword planner across all characters.
- **Drop history** of every item's journey — picked up, identified, kept, stashed or sold.

**Control panel**
- A **dark, icon-rail control panel** with a persistent cockpit strip — character, status and the
  run controls stay in reach on every page.
- Dashboard with live health, mana, resistances, current run, session statistics and a
  low-bandwidth game-window preview.
- Run history with per-route statistics, logs, an event journal and crash records.
- **Preflight checks** for game settings and window size, with one-click fixes.
- **AI assistant** (optional) — OpenAI-compatible APIs, Gemini, OpenRouter, Ollama or local CLI
  agents. It answers questions about your characters and drops and proposes setting changes,
  which are only applied after you confirm them.
- Discord and Telegram notifications, scheduler, auto-start.

## Screenshots

| Character settings | Pickit — *what gets picked up* |
| :---: | :---: |
| ![Character settings](docs/screenshots/lilith-character-settings.png) | ![Pickit overview](docs/screenshots/lilith-pickit.png) |
| **Leveling sequence editor** | **Runeword maker & planner** |
| ![Leveling sequence editor](docs/screenshots/lilith-sequence.png) | ![Runeword maker](docs/screenshots/lilith-runewords.png) |
| **Drop history** | |
| ![Drop history](docs/screenshots/lilith-drop-history.png) | |

> The dashboard is shown at the top of this page.

## Requirements

| | |
| --- | --- |
| **OS** | Windows 10 or 11 (64-bit) with the Microsoft Edge WebView2 runtime |
| **Game** | Retail Diablo II: Resurrected 3.4 (Reign of the Warlock), windowed, English client |
| **Map data** | **Required:** classic Diablo II: Lord of Destruction **1.13c** game files — see below |
| **Rights** | Run Lilith as administrator (it needs to read the game process) |

Recommended game settings — windowed **1280×720**, 100% resolution scale, VSync off.
Lilith's preflight check flags anything different and can apply these for you.

### Diablo II: Lord of Destruction 1.13c (required)

Lilith finds its way around by pathfinding over map data, and that data is generated from the
**classic** Diablo II: Lord of Destruction game files by `tools\lilith-map.exe`. **Without them the bot
cannot navigate.** You need your own copy of classic Diablo II + Lord of Destruction:

- It must be patch **1.13c**. The current classic download from Blizzard is 1.14d, which merged the
  game DLLs the map generator loads — 1.14 files do not work.
- The folder must contain `Game.exe` (1.13c), the game DLLs (`D2Common.dll`, `Fog.dll`, ...) and the
  MPQ archives (`d2data.mpq`, `d2exp.mpq`, ...).
- Point Lilith at it with **Settings → General → D2LoDPath** (default
  `C:\Program Files (x86)\Diablo II`), or let the setup wizard's *Find my install* do it.
- The map generator expects the registry key the classic installer creates. If you copied the files
  instead of installing them, add it once in a command prompt (use your folder):

  ```bat
  reg add "HKCU\Software\Blizzard Entertainment\Diablo II" /v InstallPath /t REG_SZ /d "C:\Program Files (x86)\Diablo II\" /f
  ```

## Getting started

1. **Set up Diablo II: LoD 1.13c** as described [above](#diablo-ii-lord-of-destruction-113c-required)
   and note its folder.
2. **Get Lilith** — download the latest release, or [build it from source](#building-from-source).
3. **Start Lilith as administrator.** The installation wizard opens on first start:
   - *Find my install* locates your LoD 1.13c folder for the map generator.
   - Choose the **AI path** (describe your character, the assistant proposes settings) or the
     **manual path** (set everything up yourself).
4. **Open the game and load your character**, then use **Game Windows → Add** in the panel to
   create a profile from the running game window.
5. **Review the character's settings** — build, routes, pickit and the inventory slots you
   want left untouched — and press **Start**.

> [!TIP]
> Bind *Tome of Town Portal* to a skill hotkey in the game's controls. Lilith casts town portals
> faster and more reliably with a hotkey than from the inventory.

## Configuration

Everything is editable from the panel; the files live next to `lilith.exe`:

| Path | Contents |
| --- | --- |
| `config/lilith.yaml` | Global settings: game paths, notifications, scheduler, debug |
| `config/<character>/config.yaml` | Per-character build, routes, health, inventory, companion |
| `config/<character>/pickit/*.nip` | Item pickup rules (NIP syntax) |
| `config/template/` | Defaults copied into new characters |
| `logs/`, `history/` | Logs, drop log, run history database |

**Attach-only mode** is the default: Lilith never starts or closes the game client — it attaches to
the window you have open. Enable *Launch game* in the general settings if you want Lilith to
manage the client itself.

## Building from source

Prerequisites: [Go 1.26+](https://go.dev/dl/) and Git, on Windows.

```powershell
git clone https://github.com/nullservices/lilith.git
cd lilith
.\build-lilith.bat
```

The build lands in `build\` with `lilith.exe`, the default configuration and the tools.
Rebuilding keeps your `config`, `logs` and `history` folders.

<details>
<summary><b>Project layout</b></summary>

| Path | |
| --- | --- |
| `cmd/lilith` | Application entry point |
| `internal/bot` | Supervisors, run loop, health and crash handling |
| `internal/run` | Routes and the leveling sequence |
| `internal/character` | Class builds and combat logic |
| `internal/action`, `internal/pather` | Movement, town routines, stash, pickit, path finding |
| `internal/server` | Control panel (HTTP API, templates, assets) |
| `internal/server/ai` | AI assistant providers and tools |
| `third_party/d2go` | Game memory reader (vendored d2go with Lilith's changes) |
| `tools/` | Map generator and helper tools |

</details>

## Roadmap

- [x] Retail Diablo II: Resurrected 3.4 — Reign of the Warlock
- [ ] Memory-based live map as a fallback when the LoD 1.13c data files are missing
- [ ] **D2R Reimagined** (modded game) support — planned once retail is stable

## FAQ

<details>
<summary><b>The character stands still or the bot stops on town trips</b></summary>

Make sure *Tome of Town Portal* has a skill hotkey in the game and that the game runs windowed.
If a portal does not open after several attempts, Lilith ends the game cleanly and logs
`Town portal did not open`; include that log when reporting the issue.
</details>

<details>
<summary><b>The map is wrong or the bot walks into walls</b></summary>

Check that the LoD 1.13c folder in the general settings contains `d2data.mpq`
(the wizard's *Find my install* button sets it for you).
</details>

<details>
<summary><b>Can I use my PC while Lilith plays?</b></summary>

Yes. Input is sent to the game window in the background; your mouse and keyboard stay yours.
</details>

<details>
<summary><b>How do I report a problem?</b></summary>

Use **Tools → Report a problem**. It saves your description and the character's recent log as a zip
in `reports/` — attach it to a GitHub issue. Nothing is uploaded automatically.
</details>

## License

Lilith is released under the [MIT License](LICENSE). Third-party components are listed in
[NOTICE.md](NOTICE.md).

Diablo II and Diablo II: Resurrected are trademarks of Blizzard Entertainment, Inc.
This project is not affiliated with or endorsed by Blizzard Entertainment.
