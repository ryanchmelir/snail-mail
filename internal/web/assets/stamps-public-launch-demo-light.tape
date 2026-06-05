Output internal/web/assets/stamps-public-launch-demo-light.gif
Output internal/web/assets/stamps-public-launch-demo-light.mp4
Output internal/web/assets/stamps-public-launch-demo-light.webm

Require bash
Require ffmpeg

Set Shell "bash"
Set FontFamily "Menlo"
Set FontSize 30
Set Width 1200
Set Height 900
Set Padding 36
Set BorderRadius 0
Set Framerate 24
Set TypingSpeed 38ms
Set Theme { "name": "stamps.sh paper", "black": "#171717", "red": "#e5483e", "green": "#237a40", "yellow": "#8a6d00", "blue": "#365e9d", "magenta": "#8a4ea3", "cyan": "#2c6d73", "white": "#171717", "brightBlack": "#555f5a", "brightRed": "#e5483e", "brightGreen": "#237a40", "brightYellow": "#8a6d00", "brightBlue": "#365e9d", "brightMagenta": "#8a4ea3", "brightCyan": "#2c6d73", "brightWhite": "#171717", "background": "#ffffff", "foreground": "#171717", "selection": "#f2f2f2", "cursor": "#e5483e" }

Hide
Type "function ssh() { if [ x$1 = xstamps.sh ]; then STAMPS_DEMO_MODE=light STAMPS_DEMO_DELAY=0.52 STAMPS_DEMO_SHORT_DELAY=0.24 STAMPS_DEMO_TYPE_DELAY=0.016 bash internal/web/assets/stamps-public-launch-demo.sh; else command ssh $@; fi; }"
Enter
Type "clear"
Enter
Show

Type@0ms "ssh stamps.sh"
Sleep 650ms
Enter
Sleep 11s
