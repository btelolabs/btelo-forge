<p align="center"><img src="docs/logo.png" alt="Btelo Forge" width="128"></p>

<h1 align="center">Btelo Forge</h1>

<p align="center"><strong>All your everyday apps. In one small app.</strong><br>
Write documents, build spreadsheets, draw and edit video in one native window.<br>
Free, open source and ready for offline work.</p>

<p align="center">The Windows x64 ZIP is about 18 MB for v0.6.0. FFmpeg and AI models download separately.</p>

<p align="center">
  <a href="https://github.com/btelolabs/btelo-forge/releases/latest"><b>Download</b></a> ·
  <b>English</b> · <a href="README.zh-CN.md">中文</a>
</p>

**Btelo Forge in 60 seconds**

https://github.com/user-attachments/assets/183d642f-cf64-4e29-873d-8c8dd1ffc354

> [!NOTE]
> **Windows is the primary platform.** The experimental macOS build does not yet support screen recording,
> live streaming, camera overlays, screenshots, drawing on screen or on-screen translation.

## Explore the tools

| What you want to do | Where to start |
| --- | --- |
| Organize a project | [Files](#files) · [Mind maps and flowcharts](#mind-maps-and-flowcharts) |
| Create artwork | [Bitmap and vector drawing](#painting-and-drawing) · [3D modeling and animation](#3d-modeling-and-animation) |
| Make a video | [Record](#screen-recording-windows) · [Edit](#video-editing) · [Stream](#live-streaming-windows) |
| Get everyday work done | [Documents, spreadsheets, slides and PDFs](#office-documents) · [Mail and translation](#mail-and-translation) · [Keyboard shortcuts](#keyboard-and-shortcuts) |
| Work with AI | [Local models](#local-models) · [Control the app over MCP](#ai-control-over-mcp) |

## Edit once, update everywhere

Design a festival logo on the canvas and add it as a smart object to your planning board and video trailer.
Change the colors on the canvas and both copies update. You can skip exporting a new image and replacing it in each project.

<p align="center"><img src="docs/demos/linked.webp" alt="A poster canvas shown on a mind map: a badge drawn on the canvas appears on the map at once"></p>

For the WebP demos below, an AI operated Btelo Forge over MCP. Forge recorded, edited and exported the clips.

## Video editing

<p align="center"><img src="docs/demos/video.webp" alt="Two clips joined, one cut and sped up, music, a caption and a logo added on the timeline"></p>

- A video opened to watch, from Explorer, the file manager or a path pasted in its bar, plays in a player at the file's
  own frame rate (4K at 60 pictures a second), with speed, volume, a full window and the place it was left; its Edit
  button opens it in the editor at the picture being watched.
- Tabs for separate edits, along the top or down the left side: drag them into any order, and right-click to pin one, which then opens again with the app holding what it held. Drop more videos to extend the main track or stack them on upper tracks.
- A multi-track timeline for video, overlays (text, images and drawings) and music; upper tracks cover lower ones.
- Split, trim and per-clip speed from 0.25× to 4×, with the sound's pitch kept.
- Volume per clip and per track, opacity for clips and overlays; box-select or Ctrl-click several items and change
  them together.
- Export presets from *High quality* to *Extreme compression*, or *Fit a size*, which aims for a file of a chosen
  size with two-pass encoding. Every setting is open: resolution, frame rate, H.264 / H.265 / AV1, quality, encoder
  speed and audio bitrate, with NVIDIA hardware encoding where there is one.
- Music from one search across Kevin MacLeod, Openverse, ccMixter, the Internet Archive and Freesound effects —
  only licences that allow commercial use, with the credits they ask for written next to each export.
- Subtitles from speech recognised on your own machine with whisper.cpp: six models, CPU or CUDA, on a track of
  their own, ready to edit.
- Voice-overs from text, or read straight from the subtitles, on your own graphics card (Vulkan): six voices or one
  you describe. By default Qwen3-TTS (Q8_0 or BF16, free for commercial use) runs on audio.cpp; Breeze TTS 2 (six
  sizes from Q4_K to F16, research and non-commercial use only) runs on Breeze-TTS-2.cpp. The model stays loaded for
  the next line and is unloaded after three idle minutes.
- Preview and export share one filter graph, so the export is what you saw.

<table>
  <tr>
    <td><img src="docs/screenshots/en-select.jpg" alt="Several items selected and edited together"></td>
    <td><img src="docs/screenshots/en-export.jpg" alt="Export presets"></td>
  </tr>
</table>

Use a private link on your local network to watch or download exports on your phone and send clips back to your computer.

## Painting and drawing

<p align="center"><img src="docs/demos/paint.webp" alt="A poster built up: a gradient, a glowing sun, vector hills, ink strokes, a star, styled text and a hue/saturation adjustment layer"></p>

**Pixels, as in Photoshop**
- Brushes and an eraser with hardness, flow, smoothing, tip shape and shape dynamics (size and angle jitter,
  scatter, a tip that turns with the stroke); twelve brush presets from pencil, charcoal and ink to bristle brushes,
  sponge and spatter, and tips made from your own pictures; the clone stamp; the spot healing brush, healing brush, patch tool and content-aware fill, which take out blemishes, passers-by and clutter without a seam; dodge, burn, sponge, blur, sharpen and
  smudge; liquify (forward, pucker, bloat).
- Marquee, lasso and magic wand selections, and Select Subject and Remove Background by a local model (Windows, about 250 MB the first time, nothing uploaded), to feather, expand, contract, smooth or turn into a border; paint bucket and gradients.
- Layers and groups with masks, 26 blend modes and locked transparency; adjustment layers that change what is under
  them without touching its pixels; layer styles — drop and inner shadow, outer and inner glow, stroke, colour
  overlay — that follow every change to the layer.
- Levels, curves, exposure, vibrance, hue/saturation, color balance, photo filter, gradient map, selective color and shadows/highlights, a Develop panel for a whole photograph, and filters (the slow ones run on a graphics card when there is one) (Gaussian blur, unsharp mask, noise, mosaic), all with live
  previews; Free Transform with skew, distort, perspective and warp; a History panel.

**Vectors, as in Affinity Designer**
- Shapes (rectangle, ellipse, polygon, star, line), the pen, and a pencil that turns a freehand line into a few
  smooth curves.
- A node tool that chooses whole shapes and, after a double-click, their nodes and handles; Ctrl+T transforms just
  the chosen nodes or shapes; snapping to nodes, edges and centres.
- Combine shapes as in Photoshop — unite, subtract front, intersect, exclude — from the tools' bars with several
  vector layers chosen: the result stays true vector, every shape still editable, and combining is instant however
  large the layers are; Merge shape components bakes them into one outline.
- Fill and stroke settings — width, alignment, caps, joins, dashes. Vectors stay sharp at any zoom and in export.

**The canvas**
- Infinite: start drawing without choosing a size. Add artboards for fixed-size pictures, each exported on its own.
- Slices: K marks the chosen layers, groups and artboards, adding .png to their names, and File › Export slices
  writes each as a PNG beside the canvas file. Names follow the Krita named-assets rules — `assets/fish.png` into a
  folder, `fish_300x200.png` at a fixed size, a `200x300/assets` group handing its folder and size to what is in it —
  and the ⓘ by each slice says what it will export and why.
- Open a screenshot as a canvas, or draw over a video as an overlay that follows every save of its canvas.
- A canvas file keeps everything — layers, vectors, text, masks, effects, adjustment layers and artboards.
- Photoshop's PSD files open and export (RGB or grey, 8 or 16 bits) with their layers, groups, blend modes, opacity and masks. Adjustment layers and effects do not cross yet, and you are told what was left out.

<table>
  <tr>
    <td><img src="docs/screenshots/en-canvas.jpg" alt="A poster on an artboard: pixel, vector, text and adjustment layers, with the node tool on a curve"></td>
    <td><img src="docs/screenshots/en-style.jpg" alt="The Layer Style dialog"></td>
  </tr>
</table>

## 3D modeling and animation

- Open and save GLB, glTF and FBX files. Edit vertices, edges and faces with extrude, inset, bevel, loop cut, bridge, mirror and subdivision.
- Mark seams, unwrap UVs and paint textures directly on the model or in the layered canvas editor.
- Bind a skeleton, paint weights and animate poses with keyframes and inverse kinematics.
- Preview the model under five preset skies or your own HDR environment. Render bounced light with GPU path tracing through WebGPU.

## Office documents

- Word, Excel, PowerPoint and PDF in tabs, written in pure Go with nothing else to install. Files stay .docx, .xlsx and
  .pptx: what the app does not understand, such as comments, comes back out unchanged. Charts in all three are drawn,
  on the screen and as vectors on paper, and a chart in a workbook follows its cells; CSV and TSV files open as sheets and
  are saved back in their own encoding and separator.
- Documents: real pages with styles, lists, tables, pictures, headers and footers, find and replace.
- Spreadsheets: formulas with incremental recalculation, number formats, merged cells, frozen panes, sorting and
  filters, and files of millions of cells.
- Presentations: slides drawn from their masters and layouts, shapes, pictures, tables, speaker notes and a slideshow.
- PDFs: reading, searching, annotations other readers show, filling in forms, adding text and pictures, and turning,
  reordering, joining or removing pages.
- Documents save themselves a moment after each change, and the file as it was opened is kept in a backups folder.
  The old binary .doc, .xls and .ppt formats are not read.
- Printing: Ctrl+P prints Word, Excel, PowerPoint and PDF files, canvases and mind maps, with a preview that is the page
  itself, and any of them but a PDF saves as a vector PDF with searchable text. Shapes and words stay vector on paper;
  only what a printer cannot do, such as blend modes, goes as pixels. On macOS the PDF opens in the system's viewer,
  which prints it.

## Mind maps and flowcharts

<p align="center"><img src="docs/demos/mind.webp" alt="A mind map grown branch by branch, with a budget table whose total follows its cells and a linked poster canvas"></p>

- Mind maps and flowcharts on one infinite board, as XMind and Whimsical together: a tree's topic can have connectors,
  and a flowchart's box can grow a tree. Trees lay out as mind maps, logic charts, org charts or outlines.
- Everything on the board is a node: topics and flowchart shapes, free text, tables with formulas (=SUM(B2:B9)),
  pictures and animated GIFs, videos that play where they are, smart objects from your canvases, which follow every
  change you draw, and other mind maps shown inside — a map that ends up inside itself shows a warning instead.
- Nothing sits over the board: right-click it to add a topic, shape, text, table, picture or video there; the zoom bar
  at the bottom right also holds the themes and the map's other commands.
- Keys as in XMind: Tab adds a child, Enter a sibling, typing replaces a topic's words, arrows move between topics.
  Drag a topic onto another to move it there, or out onto the board to free it; drag from the dots at a box's sides
  to draw a connector, or onto empty board for a new connected box.
- Built for hundreds of thousands of nodes: the board is drawn from tiles on every core, only what is in view, with
  an overview of the whole board. Files are small: pictures and videos are referred to, never copied.
- Connectors find their own way round the nodes between their ends; drag a connector's middle to shape its route.
- Turn a branch into a task list: tick its topics off, and every level shows how much of what is under it is done.
- Six themes, from MindNode's dark look to white, pastel bubbles, ocean blue, sepia and neon, a click apart.
- Mind maps show in the asset manager with a picture of the whole map.

## Files

<p align="center"><img src="docs/demos/assets.webp" alt="Pictures, videos, canvases and mind maps as a grid: moved through with the arrows, previewed with their tags, searched by tag, shown as a list"></p>

- Folder lists side by side, driven as gdu and vim are: hjkl or the arrows move, e opens another list beside. Each
  list shows its folder as rows, or as a grid of pictures filtered by kind, category or tag.
- i analyses what takes the space, as gdu does: the list is sorted by size with a bar for each item, and a pie of
  the folder floats on a card in its bottom right corner, sliding to the top while it would hide the row in use.
  Move down the list with the keys or the mouse and the pie turns the item under the cursor to twelve o'clock, on a
  spring; the arc under the pointer is outlined, and a click on a wedge goes to its item. The folders' sizes grow
  and the list sorts itself as the analysis reads them. Analyses are kept between runs: one from an earlier run is
  shown at once, saying how old it is, while it is read again in the background.
- Copies, moves and deletions run in the background with their progress shown; deleted items go to the Recycle Bin,
  and u brings them back.

<p align="center"><img src="docs/screenshots/en-files-analyse.gif" alt="A folder analysed: the pie on its card turns to the item under the cursor"></p>

## Screen recording (Windows)

<p align="center"><img src="docs/demos/record.webp" alt="The recording dialog: 60 frames a second and a region picked, a canvas drawn on while it records, a pause, then the recording opened in a tab to cut"></p>

- Records a screen with the computer's sound and a microphone, the way OBS Studio does: Desktop Duplication hands
  frames straight to the graphics card's encoder (NVIDIA NVENC, AMD AMF or Media Foundation), so recording a
  3440×1440 screen at 60 fps takes about 3% of one processor core.
- The whole screen or a region; pause and resume; hotkeys that work from any program (Ctrl+Shift+4 starts and
  stops). The editor's own window is recorded too, so its use can be shown; it can also keep itself out of the
  picture. The recording toolbar never appears in it.
- Recordings open in a tab, ready to cut.
- Screenshots of a dragged region of any screen, or all of one, onto the clipboard (Ctrl+Shift+3), into the pictures
  folder or saved with their path copied.
- Drawing on the screen (Ctrl+Shift+2), a tool of its own, while recording or not and ready for a screenshot: the
  whole canvas editor, with its menus, tools, colours, layers, dialogs and your keys, gathered on one tall panel that
  stays in front and out of recordings. The drawing is saved as a canvas.

## Live streaming (Windows)

<p align="center"><img src="docs/demos/live.webp" alt="Destinations added — YouTube and Bilibili kept off, two servers on — then live on both, the stream showing the screen being recorded"></p>

- Streams to several platforms at once — YouTube, Twitch, Bilibili, Douyin, Kuaishou, WeChat Channels, Huya, Douyu,
  or any RTMP, RTMPS or SRT server. The picture is encoded once on the graphics card, so each extra platform costs
  only upload.
- Streaming and recording are separate, as in OBS: the stream shows the screen while it is recorded and black between
  recordings, and stopping a recording, or recording another part of the screen, never interrupts it.
- Each platform connects, reconnects and falls behind on its own; one that drops never holds up the others, and can
  be added or taken off while live. Stream keys are kept encrypted for your Windows account.
- The platforms are a JSON configuration: add one in Settings → Extensions, or let an AI add it.
- Your camera can sit on the screen in a corner, as a circle or a rounded rectangle with a border, so recordings and
  streams of the screen have it. Drag it to move it, drag its corner or turn the wheel over it to resize it.

## AI control over MCP

Copy the MCP configuration from Settings into a client such as Codex, Claude or Cursor. Choose a server for video editing, drawing, mind maps, recording or Office documents, or connect to all tools at once.

Try this prompt with all tools connected.

> Create a festival mind map with branches for stage production, promotion and tickets. Then create a budget spreadsheet with quantity, unit cost and subtotal columns for each team. Use formulas to calculate the total.

- Music sites, speech models, streaming platforms and the ffmpeg download source are plain JSON that an AI (or you,
  in Settings) can change. Stream keys given to an AI are stored encrypted and never shown to it again.

<table>
  <tr>
    <td><img src="docs/screenshots/en-ai.jpg" alt="MCP settings for AI tools"></td>
    <td><img src="docs/screenshots/en-music.jpg" alt="Free music search"></td>
  </tr>
</table>

## Local models

- Open **Local models** to download a model and chat on your computer. Switch or unload models from the chat.
  Conversations stay on your computer.
- Browse models for text, images, speech and video. **Settings → AI models** shows download sizes, running models and resource usage.
- You can also connect an online provider with your own API key. When you choose an online model, the app sends requests to that provider.
- Edit the list of models, engines and services in **Settings → Extensions** or through the `ai_models` configuration over MCP.

## Mail and translation

- **Mail** brings multiple accounts into one inbox. Search, star, compose and reply. You can ask a local model to sort messages by priority. If you choose an online model for analysis, the provider receives the message content.
- **Account setup** uses IMAP and SMTP. Some providers require an app password. Outlook accounts are currently unsupported.
- **Translate on screen (Windows)** explains a word in context when you point at it on a web page, in a PDF, in an image or in a video. Listen to the pronunciation or revisit words in your lookup history.

## Keyboard and shortcuts

Open **Remap the keyboard** and enter one rule per line. Global rules start disabled. Turn them on to use them across applications.

| Rule | Effect |
| --- | --- |
| `CapsLock -> Esc` | Use Caps Lock as Escape |
| `Ctrl+Alt+T -> open "wt.exe"` | Launch Windows Terminal |
| `;mail => me@example.com` | Expand an abbreviation into an email address |

Customize general, editing, drawing and recording shortcuts separately in Settings. System remaps use the registry on Windows (restart to apply) and `hidutil` on macOS.

## Download

| System | File |
| --- | --- |
| Windows 10 / 11, x64 | [`btelo-forge-windows-amd64.zip`](https://github.com/btelolabs/btelo-forge/releases/latest/download/btelo-forge-windows-amd64.zip) |
| Windows on ARM | [`btelo-forge-windows-arm64.zip`](https://github.com/btelolabs/btelo-forge/releases/latest/download/btelo-forge-windows-arm64.zip) |
| macOS 11+, Apple silicon and Intel (experimental) | [`btelo-forge-macos.zip`](https://github.com/btelolabs/btelo-forge/releases/latest/download/btelo-forge-macos.zip) |

Forge downloads FFmpeg once for media work. To use an existing installation, open **Settings → Extensions → ffmpeg**. The macOS app is signed and notarised by Apple. On macOS, AI subtitles use `whisper-cli` from
Homebrew, and voice-overs the macOS download of [audio.cpp](https://github.com/0xShug0/audio.cpp/releases) (or, for
Breeze, a `breeze-server` built from [Breeze-TTS-2.cpp](https://github.com/HoppouAI/Breeze-TTS-2.cpp)) on the PATH.

The app keeps itself up to date: once a day, or from Settings → About, it asks GitHub for the newest release and
offers it. Agreed to, the release is downloaded, checked against the checksum GitHub publishes with it, put in place of
the installed copy, and the app restarts as the new version once recording, streaming, exporting and other work have
ended. On macOS this needs the app in a folder you can change, such as Applications.

Btelo Forge was called Btelo Video Cut; releases up to 0.1.3 carry that name (`btelo-cut-*.zip`). Its settings,
unfinished edits and downloads move over the first time Btelo Forge runs.

## Build

Requires Go 1.27. Windows needs nothing else; macOS needs the Xcode command-line tools.

```
go build ./cmd/btelo-forge
go test ./...
```

On Windows, `scripts\dev.ps1` builds the working tree and opens it; `-InstallShortcut` puts a desktop shortcut
that does the same, so a change can be tried with a double-click.

Pure Go on Windows (Win32, no cgo) and Cocoa on macOS. The interface is drawn in software, and ffmpeg does all
media work. [docs/canvas-engine.md](docs/canvas-engine.md) describes how the canvas works.

## Licence

[Apache License 2.0](LICENSE). Third-party components keep their own licences; see
[third-party notices](THIRD_PARTY_NOTICES.md).
