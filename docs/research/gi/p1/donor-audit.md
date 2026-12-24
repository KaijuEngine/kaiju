# Independent review of the glossy donor replay

**Reject ranking by diffuse contribution alone.** The [saved replay](../../../../tools/gi-production/verify/glossy/donors.txt) lost 72 of 104 positive reflector trials recovered by the [partition](partition-audit.md). Moving panel luminance fell from 57.6% of reference to zero. The proposed reduction in guide work failed all four quality checks for misses, moving energy, overall error and authored error.

I parsed the 42 case rows independently. The eight lines of `.cache/gi-donors-check.log` matched the full log's prefix. The archived 204-line file matched `.cache/gi-donors.log` byte for byte, SHA-256 `9514c092a68fb67ea120a1a260270a1627c22673bda7af357bf43f9557e716af`. Removing the donor additions reproduced all 152 lines of the [prior record](../../../../tools/gi-production/verify/glossy/partition.txt). I reviewed saved evidence without rerunning Go.

| Cases | Normalized absolute Y error, partition → donors | Donor misses |
|---|---:|---:|
| All 42 | 6.142% → 10.141% | 72/104 |
| Moving | 15.259% → 20.548% | 24/24 |
| Fixed | 5.096% → 8.470% | 40/72 |
| Earlier holdouts | 6.887% → 16.865% | 8/8 |
| Authored including holdouts | 14.833% → 18.228% | 32/56 |
| Authored in original set | 14.189% → 16.561% | 24/48 |

The authored rows overlap the other sets. Each positive case contributes eight rotations. The nine sealed and nine blackout cases stayed black. There were no new positive panel readings against sampled zero references.

## Where paths were lost

The [ranker](../../../../tools/gi-production/verify/glossy/donor_rank.go.txt) saw 164 positive Vermilion links. Each moving pose had just one across three sites. Each fixed pose had 53. Neither held-out pose had more than one. **None of the 184 retained IDs belonged to the panel.** The first finish pays for ranking and the next two reuse it. The selection ignores view and coating. Panel names enter retrospective counters only.

All 24 lit, unsealed cases used eight area proposals per rotation. The [sampler](../../../../tools/gi-production/verify/glossy/donor_sample.go.txt) still checks the actual nearest hit and shadow. Its folded triangle sample, area-to-solid-angle conversion and sum over overlapping proposals agree with the mixture. A direction toward another donor can hit the panel first. The log cannot assign the surviving hits to proposal types. Fixed polished and metal each missed 20/24, authored 0/24.

## Limits

The [observer](../../../../tools/gi-production/verify/glossy/observer.txt) reads direct light before propagation overwrites it. The replay checked 261,576 diffuse RGB triples across 12 updates and repeats. Zero extra guide rays follows from code inspection. The [report](../../../../tools/gi-production/verify/glossy/donor_report.go.txt) prints that value literally. Ranking scanned 3,871 links with 101,386 ID comparisons. Lookup reconstructed 1,536 patches and tested 44,336 densities. The 4,096-byte ID array excludes metadata, scratch and source geometry.

New sites enter only when the lamp changes. Camera-only motion to an unranked site falls back to GGX even with free capacity. This replay recorded no such miss. Test that transition separately before claiming camera reuse. No timing or production qualification follows.
