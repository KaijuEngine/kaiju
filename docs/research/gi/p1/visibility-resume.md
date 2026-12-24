# Gallery cold visibility replay from dd381ee5d

The [indexed opening scan](../../../../src/rendering/gi/incident/opening.go) reduced the mean CPU cost of a new open pose by 9.97 ms on this desktop. **101.44 ms still stalls a frame.** This is a constructor comparison. It excludes input preparation, lighting, Vulkan and display. The previous [door timing](door-verification.md) includes those costs on a different PC.

## Mechanism and scope

Each guided opening query used to filter every face in each of two sweeps. The parallel guided builder now collects the first triangle of each axis-aligned rectangular pair once, grouped by plane orientation and retaining face order. Each sweep visits only the parallel candidates. The original depth and strip tests, proposal weights, first-hit traversal, donor guards and propagation are unchanged. The index is shared read-only while building and discarded afterwards. Each of at most 512 faces contributes at most one two-byte ID, plus slice headers, spare capacity and allocator overhead. The serial builder retains the exhaustive scan.

## CPU comparison

Windows amd64, AMD Ryzen 9 7900X, Go 1.27.0, GOMAXPROCS=4. The [cold benchmark](../../../../tools/gi-production/verify/truth/cold_test.go) built 276 faces, 6,228 sites, 168 directions, 35 cm donor cells and 16 orders. Each row is the mean of four fresh builds per pose. The control used dd381ee5d with the same parallel builder. Concurrent desktop cooking may have affected scheduling. No other timing job was scheduled. All four indexed block means fell below all four control block means in both poses.

| Block | Scan | Sealed ms | Open ms | Sealed allocated B/op | Open allocated B/op |
| --- | --- | ---: | ---: | ---: | ---: |
| 1 | Exhaustive | 107.711825 | 109.944500 | 11709978 | 12221422 |
| 2 | Indexed | 97.809025 | 102.109700 | 11711654 | 12221340 |
| 3 | Indexed | 98.859600 | 101.599675 | 11713124 | 12220548 |
| 4 | Exhaustive | 110.004425 | 113.624450 | 11711652 | 12220244 |
| 5 | Indexed | 97.877025 | 101.557875 | 11688224 | 12220028 |
| 6 | Exhaustive | 106.205275 | 112.636275 | 11710454 | 12219784 |
| 7 | Exhaustive | 106.680575 | 109.471025 | 11710814 | 12219856 |
| 8 | Indexed | 97.712250 | 100.509075 | 11712832 | 12220208 |

Sealed mean fell from 107.651 to 98.064 ms. Open mean fell from 111.419 to 101.444 ms. Retained CPU bytes matched at 8,461,892 sealed and 8,960,580 open. Cumulative allocations do not establish peak memory. Keep the index for this constrained builder unless a matching scene changes output or loses the cost benefit. The measured savings leave the first-visit problem open. The full-field sampling schedule still reruns up to 1,046,304 directions on a new pose.

## Reproduction and checks

Follow the [cold input instructions](cold.md#verification) with a new file. Compile the benchmark separately on dd381ee5d and the indexed tree using `go test -c -o PATH $files` from src. The measured control used a Go overlay of the unedited incident package. Run the binaries in table order with `'-test.run=^$' '-test.bench=^BenchmarkGalleryColdConstruction$' '-test.benchtime=4x' '-test.cpu=4' '-test.benchmem'`. The local folder is `.cache/gi-vis-src`. The following are SHA-256 digests.

| File | Digest |
| --- | --- |
| gallery.json | `a1cf6b17e918519931f2003f84b0ea827174c620852646c038361b11c4730c8f` |
| control.exe | `582b6cd375da9969f741e6a8018d8524f091f863f9f4e7721b90bc5b23296765` |
| candidate.exe | `b8a68340d65fdafc22a5f8929a75497b26ac5a07ba6bb5d8d08627ceac5e38ec` |

The incident suite and TestGalleryColdConstruction passed. The latter verified the sealed input hashes, then compared exhaustive serial and indexed parallel construction for sealed and open poses. It matched all donor records (10,048 sealed and 10,616 open), links, propagation metadata, surfaces, seams, padding and 199,296 RGB vectors across 15 lamp poses and blackout. The [new regression](../../../../src/rendering/gi/incident/propagation_test.go) covers both sweeps, all three axes, rejected strips, negative extents and index 510. These checks were performed by the implementer. Independent replay, game frame costs and Duo 2 results are separate checks.
