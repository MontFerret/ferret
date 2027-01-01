# Sampling decision before final timing

Use the entry revision. The 40 ms screen removed two VM calls, and both H invocations showed a possible gain for Count/borrow8. The screen chooses the shape only.

- Time all 21 inherited rows on G, H and dup=H. NG and NH each link only the 14 acquisition-free rows. Start in order G, H, NG, dup=H, NH, rotating by one every pair of rounds and reversing even rounds. The two H invocations are separated. Expect 80 fresh processes and 1,456 observations in 16 rounds at 150 ms per row. Use two Ps, serial execution, load recorded per round. Preserve failed attempts separately.
- Primary comparisons are within-round H/G for Count/scan8, Count/borrow8, Reverse/host2 and VM/nested17. Cross-check dup=H/G and H/dup=H. Compare G/NG, H/NH and NH/NG separately. Report all guardrails. Use medians and quartiles of paired changes and strict slower counts. Check each row's bytes and allocation counts.
- Look for improvement in both H comparisons with quartiles supporting the direction and a gain distinguishable from duplicate and control movement. Consider build placement even when duplicates agree. Investigate regressions, including smaller repeatable ones. A confirmed slowdown of 5% or more requires maintainer review. No averaging across rows or production overhead budget.

## One optional follow-up

Only investigate a result that could change the decision. Prioritize a possible material regression, then the strongest primary signal supported by both H invocations. Use the larger absolute paired percentage to break ties. If no row could change the decision, stop.

- For sampling uncertainty, repeat the decisive row at 600 ms for 16 rounds with the same binaries and duplicate, including both controls if the row is acquisition-free.
- For attribution or control drift on a promising helper, use the diagnostic build instead. Only suppress inlining of `authorityValue` and `entry.Into` in H. Require one direct read-helper call in Open and both direct calls in the VM, retaining a single provider read. Repeat the layout, physical, allocation and generated-code checks first. Compare H against that build on the decisive helper and VM/nested17, anchored by G with dup=H, 16 rounds each at 600 ms.

The diagnostic changes optimization and potentially placement. Its effect describes those builds only. Do not try a second follow-up, tune builds or sample until a preferred result appears. Retain G as the research reference if useful benefit remains unresolved.
