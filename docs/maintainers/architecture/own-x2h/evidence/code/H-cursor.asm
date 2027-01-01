TEXT github.com/MontFerret/ferret/v2/pkg/runtime.ForEachIter(SB) $scratch/w/H/pkg/runtime/iterator.go
  iterator.go:42	0x1001c5550		f9400b90		MOVD 16(R28), R16
  iterator.go:42	0x1001c5554		eb3063ff		CMP R16, RSP
  iterator.go:42	0x1001c5558		54000729		BLS 57(PC)
  iterator.go:42	0x1001c555c		f81b0ffe		MOVD.W R30, -80(RSP)
  iterator.go:42	0x1001c5560		f81f83fd		MOVD R29, -8(RSP)
  iterator.go:42	0x1001c5564		d10023fd		SUB $8, RSP, R29
  iterator.go:43	0x1001c5568		f9003fe4		MOVD R4, 120(RSP)
  iterator.go:43	0x1001c556c		f9002fe0		MOVD R0, 88(RSP)
  iterator.go:43	0x1001c5570		f9003be3		MOVD R3, 112(RSP)
  iterator.go:43	0x1001c5574		f90037e2		MOVD R2, 104(RSP)
  iterator.go:43	0x1001c5578		f90033e1		MOVD R1, 96(RSP)
  iterator.go:43	0x1001c557c		14000005		JMP 5(PC)
  iterator.go:44	0x1001c5580		f9402fe0		MOVD 88(RSP), R0
  iterator.go:44	0x1001c5584		f94033e1		MOVD 96(RSP), R1
  iterator.go:44	0x1001c5588		f94037e2		MOVD 104(RSP), R2
  iterator.go:44	0x1001c558c		f9403be3		MOVD 112(RSP), R3
  iterator.go:44	0x1001c5590		f9400c44		MOVD 24(R2), R4
  iterator.go:44	0x1001c5594		aa0103e2		MOVD R1, R2
  iterator.go:44	0x1001c5598		aa0003e1		MOVD R0, R1
  iterator.go:44	0x1001c559c		aa0303e0		MOVD R3, R0
  iterator.go:44	0x1001c55a0		d63f0080		CALL (R4)
  iterator.go:45	0x1001c55a4		b50002c4		CBNZ R4, 22(PC)
  iterator.go:53	0x1001c55a8		f9403ffa		MOVD 120(RSP), R26
  iterator.go:53	0x1001c55ac		f9400346		MOVD (R26), R6
  iterator.go:53	0x1001c55b0		aa0203e4		MOVD R2, R4
  iterator.go:53	0x1001c55b4		aa0303e5		MOVD R3, R5
  iterator.go:53	0x1001c55b8		aa0003e2		MOVD R0, R2
  iterator.go:53	0x1001c55bc		aa0103e3		MOVD R1, R3
  iterator.go:53	0x1001c55c0		f9402fe0		MOVD 88(RSP), R0
  iterator.go:53	0x1001c55c4		f94033e1		MOVD 96(RSP), R1
  iterator.go:53	0x1001c55c8		d63f00c0		CALL (R6)
  iterator.go:54	0x1001c55cc		b50000e1		CBNZ R1, 7(PC)
  iterator.go:58	0x1001c55d0		3707fd80		TBNZ $0, R0, -20(PC)
  iterator.go:59	0x1001c55d4		aa1f03e0		MOVD ZR, R0
  iterator.go:59	0x1001c55d8		aa1f03e1		MOVD ZR, R1
  iterator.go:59	0x1001c55dc		f85f83fd		MOVD -8(RSP), R29
  iterator.go:59	0x1001c55e0		f84507fe		MOVD.P 80(RSP), R30
  iterator.go:59	0x1001c55e4		d65f03c0		RET
  iterator.go:55	0x1001c55e8		aa0103e0		MOVD R1, R0
  iterator.go:55	0x1001c55ec		aa0203e1		MOVD R2, R1
  iterator.go:55	0x1001c55f0		f85f83fd		MOVD -8(RSP), R29
  iterator.go:55	0x1001c55f4		f84507fe		MOVD.P 80(RSP), R30
  iterator.go:55	0x1001c55f8		d65f03c0		RET
  iterator.go:44	0x1001c55fc		f90023e5		MOVD R5, 64(RSP)
  iterator.go:44	0x1001c5600		f9001fe4		MOVD R4, 56(RSP)
  iterator.go:46	0x1001c5604		aa0403e0		MOVD R4, R0
  iterator.go:46	0x1001c5608		aa0503e1		MOVD R5, R1
  iterator.go:46	0x1001c560c		94000015		CALL github.com/MontFerret/ferret/v2/pkg/runtime.iteratorEOF(SB)
  iterator.go:46	0x1001c5610		360000c0		TBZ $0, R0, 6(PC)
  iterator.go:47	0x1001c5614		aa1f03e0		MOVD ZR, R0
  iterator.go:47	0x1001c5618		aa1f03e1		MOVD ZR, R1
  iterator.go:47	0x1001c561c		f85f83fd		MOVD -8(RSP), R29
  iterator.go:47	0x1001c5620		f84507fe		MOVD.P 80(RSP), R30
  iterator.go:47	0x1001c5624		d65f03c0		RET
  iterator.go:50	0x1001c5628		f9401fe0		MOVD 56(RSP), R0
  iterator.go:50	0x1001c562c		f94023e1		MOVD 64(RSP), R1
  iterator.go:50	0x1001c5630		f85f83fd		MOVD -8(RSP), R29
  iterator.go:50	0x1001c5634		f84507fe		MOVD.P 80(RSP), R30
  iterator.go:50	0x1001c5638		d65f03c0		RET
  iterator.go:42	0x1001c563c		a90087e0		STP (R0, R1), 8(RSP)
  iterator.go:42	0x1001c5640		a9018fe2		STP (R2, R3), 24(RSP)
  iterator.go:42	0x1001c5644		f90017e4		MOVD R4, 40(RSP)
  iterator.go:42	0x1001c5648		aa1e03e3		MOVD R30, R3
  iterator.go:42	0x1001c564c		97fb05d1		CALL runtime.morestack_noctxt.abi0(SB)
  iterator.go:42	0x1001c5650		a94087e0		LDP 8(RSP), (R0, R1)
  iterator.go:42	0x1001c5654		a9418fe2		LDP 24(RSP), (R2, R3)
  iterator.go:42	0x1001c5658		f94017e4		MOVD 40(RSP), R4
  iterator.go:42	0x1001c565c		17ffffbd		JMP github.com/MontFerret/ferret/v2/pkg/runtime.ForEachIter(SB)

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.lazy(SB) $scratch/w/H/pkg/x2fbench/candidate_test.go
  candidate_test.go:14	0x100633fa0		f9400b90		MOVD 16(R28), R16
  candidate_test.go:14	0x100633fa4		eb3063ff		CMP R16, RSP
  candidate_test.go:14	0x100633fa8		540002a9		BLS 21(PC)
  candidate_test.go:14	0x100633fac		f81c0ffe		MOVD.W R30, -64(RSP)
  candidate_test.go:14	0x100633fb0		f81f83fd		MOVD R29, -8(RSP)
  candidate_test.go:14	0x100633fb4		d10023fd		SUB $8, RSP, R29
  candidate_test.go:14	0x100633fb8		f90027e0		MOVD R0, 72(RSP)
  candidate_test.go:14	0x100633fbc		f9002be1		MOVD R1, 80(RSP)
  candidate_test.go:14	0x100633fc0		f9002fe2		MOVD R2, 88(RSP)
  candidate_test.go:14	0x100633fc4		f90033e3		MOVD R3, 96(RSP)
  lazy.go:12		0x100633fc8		90003766		ADRP 7258112(PC), R6
  lazy.go:12		0x100633fcc		910280c6		ADD $160, R6, R6
  lazy.go:12		0x100633fd0		aa0303e4		MOVD R3, R4
  lazy.go:12		0x100633fd4		d0004665		ADRP 9232384(PC), R5
  lazy.go:12		0x100633fd8		910600a5		ADD $384, R5, R5
  lazy.go:12		0x100633fdc		aa0203e3		MOVD R2, R3
  lazy.go:12		0x100633fe0		aa0103e2		MOVD R1, R2
  lazy.go:12		0x100633fe4		aa0003e1		MOVD R0, R1
  lazy.go:12		0x100633fe8		aa0603e0		MOVD R6, R0
  lazy.go:12		0x100633fec		94000d85		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.AcquirePrivate[go.shape.*uint8](SB)
  candidate_test.go:15	0x100633ff0		f85f83fd		MOVD -8(RSP), R29
  candidate_test.go:15	0x100633ff4		f84407fe		MOVD.P 64(RSP), R30
  candidate_test.go:15	0x100633ff8		d65f03c0		RET
  candidate_test.go:14	0x100633ffc		a90087e0		STP (R0, R1), 8(RSP)
  candidate_test.go:14	0x100634000		a9018fe2		STP (R2, R3), 24(RSP)
  candidate_test.go:14	0x100634004		aa1e03e3		MOVD R30, R3
  candidate_test.go:14	0x100634008		97e94b62		CALL runtime.morestack_noctxt.abi0(SB)
  candidate_test.go:14	0x10063400c		a94087e0		LDP 8(RSP), (R0, R1)
  candidate_test.go:14	0x100634010		a9418fe2		LDP 24(RSP), (R2, R3)
  candidate_test.go:14	0x100634014		17ffffe3		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.lazy(SB)
  candidate_test.go:14	0x100634018		00000000		?
  candidate_test.go:14	0x10063401c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.sourceTable.Iterate(SB) $scratch/w/H/pkg/x2fbench/private_test.go
  private_test.go:50	0x100634c80		f9400b90		MOVD 16(R28), R16
  private_test.go:50	0x100634c84		eb3063ff		CMP R16, RSP
  private_test.go:50	0x100634c88		54000709		BLS 56(PC)
  private_test.go:50	0x100634c8c		f81b0ffe		MOVD.W R30, -80(RSP)
  private_test.go:50	0x100634c90		f81f83fd		MOVD R29, -8(RSP)
  private_test.go:50	0x100634c94		d10023fd		SUB $8, RSP, R29
  private_test.go:55	0x100634c98		f9003be3		MOVD R3, 112(RSP)
  private_test.go:55	0x100634c9c		f90037e2		MOVD R2, 104(RSP)
  private_test.go:55	0x100634ca0		f9001fe1		MOVD R1, 56(RSP)
  private_test.go:55	0x100634ca4		3900dfe0		MOVB R0, 55(RSP)
  private_test.go:54	0x100634ca8		b27b03e0		ORR $32, ZR, R0
  private_test.go:54	0x100634cac		b0004281		ADRP 8720384(PC), R1
  private_test.go:54	0x100634cb0		91220021		ADD $2176, R1, R1
  private_test.go:54	0x100634cb4		b24003e2		ORR $1, ZR, R2
  private_test.go:54	0x100634cb8		97e79b2e		CALL runtime.mallocgcSmallScanNoHeaderSC4(SB)
  private_test.go:54	0x100634cbc		f94037e3		MOVD 104(RSP), R3
  private_test.go:54	0x100634cc0		f9000003		MOVD R3, (R0)
  private_test.go:54	0x100634cc4		b0004c3b		ADRP 9981952(PC), R27
  private_test.go:54	0x100634cc8		b94b8364		MOVWU 2944(R27), R4
  private_test.go:54	0x100634ccc		35000064		CBNZW R4, 3(PC)
  private_test.go:54	0x100634cd0		f9403be1		MOVD 112(RSP), R1
  private_test.go:54	0x100634cd4		14000004		JMP 4(PC)
  private_test.go:54	0x100634cd8		97e94fba		CALL runtime.gcWriteBarrier1(SB)
  private_test.go:54	0x100634cdc		f9403be1		MOVD 112(RSP), R1
  private_test.go:54	0x100634ce0		f9000321		MOVD R1, (R25)
  private_test.go:54	0x100634ce4		f9000401		MOVD R1, 8(R0)
  private_test.go:54	0x100634ce8		f9401fe4		MOVD 56(RSP), R4
  private_test.go:54	0x100634cec		f9000804		MOVD R4, 16(R0)
  private_test.go:55	0x100634cf0		3940dfe2		MOVBU 55(RSP), R2
  private_test.go:55	0x100634cf4		36000202		TBZ $0, R2, 16(PC)
  private_test.go:54	0x100634cf8		f90023e0		MOVD R0, 64(RSP)
  private_test.go:56	0x100634cfc		aa0303e0		MOVD R3, R0
  private_test.go:56	0x100634d00		97fffc8c		CALL github.com/MontFerret/ferret/v2/pkg/x2fbench.private(SB)
  private_test.go:57	0x100634d04		b5000282		CBNZ R2, 20(PC)
  private_test.go:60	0x100634d08		b0004c3b		ADRP 9981952(PC), R27
  private_test.go:60	0x100634d0c		b94b8364		MOVWU 2944(R27), R4
  private_test.go:60	0x100634d10		35000064		CBNZW R4, 3(PC)
  private_test.go:60	0x100634d14		f94023e1		MOVD 64(RSP), R1
  private_test.go:60	0x100634d18		14000005		JMP 5(PC)
  private_test.go:60	0x100634d1c		f94023e1		MOVD 64(RSP), R1
  private_test.go:60	0x100634d20		f9400c24		MOVD 24(R1), R4
  private_test.go:60	0x100634d24		97e94fab		CALL runtime.gcWriteBarrier2(SB)
  private_test.go:60	0x100634d28		a9001320		STP (R0, R4), (R25)
  private_test.go:60	0x100634d2c		f9000c20		MOVD R0, 24(R1)
  private_test.go:62	0x100634d30		aa0103e0		MOVD R1, R0
  private_test.go:62	0x100634d34		aa0003e1		MOVD R0, R1
  private_test.go:62	0x100634d38		aa1f03e2		MOVD ZR, R2
  private_test.go:62	0x100634d3c		aa1f03e3		MOVD ZR, R3
  private_test.go:62	0x100634d40		f0004580		ADRP 9121792(PC), R0
  private_test.go:62	0x100634d44		913f0000		ADD $4032, R0, R0
  private_test.go:62	0x100634d48		f85f83fd		MOVD -8(RSP), R29
  private_test.go:62	0x100634d4c		f84507fe		MOVD.P 80(RSP), R30
  private_test.go:62	0x100634d50		d65f03c0		RET
  private_test.go:58	0x100634d54		aa1f03e0		MOVD ZR, R0
  private_test.go:58	0x100634d58		aa1f03e1		MOVD ZR, R1
  private_test.go:58	0x100634d5c		f85f83fd		MOVD -8(RSP), R29
  private_test.go:58	0x100634d60		f84507fe		MOVD.P 80(RSP), R30
  private_test.go:58	0x100634d64		d65f03c0		RET
  private_test.go:50	0x100634d68		390023e0		MOVB R0, 8(RSP)
  private_test.go:50	0x100634d6c		a9010be1		STP (R1, R2), 16(RSP)
  private_test.go:50	0x100634d70		f90013e3		MOVD R3, 32(RSP)
  private_test.go:50	0x100634d74		aa1e03e3		MOVD R30, R3
  private_test.go:50	0x100634d78		97e94806		CALL runtime.morestack_noctxt.abi0(SB)
  private_test.go:50	0x100634d7c		394023e0		MOVBU 8(RSP), R0
  private_test.go:50	0x100634d80		a9410be1		LDP 16(RSP), (R1, R2)
  private_test.go:50	0x100634d84		f94013e3		MOVD 32(RSP), R3
  private_test.go:50	0x100634d88		17ffffbe		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.sourceTable.Iterate(SB)
  private_test.go:50	0x100634d8c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.(*cursor).Next(SB) $scratch/w/H/pkg/x2fbench/private_test.go
  private_test.go:65	0x100634d90		f9400b90		MOVD 16(R28), R16
  private_test.go:65	0x100634d94		eb3063ff		CMP R16, RSP
  private_test.go:65	0x100634d98		54000969		BLS 75(PC)
  private_test.go:65	0x100634d9c		f81c0ffe		MOVD.W R30, -64(RSP)
  private_test.go:65	0x100634da0		f81f83fd		MOVD R29, -8(RSP)
  private_test.go:65	0x100634da4		d10023fd		SUB $8, RSP, R29
  private_test.go:65	0x100634da8		f9002be1		MOVD R1, 80(RSP)
  private_test.go:65	0x100634dac		f9002fe2		MOVD R2, 88(RSP)
  private_test.go:69	0x100634db0		a9411c06		LDP 16(R0), (R6, R7)
  private_test.go:69	0x100634db4		b4000646		CBZ R6, 50(PC)
  private_test.go:69	0x100634db8		f90027e0		MOVD R0, 72(RSP)
  private_test.go:72	0x100634dbc		b5000247		CBNZ R7, 18(PC)
  private_test.go:73	0x100634dc0		a9401000		LDP (R0), (R0, R4)
  private_test.go:73	0x100634dc4		aa0203e3		MOVD R2, R3
  private_test.go:73	0x100634dc8		aa0103e2		MOVD R1, R2
  private_test.go:73	0x100634dcc		aa0403e1		MOVD R4, R1
  private_test.go:73	0x100634dd0		97fffc74		CALL github.com/MontFerret/ferret/v2/pkg/x2fbench.lazy(SB)
  private_test.go:74	0x100634dd4		b5000421		CBNZ R1, 33(PC)
  private_test.go:77	0x100634dd8		b0004c3b		ADRP 9981952(PC), R27
  private_test.go:77	0x100634ddc		b94b8362		MOVWU 2944(R27), R2
  private_test.go:77	0x100634de0		35000062		CBNZW R2, 3(PC)
  private_test.go:77	0x100634de4		f94027e2		MOVD 72(RSP), R2
  private_test.go:77	0x100634de8		14000005		JMP 5(PC)
  private_test.go:77	0x100634dec		f94027e2		MOVD 72(RSP), R2
  private_test.go:77	0x100634df0		f9400c43		MOVD 24(R2), R3
  private_test.go:77	0x100634df4		97e94f77		CALL runtime.gcWriteBarrier2(SB)
  private_test.go:77	0x100634df8		a9000f20		STP (R0, R3), (R25)
  private_test.go:77	0x100634dfc		f9000c40		MOVD R0, 24(R2)
  private_test.go:79	0x100634e00		aa0203e0		MOVD R2, R0
  private_test.go:79	0x100634e04		a9410c02		LDP 16(R0), (R2, R3)
  private_test.go:79	0x100634e08		39400063		MOVBU (R3), R3
  private_test.go:79	0x100634e0c		36000503		TBZ $0, R3, 40(PC)
  private_test.go:82	0x100634e10		d1000441		SUB $1, R2, R1
  private_test.go:82	0x100634e14		f9000801		MOVD R1, 16(R0)
  private_test.go:86	0x100634e18		aa0103e0		MOVD R1, R0
  private_test.go:86	0x100634e1c		97e927e1		CALL runtime.convT64(SB)
  private_test.go:86	0x100634e20		f9001be0		MOVD R0, 48(RSP)
  private_test.go:86	0x100634e24		f94027e1		MOVD 72(RSP), R1
  private_test.go:86	0x100634e28		f9400820		MOVD 16(R1), R0
  private_test.go:86	0x100634e2c		97e927dd		CALL runtime.convT64(SB)
  private_test.go:86	0x100634e30		f9401be1		MOVD 48(RSP), R1
  private_test.go:86	0x100634e34		f00045a2		ADRP 9138176(PC), R2
  private_test.go:86	0x100634e38		912b8042		ADD $2784, R2, R2
  private_test.go:86	0x100634e3c		aa0003e3		MOVD R0, R3
  private_test.go:86	0x100634e40		aa1f03e4		MOVD ZR, R4
  private_test.go:86	0x100634e44		aa1f03e5		MOVD ZR, R5
  private_test.go:86	0x100634e48		aa0203e0		MOVD R2, R0
  private_test.go:86	0x100634e4c		f85f83fd		MOVD -8(RSP), R29
  private_test.go:86	0x100634e50		f84407fe		MOVD.P 64(RSP), R30
  private_test.go:86	0x100634e54		d65f03c0		RET
  private_test.go:75	0x100634e58		aa1f03e0		MOVD ZR, R0
  private_test.go:75	0x100634e5c		aa1f03e3		MOVD ZR, R3
  private_test.go:75	0x100634e60		aa0103e4		MOVD R1, R4
  private_test.go:75	0x100634e64		aa0203e5		MOVD R2, R5
  private_test.go:75	0x100634e68		aa1f03e1		MOVD ZR, R1
  private_test.go:75	0x100634e6c		aa1f03e2		MOVD ZR, R2
  private_test.go:75	0x100634e70		f85f83fd		MOVD -8(RSP), R29
  private_test.go:75	0x100634e74		f84407fe		MOVD.P 64(RSP), R30
  private_test.go:75	0x100634e78		d65f03c0		RET
  private_test.go:70	0x100634e7c		f000491b		ADRP 9580544(PC), R27
  private_test.go:70	0x100634e80		913b037b		ADD $3776, R27, R27
  private_test.go:70	0x100634e84		a9401764		LDP (R27), (R4, R5)
  private_test.go:70	0x100634e88		f000491b		ADRP 9580544(PC), R27
  private_test.go:70	0x100634e8c		f9450363		MOVD 2560(R27), R3
  private_test.go:70	0x100634e90		f00045a0		ADRP 9138176(PC), R0
  private_test.go:70	0x100634e94		912d0000		ADD $2880, R0, R0
  private_test.go:70	0x100634e98		aa0303e1		MOVD R3, R1
  private_test.go:70	0x100634e9c		aa0003e2		MOVD R0, R2
  private_test.go:70	0x100634ea0		f85f83fd		MOVD -8(RSP), R29
  private_test.go:70	0x100634ea4		f84407fe		MOVD.P 64(RSP), R30
  private_test.go:70	0x100634ea8		d65f03c0		RET
  private_test.go:80	0x100634eac		d0003fe0		ADRP 8380416(PC), R0
  private_test.go:80	0x100634eb0		9127a000		ADD $2536, R0, R0
  private_test.go:80	0x100634eb4		90003741		ADRP 7241728(PC), R1
  private_test.go:80	0x100634eb8		91194021		ADD $1616, R1, R1
  private_test.go:80	0x100634ebc		97e93151		CALL runtime.gopanic(SB)
  private_test.go:80	0x100634ec0		d503201f		NOOP
  private_test.go:65	0x100634ec4		a90087e0		STP (R0, R1), 8(RSP)
  private_test.go:65	0x100634ec8		f9000fe2		MOVD R2, 24(RSP)
  private_test.go:65	0x100634ecc		aa1e03e3		MOVD R30, R3
  private_test.go:65	0x100634ed0		97e947b0		CALL runtime.morestack_noctxt.abi0(SB)
  private_test.go:65	0x100634ed4		a94087e0		LDP 8(RSP), (R0, R1)
  private_test.go:65	0x100634ed8		f9400fe2		MOVD 24(RSP), R2
  private_test.go:65	0x100634edc		17ffffad		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.(*cursor).Next(SB)

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor(SB) $scratch/w/H/pkg/x2fbench/private_test.go
  private_test.go:136	0x100635210		f9400b90		MOVD 16(R28), R16
  private_test.go:136	0x100635214		d10c03f1		SUB $768, RSP, R17
  private_test.go:136	0x100635218		eb10023f		CMP R16, R17
  private_test.go:136	0x10063521c		54000b89		BLS 92(PC)
  private_test.go:136	0x100635220		d10e03f4		SUB $896, RSP, R20
  private_test.go:136	0x100635224		a93ffa9d		STP (R29, R30), -8(R20)
  private_test.go:136	0x100635228		9100029f		MOVD R20, RSP
  private_test.go:136	0x10063522c		d10023fd		SUB $8, RSP, R29
  private_test.go:137	0x100635230		f901c7e0		MOVD R0, 904(RSP)
  private_test.go:147	0x100635234		9100e3e1		ADD $56, RSP, R1
  private_test.go:147	0x100635238		f00037a2		ADRP 7303168(PC), R2
  private_test.go:147	0x10063523c		91198042		ADD $1632, R2, R2
  private_test.go:147	0x100635240		d2800158		MOVD $10, R24
  private_test.go:147	0x100635244		acc14450		FLDPQ.P 32(R2), (F16, F17)
  private_test.go:147	0x100635248		ac814430		FSTPQ.P (F16, F17), 32(R1)
  private_test.go:147	0x10063524c		acc14450		FLDPQ.P 32(R2), (F16, F17)
  private_test.go:147	0x100635250		ac814430		FSTPQ.P (F16, F17), 32(R1)
  private_test.go:147	0x100635254		d1000718		SUB $1, R24, R24
  private_test.go:147	0x100635258		b5ffff78		CBNZ R24, -5(PC)
  private_test.go:147	0x10063525c		ad404450		FLDPQ (R2), (F16, F17)
  private_test.go:147	0x100635260		ad004430		FSTPQ (F16, F17), (R1)
  private_test.go:147	0x100635264		f9401059		MOVD 32(R2), R25
  private_test.go:147	0x100635268		f9001039		MOVD R25, 32(R1)
  private_test.go:137	0x10063526c		9100e3e1		ADD $56, RSP, R1
  private_test.go:137	0x100635270		aa1f03e2		MOVD ZR, R2
  private_test.go:137	0x100635274		1400000b		JMP 11(PC)
  private_test.go:149	0x100635278		f9000404		MOVD R4, 8(R0)
  private_test.go:149	0x10063527c		a9400881		LDP (R4), (R1, R2)
  private_test.go:149	0x100635280		aa0003e3		MOVD R0, R3
  private_test.go:149	0x100635284		f941c7e0		MOVD 904(RSP), R0
  private_test.go:149	0x100635288		97eb388a		CALL testing.(*B).Run(SB)
  private_test.go:137	0x10063528c		f941b7e4		MOVD 872(RSP), R4
  private_test.go:137	0x100635290		91022081		ADD $136, R4, R1
  private_test.go:137	0x100635294		f9401be4		MOVD 48(RSP), R4
  private_test.go:137	0x100635298		91000482		ADD $1, R4, R2
  private_test.go:149	0x10063529c		f941c7e0		MOVD 904(RSP), R0
  private_test.go:137	0x1006352a0		f100145f		CMP $5, R2
  private_test.go:137	0x1006352a4		540006ea		BGE 55(PC)
  private_test.go:137	0x1006352a8		f9001be2		MOVD R2, 48(RSP)
  private_test.go:137	0x1006352ac		f901b7e1		MOVD R1, 872(RSP)
  private_test.go:137	0x1006352b0		910b83e2		ADD $736, RSP, R2
  private_test.go:137	0x1006352b4		ad404430		FLDPQ (R1), (F16, F17)
  private_test.go:137	0x1006352b8		ad004450		FSTPQ (F16, F17), (R2)
  private_test.go:137	0x1006352bc		ad414430		FLDPQ 32(R1), (F16, F17)
  private_test.go:137	0x1006352c0		ad014450		FSTPQ (F16, F17), 32(R2)
  private_test.go:137	0x1006352c4		ad424430		FLDPQ 64(R1), (F16, F17)
  private_test.go:137	0x1006352c8		ad024450		FSTPQ (F16, F17), 64(R2)
  private_test.go:137	0x1006352cc		ad434430		FLDPQ 96(R1), (F16, F17)
  private_test.go:137	0x1006352d0		ad034450		FSTPQ (F16, F17), 96(R2)
  private_test.go:137	0x1006352d4		f9404039		MOVD 128(R1), R25
  private_test.go:137	0x1006352d8		f9004059		MOVD R25, 128(R2)
  private_test.go:137	0x1006352dc		90003d80		ADRP 8060928(PC), R0
  private_test.go:137	0x1006352e0		9137a000		ADD $3560, R0, R0
  private_test.go:137	0x1006352e4		97e79597		CALL runtime.newobject(SB)
  private_test.go:137	0x1006352e8		f901bbe0		MOVD R0, 880(RSP)
  private_test.go:137	0x1006352ec		90004c3b		ADRP 9977856(PC), R27
  private_test.go:137	0x1006352f0		b94b8361		MOVWU 2944(R27), R1
  private_test.go:137	0x1006352f4		340000e1		CBZW R1, 7(PC)
  private_test.go:137	0x1006352f8		aa0003e1		MOVD R0, R1
  private_test.go:137	0x1006352fc		910b83e2		ADD $736, RSP, R2
  private_test.go:137	0x100635300		90003d80		ADRP 8060928(PC), R0
  private_test.go:137	0x100635304		9137a000		ADD $3560, R0, R0
  private_test.go:137	0x100635308		97e7a51a		CALL runtime.wbMove(SB)
  private_test.go:137	0x10063530c		f941bbe0		MOVD 880(RSP), R0
  private_test.go:137	0x100635310		910b83e3		ADD $736, RSP, R3
  private_test.go:137	0x100635314		ad404470		FLDPQ (R3), (F16, F17)
  private_test.go:137	0x100635318		ad004410		FSTPQ (F16, F17), (R0)
  private_test.go:137	0x10063531c		ad414470		FLDPQ 32(R3), (F16, F17)
  private_test.go:137	0x100635320		ad014410		FSTPQ (F16, F17), 32(R0)
  private_test.go:137	0x100635324		ad424470		FLDPQ 64(R3), (F16, F17)
  private_test.go:137	0x100635328		ad024410		FSTPQ (F16, F17), 64(R0)
  private_test.go:137	0x10063532c		ad434470		FLDPQ 96(R3), (F16, F17)
  private_test.go:137	0x100635330		ad034410		FSTPQ (F16, F17), 96(R0)
  private_test.go:137	0x100635334		f9404079		MOVD 128(R3), R25
  private_test.go:137	0x100635338		f9004019		MOVD R25, 128(R0)
  private_test.go:149	0x10063533c		b27c03e0		ORR $16, ZR, R0
  private_test.go:149	0x100635340		b0004101		ADRP 8523776(PC), R1
  private_test.go:149	0x100635344		91196021		ADD $1624, R1, R1
  private_test.go:149	0x100635348		b24003e2		ORR $1, ZR, R2
  private_test.go:149	0x10063534c		97e797bd		CALL runtime.mallocgcSmallScanNoHeaderSC2(SB)
  private_test.go:149	0x100635350		b0000003		ADRP 4096(PC), R3
  private_test.go:149	0x100635354		91110063		ADD $1088, R3, R3
  private_test.go:149	0x100635358		f9000003		MOVD R3, (R0)
  private_test.go:149	0x10063535c		90004c3b		ADRP 9977856(PC), R27
  private_test.go:149	0x100635360		b94b8363		MOVWU 2944(R27), R3
  private_test.go:149	0x100635364		35000063		CBNZW R3, 3(PC)
  private_test.go:149	0x100635368		f941bbe4		MOVD 880(RSP), R4
  private_test.go:149	0x10063536c		17ffffc3		JMP -61(PC)
  private_test.go:149	0x100635370		97e94e14		CALL runtime.gcWriteBarrier1(SB)
  private_test.go:149	0x100635374		f941bbe4		MOVD 880(RSP), R4
  private_test.go:149	0x100635378		f9000324		MOVD R4, (R25)
  private_test.go:149	0x10063537c		17ffffbf		JMP -65(PC)
  private_test.go:166	0x100635380		a97ffbfd		LDP -8(RSP), (R29, R30)
  private_test.go:166	0x100635384		910e03ff		ADD $896, RSP, RSP
  private_test.go:166	0x100635388		d65f03c0		RET
  private_test.go:136	0x10063538c		f90007e0		MOVD R0, 8(RSP)
  private_test.go:136	0x100635390		aa1e03e3		MOVD R30, R3
  private_test.go:136	0x100635394		97e9467f		CALL runtime.morestack_noctxt.abi0(SB)
  private_test.go:136	0x100635398		f94007e0		MOVD 8(RSP), R0
  private_test.go:136	0x10063539c		17ffff9d		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor(SB)

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor.func1(SB) $scratch/w/H/pkg/x2fbench/private_test.go
  private_test.go:149	0x100636440		f9400b90		MOVD 16(R28), R16
  private_test.go:149	0x100636444		d100c3f1		SUB $48, RSP, R17
  private_test.go:149	0x100636448		eb10023f		CMP R16, R17
  private_test.go:149	0x10063644c		54000c29		BLS 97(PC)
  private_test.go:149	0x100636450		f8150ffe		MOVD.W R30, -176(RSP)
  private_test.go:149	0x100636454		f81f83fd		MOVD R29, -8(RSP)
  private_test.go:149	0x100636458		d10023fd		SUB $8, RSP, R29
  private_test.go:149	0x10063645c		f90053ff		MOVD ZR, 160(RSP)
  private_test.go:154	0x100636460		f9005fe0		MOVD R0, 184(RSP)
  private_test.go:149	0x100636464		3900dfff		MOVB ZR, 55(RSP)
  private_test.go:149	0x100636468		f9400743		MOVD 8(R26), R3
  private_test.go:149	0x10063646c		f9004fe3		MOVD R3, 152(RSP)
  private_test.go:150	0x100636470		d503201f		NOOP
  x2f_test.go:9		0x100636474		d503201f		NOOP
  acquisition.go:56	0x100636478		d503201f		NOOP
  boundary.go:110	0x10063647c		b27c07e0		ORR $48, ZR, R0
  boundary.go:110	0x100636480		b00043a1		ADRP 8867840(PC), R1
  boundary.go:110	0x100636484		910ee021		ADD $952, R1, R1
  boundary.go:110	0x100636488		b24003e2		ORR $1, ZR, R2
  boundary.go:110	0x10063648c		97e7960d		CALL runtime.mallocgcSmallScanNoHeaderSC5(SB)
  boundary.go:110	0x100636490		f90027e0		MOVD R0, 72(RSP)
  boundary.go:110	0x100636494		d00045a3		ADRP 9134080(PC), R3
  boundary.go:110	0x100636498		912ce063		ADD $2872, R3, R3
  boundary.go:110	0x10063649c		f0004c04		ADRP 9973760(PC), R4
  boundary.go:110	0x1006364a0		91180084		ADD $1536, R4, R4
  boundary.go:110	0x1006364a4		a9001003		STP (R3, R4), (R0)
  boundary.go:110	0x1006364a8		b27803e3		ORR $256, ZR, R3
  boundary.go:110	0x1006364ac		f9000c03		MOVD R3, 24(R0)
  acquisition.go:57	0x1006364b0		b0ffeca3		ADRP -2535424(PC), R3
  acquisition.go:57	0x1006364b4		913f8063		ADD $4064, R3, R3
  acquisition.go:57	0x1006364b8		a90883e3		STP (R3, R0), 136(RSP)
  private_test.go:151	0x1006364bc		90000003		ADRP 0(PC), R3
  private_test.go:151	0x1006364c0		91184063		ADD $1552, R3, R3
  private_test.go:151	0x1006364c4		910223e4		ADD $136, RSP, R4
  private_test.go:151	0x1006364c8		a90793e3		STP (R3, R4), 120(RSP)
  private_test.go:151	0x1006364cc		9101e3e3		ADD $120, RSP, R3
  private_test.go:151	0x1006364d0		f90053e3		MOVD R3, 160(RSP)
  private_test.go:151	0x1006364d4		b24003e3		ORR $1, ZR, R3
  private_test.go:151	0x1006364d8		3900dfe3		MOVB R3, 55(RSP)
  private_test.go:152	0x1006364dc		3900e3ff		MOVB ZR, 56(RSP)
  private_test.go:152	0x1006364e0		f90023ff		MOVD ZR, 64(RSP)
  private_test.go:152	0x1006364e4		f9404fe3		MOVD 152(RSP), R3
  private_test.go:152	0x1006364e8		39404064		MOVBU 16(R3), R4
  private_test.go:152	0x1006364ec		3900e3e4		MOVB R4, 56(RSP)
  private_test.go:152	0x1006364f0		f9400c63		MOVD 24(R3), R3
  private_test.go:152	0x1006364f4		f90023e3		MOVD R3, 64(RSP)
  private_test.go:152	0x1006364f8		b0004260		ADRP 8704000(PC), R0
  private_test.go:152	0x1006364fc		91216000		ADD $2136, R0, R0
  private_test.go:152	0x100636500		9100e3e1		ADD $56, RSP, R1
  private_test.go:152	0x100636504		97e78257		CALL runtime.convTnoptr(SB)
  private_test.go:152	0x100636508		f90033e0		MOVD R0, 96(RSP)
  private_test.go:153	0x10063650c		90000003		ADRP 0(PC), R3
  private_test.go:153	0x100636510		9117c063		ADD $1520, R3, R3
  private_test.go:153	0x100636514		f9404fe4		MOVD 152(RSP), R4
  private_test.go:153	0x100636518		a90693e3		STP (R3, R4), 104(RSP)
  benchmark.go:193	0x10063651c		b24003e3		ORR $1, ZR, R3
  benchmark.go:193	0x100636520		f9405fe4		MOVD 184(RSP), R4
  benchmark.go:193	0x100636524		39094883		MOVB R3, 594(R4)
  private_test.go:154	0x100636528		14000003		JMP 3(PC)
  private_test.go:159	0x10063652c		f94033e0		MOVD 96(RSP), R0
  benchmark.go:515	0x100636530		f9405fe4		MOVD 184(RSP), R4
  benchmark.go:515	0x100636534		910ae09b		ADD $696, R4, R27
  benchmark.go:515	0x100636538		a9401b65		LDP (R27), (R5, R6)
  benchmark.go:515	0x10063653c		eb0600bf		CMP R6, R5
  benchmark.go:515	0x100636540		540000a9		BLS 5(PC)
  benchmark.go:516	0x100636544		910004c5		ADD $1, R6, R5
  benchmark.go:516	0x100636548		f9016085		MOVD R5, 704(R4)
  benchmark.go:516	0x10063654c		b24003e1		ORR $1, ZR, R1
  private_test.go:155	0x100636550		14000006		JMP 6(PC)
  benchmark.go:519	0x100636554		aa0403e0		MOVD R4, R0
  benchmark.go:519	0x100636558		97eb2dea		CALL testing.(*B).loopSlowPath(SB)
  benchmark.go:515	0x10063655c		f9405fe4		MOVD 184(RSP), R4
  private_test.go:155	0x100636560		aa0003e1		MOVD R0, R1
  private_test.go:159	0x100636564		f94033e0		MOVD 96(RSP), R0
  private_test.go:155	0x100636568		36000181		TBZ $0, R1, 12(PC)
  private_test.go:159	0x10063656c		f94027e1		MOVD 72(RSP), R1
  private_test.go:159	0x100636570		b0004582		ADRP 9113600(PC), R2
  private_test.go:159	0x100636574		913e8042		ADD $4000, R2, R2
  private_test.go:159	0x100636578		aa0003e3		MOVD R0, R3
  private_test.go:159	0x10063657c		9101a3e4		ADD $104, RSP, R4
  private_test.go:159	0x100636580		d00045a0		ADRP 9134080(PC), R0
  private_test.go:159	0x100636584		912ea000		ADD $2984, R0, R0
  private_test.go:159	0x100636588		97ee3b86		CALL github.com/MontFerret/ferret/v2/pkg/runtime.ForEach(SB)
  private_test.go:159	0x10063658c		a90507e0		STP (R0, R1), 80(RSP)
  common_test.go:196	0x100636590		b4fffce0		CBZ R0, -25(PC)
  common_test.go:196	0x100636594		14000008		JMP 8(PC)
  private_test.go:164	0x100636598		3900dfff		MOVB ZR, 55(RSP)
  private_test.go:164	0x10063659c		f94053fa		MOVD 160(RSP), R26
  private_test.go:164	0x1006365a0		f9400340		MOVD (R26), R0
  private_test.go:164	0x1006365a4		d63f0000		CALL (R0)
  private_test.go:164	0x1006365a8		f85f83fd		MOVD -8(RSP), R29
  private_test.go:164	0x1006365ac		f84b07fe		MOVD.P 176(RSP), R30
  private_test.go:164	0x1006365b0		d65f03c0		RET
  common_test.go:197	0x1006365b4		f9400400		MOVD 8(R0), R0
  common_test.go:197	0x1006365b8		97e92b92		CALL runtime.gopanic(SB)
  common_test.go:197	0x1006365bc		d503201f		NOOP
  common_test.go:197	0x1006365c0		97e83e00		CALL runtime.deferreturn(SB)
  common_test.go:197	0x1006365c4		f85f83fd		MOVD -8(RSP), R29
  common_test.go:197	0x1006365c8		f84b07fe		MOVD.P 176(RSP), R30
  common_test.go:197	0x1006365cc		d65f03c0		RET
  private_test.go:149	0x1006365d0		f90007e0		MOVD R0, 8(RSP)
  private_test.go:149	0x1006365d4		aa1e03e3		MOVD R30, R3
  private_test.go:149	0x1006365d8		97e941ce		CALL runtime.morestack.abi0(SB)
  private_test.go:149	0x1006365dc		f94007e0		MOVD 8(RSP), R0
  private_test.go:149	0x1006365e0		17ffff98		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor.func1(SB)
  private_test.go:149	0x1006365e4		00000000		?
  private_test.go:149	0x1006365e8		00000000		?
  private_test.go:149	0x1006365ec		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor.func1.2(SB) $scratch/w/H/pkg/x2fbench/private_test.go
  private_test.go:153	0x1006365f0		f9400743		MOVD 8(R26), R3
  private_test.go:153	0x1006365f4		39404463		MOVBU 17(R3), R3
  private_test.go:153	0x1006365f8		d2400060		EOR $1, R3, R0
  private_test.go:153	0x1006365fc		aa1f03e1		MOVD ZR, R1
  private_test.go:153	0x100636600		aa1f03e2		MOVD ZR, R2
  private_test.go:153	0x100636604		d65f03c0		RET
  private_test.go:153	0x100636608		00000000		?
  private_test.go:153	0x10063660c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor.func1.1(SB) $scratch/w/H/pkg/x2fbench/private_test.go
  private_test.go:151	0x100636610		f9400b90		MOVD 16(R28), R16
  private_test.go:151	0x100636614		eb3063ff		CMP R16, RSP
  private_test.go:151	0x100636618		540001c9		BLS 14(PC)
  private_test.go:151	0x10063661c		f81e0ffe		MOVD.W R30, -32(RSP)
  private_test.go:151	0x100636620		f81f83fd		MOVD R29, -8(RSP)
  private_test.go:151	0x100636624		d10023fd		SUB $8, RSP, R29
  private_test.go:151	0x100636628		f940075a		MOVD 8(R26), R26
  private_test.go:151	0x10063662c		f9400340		MOVD (R26), R0
  private_test.go:151	0x100636630		d63f0000		CALL (R0)
  common_test.go:196	0x100636634		b5000080		CBNZ R0, 4(PC)
  private_test.go:151	0x100636638		f85f83fd		MOVD -8(RSP), R29
  private_test.go:151	0x10063663c		f84207fe		MOVD.P 32(RSP), R30
  private_test.go:151	0x100636640		d65f03c0		RET
  common_test.go:197	0x100636644		f9400400		MOVD 8(R0), R0
  common_test.go:197	0x100636648		97e92b6e		CALL runtime.gopanic(SB)
  common_test.go:197	0x10063664c		d503201f		NOOP
  private_test.go:151	0x100636650		aa1e03e3		MOVD R30, R3
  private_test.go:151	0x100636654		97e941af		CALL runtime.morestack.abi0(SB)
  private_test.go:151	0x100636658		17ffffee		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor.func1.1(SB)
  private_test.go:151	0x10063665c		00000000		?
