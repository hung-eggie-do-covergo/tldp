# Built with tl;dp

A badge for the README of something you built with tl;dp.

## The ready-made one

<img src="built-with-tldp.svg" alt="Built with tl;dp" height="66">

Paste this into your README:

```html
<a href="https://github.com/hung-eggie-do-covergo/tldp"><img src="https://raw.githubusercontent.com/hung-eggie-do-covergo/tldp/main/docs/badges/built-with-tldp.svg" alt="Built with tl;dp" height="66"></a>
```

## In your own colours

<img src="satchel.svg" alt="satchel.md, built with tl;dp" height="66"> <img src="pcaptr.svg" alt="PCaptr, built with tl;dp" height="66">

`tldp badge` writes one SVG file with your picture inside it, and prints the line for your README. These two were made with:

```bash
tldp badge satchel.md --icon icon.png --color '#a9652e' --material leather --out satchel.svg
tldp badge PCaptr --logo logo.png --color '#2a313d' --out pcaptr.svg
```

| | |
| --- | --- |
| `--icon FILE` | A square icon, shown left of the name |
| `--logo FILE` | A wide logo that already says the name, shown in its place |
| `--color #RRGGBB` | The colour of the badge. The text turns dark on a light one |
| `--material` | `glass` (the default) or `leather` |
| `--out FILE` | Where to write it. The default is `built-with-tldp.svg` |

Pictures can be PNG, JPEG or SVG. Without a name, you get the ready-made badge, in any colour.

To draw your own, start from the [logo](../logo.svg).
