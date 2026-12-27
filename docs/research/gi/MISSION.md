# Kaiju real-time global illumination

Build fully dynamic indirect lighting for mobile and desktop games. Light
should bounce differently when the sun moves, a lamp switches off, a door
closes, a material changes color or a wall disappears. No lighting bake or
offline scene preprocessing is required.

Start from the published Unity 6.7 Surface Cache GI method. Use original
Kaiju code and shaders. Reproduce Low, Medium, High and Ultra before
dedicated optimization. The Surface Duo 2 anchors the low end. Desktop
players should get AAA lighting and options that go beyond Ultra during
gameplay.

The long-term goal is to outperform Unity and Unreal at comparable quality.
Only report an advantage supported by matched measurements. See the
[approved roadmap](ROADMAP.md), [targets and checks](ACCEPTANCE.md) and
[current status](CURRENT.md).
