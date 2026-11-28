# Draft: Longshot issue

Title: Build stops with a zootr-nx seed: frame.stepDivide and frame.stepProbe "do not fit the lift"

## What happens

A build with a zootr-nx seed mod in the profile stops in the lift:

```
error: The builder stopped on an error: the hook sites: hooks: 2 site(s) do not fit the lift:
  frame.stepDivide: f_80706be0+0xe4 is not an instruction of the function
  frame.stepProbe: f_80706be0+0xe4 is not an instruction of the function
```

Seen on main (v3.2.0-60-ga8f6b4da2) and nightly-895-22d0d200, Linux, with zootr-nx v0.16.3 and v0.17.0 seeds. v3.2.0
builds the same seeds: its Python patcher skips the frame-time patch with a warning ("the frame's time was found at 1 of
2 step divides, none patched").

## Why

The seed's `zootr.pchtxt` replaces the first instruction of `f_80706be0` with a branch to its own code in the padding,
which branches back later. The lift then sees `f_80706be0` as that one branch, so `+0xe4` is not an instruction of the
function, and `place.rs` refuses the two sites. The pchtxt offset is `0x6e6be0`, which is image offset `0x706be0`
(pchtxt offsets map to the image at +0x20000).

## Proposed fix

Both sites only matter for a frame rate cap above 60, and `host/nn_vi.c` already handles their absence
(`hos_step_probe` unset: the game keeps its own step). So:

1. `game/sites/sites.toml`: `require = false` on `frame.stepDivide` and `frame.stepProbe`.
2. `builder/crates/sites/src/place.rs`: when a site with `require = false` is not an instruction of its function, log
   `hooks: <site> left out: ...` and skip it, instead of adding it to the sites that do not fit.

With both changes, the build applies the seed and the game plays (tested on Linux, RTX 4080, NVIDIA 620.73.04: the
Archipelago client connects and sends checks). The `sites` crate's tests pass.

A patch with both changes is on the branch `local/zootr-trampolined-sites` of the reporter's checkout.

## Data-only workaround

Marking the two sites `require = false` and deleting their two entries from
`game/sites/e0f3ccfaf50065ae4ea01eb5aeb13b1a45da3348/locations.toml` also works with an unchanged builder, through
`--root`: the table leaves out a site that is not located when it is not required. Tested with nightly-895-22d0d200's
Linux builder and its unpacked sources (`longshot-builder sources`): the build applies the seed's patch and places 167
hook sites.
