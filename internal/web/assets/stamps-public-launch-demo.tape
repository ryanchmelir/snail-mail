Output internal/web/assets/stamps-public-launch-demo.gif
Output internal/web/assets/stamps-public-launch-demo.mp4
Output internal/web/assets/stamps-public-launch-demo.webm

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
Set Theme "Builtin Dark"

Hide
Type "function ssh() { if [ x$1 = xstamps.sh ]; then STAMPS_DEMO_DELAY=0.52 STAMPS_DEMO_SHORT_DELAY=0.24 STAMPS_DEMO_TYPE_DELAY=0.016 bash internal/web/assets/stamps-public-launch-demo.sh; else command ssh $@; fi; }"
Enter
Type "clear"
Enter
Show

Type@0ms "ssh stamps.sh"
Sleep 650ms
Enter
Sleep 11s
