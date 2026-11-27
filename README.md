# Dynamic Palette Cursor (`dms-dynamic-cursor`)

A cursor plugin for [Dux Modular Shell](https://github.com/duxlabs-dev/dux-shell) (DMS) that recolors your mouse cursor in real time to match your wallpaper's Material 3 palette. Whenever your wallpaper accent or light/dark mode changes, the cursor body and outline update automatically to follow `Theme.primary`.

<p align="center">
  <img src="docs/cursor-default.png" width="170" alt="Default cursor" />
  <img src="docs/cursor-pointer.png" width="170" alt="Pointer cursor" />
  <img src="docs/cursor-text.png" width="170" alt="Text cursor" />
</p>

<p align="center"><em>Cursor shapes from the template, recolored with different Material 3 palette accents.</em></p>

## Installation

1. Clone the repository into your DMS plugins directory and build the helper binary:

```bash
git clone https://github.com/Lcarv20/dms-dynamic-cursor.git ~/.config/dms/plugins/dms-dynamic-cursor
cd ~/.config/dms/plugins/dms-dynamic-cursor
make
```

2. Enable **Dynamic Palette Cursor** in DMS Settings → Plugins, and leave your DMS cursor theme set to **System Default** (selecting a different theme in DMS Settings will put the plugin on standby).

> Note: If `bin/cursor-recolor` hasn't been built yet when the plugin starts, the daemon will compile it automatically on first run as long as `go` is installed.

## Template

The cursor set embedded in the helper is a two-ink version of [material-bibata-cursor](https://github.com/SakibShahariar/material-bibata-cursor): every pixel is a neutral tone that the recolorer blends between the **body** colour (white in light mode, `#202124` in dark mode) and the **accent** colour (`Theme.primary`). The coloured details of the original set are mapped by meaning:

- the disc of a badge (the `not-allowed` cross, the copy `+`, the `?`, the link icon, ...) becomes the accent, and the glyph on it the body colour,
- the fill of the corner resize cursors becomes the body colour, like every other resize cursor,
- the busy wheel becomes an accent pie sweeping over a body-coloured disc.

The template has to stay colour-free, because the recolorer reads only the red channel of each pixel: a red disc and its white cross would both turn into the same colour. `go test` fails if it does not. To rebuild it from a coloured source theme:

```bash
# The colour build this repository used to ship:
git show ec65742:cmd/cursor-recolor/assets/template.tar.gz > /tmp/colour-theme.tar.gz
make template TEMPLATE_SOURCE=/tmp/colour-theme.tar.gz
make build
```

## Credits

The cursor set is based on [material-bibata-cursor](https://github.com/SakibShahariar/material-bibata-cursor) by [Sakib Shahariar](https://github.com/SakibShahariar).
