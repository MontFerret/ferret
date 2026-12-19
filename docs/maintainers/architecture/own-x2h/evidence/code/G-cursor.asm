TEXT github.com/MontFerret/ferret/v2/pkg/runtime.ForEachIter(SB) $scratch/w/G/pkg/runtime/iterator.go
  iterator.go:42	0x1001c55b0		f9400b90		MOVD 16(R28), R16
  iterator.go:42	0x1001c55b4		eb3063ff		CMP R16, RSP
  iterator.go:42	0x1001c55b8		54000729		BLS 57(PC)
  iterator.go:42	0x1001c55bc		f81b0ffe		MOVD.W R30, -80(RSP)
  iterator.go:42	0x1001c55c0		f81f83fd		MOVD R29, -8(RSP)
  iterator.go:42	0x1001c55c4		d10023fd		SUB $8, RSP, R29
  iterator.go:43	0x1001c55c8		f9003fe4		MOVD R4, 120(RSP)
  iterator.go:43	0x1001c55cc		f9002fe0		MOVD R0, 88(RSP)
  iterator.go:43	0x1001c55d0		f9003be3		MOVD R3, 112(RSP)
  iterator.go:43	0x1001c55d4		f90037e2		MOVD R2, 104(RSP)
  iterator.go:43	0x1001c55d8		f90033e1		MOVD R1, 96(RSP)
  iterator.go:43	0x1001c55dc		14000005		JMP 5(PC)
  iterator.go:44	0x1001c55e0		f9402fe0		MOVD 88(RSP), R0
  iterator.go:44	0x1001c55e4		f94033e1		MOVD 96(RSP), R1
  iterator.go:44	0x1001c55e8		f94037e2		MOVD 104(RSP), R2
  iterator.go:44	0x1001c55ec		f9403be3		MOVD 112(RSP), R3
  iterator.go:44	0x1001c55f0		f9400c44		MOVD 24(R2), R4
  iterator.go:44	0x1001c55f4		aa0103e2		MOVD R1, R2
  iterator.go:44	0x1001c55f8		aa0003e1		MOVD R0, R1
  iterator.go:44	0x1001c55fc		aa0303e0		MOVD R3, R0
  iterator.go:44	0x1001c5600		d63f0080		CALL (R4)
  iterator.go:45	0x1001c5604		b50002c4		CBNZ R4, 22(PC)
  iterator.go:53	0x1001c5608		f9403ffa		MOVD 120(RSP), R26
  iterator.go:53	0x1001c560c		f9400346		MOVD (R26), R6
  iterator.go:53	0x1001c5610		aa0203e4		MOVD R2, R4
  iterator.go:53	0x1001c5614		aa0303e5		MOVD R3, R5
  iterator.go:53	0x1001c5618		aa0003e2		MOVD R0, R2
  iterator.go:53	0x1001c561c		aa0103e3		MOVD R1, R3
  iterator.go:53	0x1001c5620		f9402fe0		MOVD 88(RSP), R0
  iterator.go:53	0x1001c5624		f94033e1		MOVD 96(RSP), R1
  iterator.go:53	0x1001c5628		d63f00c0		CALL (R6)
  iterator.go:54	0x1001c562c		b50000e1		CBNZ R1, 7(PC)
  iterator.go:58	0x1001c5630		3707fd80		TBNZ $0, R0, -20(PC)
  iterator.go:59	0x1001c5634		aa1f03e0		MOVD ZR, R0
  iterator.go:59	0x1001c5638		aa1f03e1		MOVD ZR, R1
  iterator.go:59	0x1001c563c		f85f83fd		MOVD -8(RSP), R29
  iterator.go:59	0x1001c5640		f84507fe		MOVD.P 80(RSP), R30
  iterator.go:59	0x1001c5644		d65f03c0		RET
  iterator.go:55	0x1001c5648		aa0103e0		MOVD R1, R0
  iterator.go:55	0x1001c564c		aa0203e1		MOVD R2, R1
  iterator.go:55	0x1001c5650		f85f83fd		MOVD -8(RSP), R29
  iterator.go:55	0x1001c5654		f84507fe		MOVD.P 80(RSP), R30
  iterator.go:55	0x1001c5658		d65f03c0		RET
  iterator.go:44	0x1001c565c		f90023e5		MOVD R5, 64(RSP)
  iterator.go:44	0x1001c5660		f9001fe4		MOVD R4, 56(RSP)
  iterator.go:46	0x1001c5664		aa0403e0		MOVD R4, R0
  iterator.go:46	0x1001c5668		aa0503e1		MOVD R5, R1
  iterator.go:46	0x1001c566c		94000015		CALL github.com/MontFerret/ferret/v2/pkg/runtime.iteratorEOF(SB)
  iterator.go:46	0x1001c5670		360000c0		TBZ $0, R0, 6(PC)
  iterator.go:47	0x1001c5674		aa1f03e0		MOVD ZR, R0
  iterator.go:47	0x1001c5678		aa1f03e1		MOVD ZR, R1
  iterator.go:47	0x1001c567c		f85f83fd		MOVD -8(RSP), R29
  iterator.go:47	0x1001c5680		f84507fe		MOVD.P 80(RSP), R30
  iterator.go:47	0x1001c5684		d65f03c0		RET
  iterator.go:50	0x1001c5688		f9401fe0		MOVD 56(RSP), R0
  iterator.go:50	0x1001c568c		f94023e1		MOVD 64(RSP), R1
  iterator.go:50	0x1001c5690		f85f83fd		MOVD -8(RSP), R29
  iterator.go:50	0x1001c5694		f84507fe		MOVD.P 80(RSP), R30
  iterator.go:50	0x1001c5698		d65f03c0		RET
  iterator.go:42	0x1001c569c		a90087e0		STP (R0, R1), 8(RSP)
  iterator.go:42	0x1001c56a0		a9018fe2		STP (R2, R3), 24(RSP)
  iterator.go:42	0x1001c56a4		f90017e4		MOVD R4, 40(RSP)
  iterator.go:42	0x1001c56a8		aa1e03e3		MOVD R30, R3
  iterator.go:42	0x1001c56ac		97fb05b9		CALL runtime.morestack_noctxt.abi0(SB)
  iterator.go:42	0x1001c56b0		a94087e0		LDP 8(RSP), (R0, R1)
  iterator.go:42	0x1001c56b4		a9418fe2		LDP 24(RSP), (R2, R3)
  iterator.go:42	0x1001c56b8		f94017e4		MOVD 40(RSP), R4
  iterator.go:42	0x1001c56bc		17ffffbd		JMP github.com/MontFerret/ferret/v2/pkg/runtime.ForEachIter(SB)

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.lazy(SB) $scratch/w/G/pkg/x2fbench/candidate_test.go
  candidate_test.go:14	0x100633f00		f9400b90		MOVD 16(R28), R16
  candidate_test.go:14	0x100633f04		eb3063ff		CMP R16, RSP
  candidate_test.go:14	0x100633f08		540002a9		BLS 21(PC)
  candidate_test.go:14	0x100633f0c		f81c0ffe		MOVD.W R30, -64(RSP)
  candidate_test.go:14	0x100633f10		f81f83fd		MOVD R29, -8(RSP)
  candidate_test.go:14	0x100633f14		d10023fd		SUB $8, RSP, R29
  candidate_test.go:14	0x100633f18		f90027e0		MOVD R0, 72(RSP)
  candidate_test.go:14	0x100633f1c		f9002be1		MOVD R1, 80(RSP)
  candidate_test.go:14	0x100633f20		f9002fe2		MOVD R2, 88(RSP)
  candidate_test.go:14	0x100633f24		f90033e3		MOVD R3, 96(RSP)
  lazy.go:12		0x100633f28		90003766		ADRP 7258112(PC), R6
  lazy.go:12		0x100633f2c		910280c6		ADD $160, R6, R6
  lazy.go:12		0x100633f30		aa0303e4		MOVD R3, R4
  lazy.go:12		0x100633f34		d0004665		ADRP 9232384(PC), R5
  lazy.go:12		0x100633f38		910600a5		ADD $384, R5, R5
  lazy.go:12		0x100633f3c		aa0203e3		MOVD R2, R3
  lazy.go:12		0x100633f40		aa0103e2		MOVD R1, R2
  lazy.go:12		0x100633f44		aa0003e1		MOVD R0, R1
  lazy.go:12		0x100633f48		aa0603e0		MOVD R6, R0
  lazy.go:12		0x100633f4c		94000d85		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.AcquirePrivate[go.shape.*uint8](SB)
  candidate_test.go:15	0x100633f50		f85f83fd		MOVD -8(RSP), R29
  candidate_test.go:15	0x100633f54		f84407fe		MOVD.P 64(RSP), R30
  candidate_test.go:15	0x100633f58		d65f03c0		RET
  candidate_test.go:14	0x100633f5c		a90087e0		STP (R0, R1), 8(RSP)
  candidate_test.go:14	0x100633f60		a9018fe2		STP (R2, R3), 24(RSP)
  candidate_test.go:14	0x100633f64		aa1e03e3		MOVD R30, R3
  candidate_test.go:14	0x100633f68		97e94b8a		CALL runtime.morestack_noctxt.abi0(SB)
  candidate_test.go:14	0x100633f6c		a94087e0		LDP 8(RSP), (R0, R1)
  candidate_test.go:14	0x100633f70		a9418fe2		LDP 24(RSP), (R2, R3)
  candidate_test.go:14	0x100633f74		17ffffe3		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.lazy(SB)
  candidate_test.go:14	0x100633f78		00000000		?
  candidate_test.go:14	0x100633f7c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.sourceTable.Iterate(SB) $scratch/w/G/pkg/x2fbench/private_test.go
  private_test.go:50	0x100634be0		f9400b90		MOVD 16(R28), R16
  private_test.go:50	0x100634be4		eb3063ff		CMP R16, RSP
  private_test.go:50	0x100634be8		54000709		BLS 56(PC)
  private_test.go:50	0x100634bec		f81b0ffe		MOVD.W R30, -80(RSP)
  private_test.go:50	0x100634bf0		f81f83fd		MOVD R29, -8(RSP)
  private_test.go:50	0x100634bf4		d10023fd		SUB $8, RSP, R29
  private_test.go:55	0x100634bf8		f9003be3		MOVD R3, 112(RSP)
  private_test.go:55	0x100634bfc		f90037e2		MOVD R2, 104(RSP)
  private_test.go:55	0x100634c00		f9001fe1		MOVD R1, 56(RSP)
  private_test.go:55	0x100634c04		3900dfe0		MOVB R0, 55(RSP)
  private_test.go:54	0x100634c08		b27b03e0		ORR $32, ZR, R0
  private_test.go:54	0x100634c0c		b0004281		ADRP 8720384(PC), R1
  private_test.go:54	0x100634c10		91220021		ADD $2176, R1, R1
  private_test.go:54	0x100634c14		b24003e2		ORR $1, ZR, R2
  private_test.go:54	0x100634c18		97e79b56		CALL runtime.mallocgcSmallScanNoHeaderSC4(SB)
  private_test.go:54	0x100634c1c		f94037e3		MOVD 104(RSP), R3
  private_test.go:54	0x100634c20		f9000003		MOVD R3, (R0)
  private_test.go:54	0x100634c24		b0004c3b		ADRP 9981952(PC), R27
  private_test.go:54	0x100634c28		b94b8364		MOVWU 2944(R27), R4
  private_test.go:54	0x100634c2c		35000064		CBNZW R4, 3(PC)
  private_test.go:54	0x100634c30		f9403be1		MOVD 112(RSP), R1
  private_test.go:54	0x100634c34		14000004		JMP 4(PC)
  private_test.go:54	0x100634c38		97e94fe2		CALL runtime.gcWriteBarrier1(SB)
  private_test.go:54	0x100634c3c		f9403be1		MOVD 112(RSP), R1
  private_test.go:54	0x100634c40		f9000321		MOVD R1, (R25)
  private_test.go:54	0x100634c44		f9000401		MOVD R1, 8(R0)
  private_test.go:54	0x100634c48		f9401fe4		MOVD 56(RSP), R4
  private_test.go:54	0x100634c4c		f9000804		MOVD R4, 16(R0)
  private_test.go:55	0x100634c50		3940dfe2		MOVBU 55(RSP), R2
  private_test.go:55	0x100634c54		36000202		TBZ $0, R2, 16(PC)
  private_test.go:54	0x100634c58		f90023e0		MOVD R0, 64(RSP)
  private_test.go:56	0x100634c5c		aa0303e0		MOVD R3, R0
  private_test.go:56	0x100634c60		97fffc8c		CALL github.com/MontFerret/ferret/v2/pkg/x2fbench.private(SB)
  private_test.go:57	0x100634c64		b5000282		CBNZ R2, 20(PC)
  private_test.go:60	0x100634c68		b0004c3b		ADRP 9981952(PC), R27
  private_test.go:60	0x100634c6c		b94b8364		MOVWU 2944(R27), R4
  private_test.go:60	0x100634c70		35000064		CBNZW R4, 3(PC)
  private_test.go:60	0x100634c74		f94023e1		MOVD 64(RSP), R1
  private_test.go:60	0x100634c78		14000005		JMP 5(PC)
  private_test.go:60	0x100634c7c		f94023e1		MOVD 64(RSP), R1
  private_test.go:60	0x100634c80		f9400c24		MOVD 24(R1), R4
  private_test.go:60	0x100634c84		97e94fd3		CALL runtime.gcWriteBarrier2(SB)
  private_test.go:60	0x100634c88		a9001320		STP (R0, R4), (R25)
  private_test.go:60	0x100634c8c		f9000c20		MOVD R0, 24(R1)
  private_test.go:62	0x100634c90		aa0103e0		MOVD R1, R0
  private_test.go:62	0x100634c94		aa0003e1		MOVD R0, R1
  private_test.go:62	0x100634c98		aa1f03e2		MOVD ZR, R2
  private_test.go:62	0x100634c9c		aa1f03e3		MOVD ZR, R3
  private_test.go:62	0x100634ca0		f0004580		ADRP 9121792(PC), R0
  private_test.go:62	0x100634ca4		913f0000		ADD $4032, R0, R0
  private_test.go:62	0x100634ca8		f85f83fd		MOVD -8(RSP), R29
  private_test.go:62	0x100634cac		f84507fe		MOVD.P 80(RSP), R30
  private_test.go:62	0x100634cb0		d65f03c0		RET
  private_test.go:58	0x100634cb4		aa1f03e0		MOVD ZR, R0
  private_test.go:58	0x100634cb8		aa1f03e1		MOVD ZR, R1
  private_test.go:58	0x100634cbc		f85f83fd		MOVD -8(RSP), R29
  private_test.go:58	0x100634cc0		f84507fe		MOVD.P 80(RSP), R30
  private_test.go:58	0x100634cc4		d65f03c0		RET
  private_test.go:50	0x100634cc8		390023e0		MOVB R0, 8(RSP)
  private_test.go:50	0x100634ccc		a9010be1		STP (R1, R2), 16(RSP)
  private_test.go:50	0x100634cd0		f90013e3		MOVD R3, 32(RSP)
  private_test.go:50	0x100634cd4		aa1e03e3		MOVD R30, R3
  private_test.go:50	0x100634cd8		97e9482e		CALL runtime.morestack_noctxt.abi0(SB)
  private_test.go:50	0x100634cdc		394023e0		MOVBU 8(RSP), R0
  private_test.go:50	0x100634ce0		a9410be1		LDP 16(RSP), (R1, R2)
  private_test.go:50	0x100634ce4		f94013e3		MOVD 32(RSP), R3
  private_test.go:50	0x100634ce8		17ffffbe		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.sourceTable.Iterate(SB)
  private_test.go:50	0x100634cec		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.(*cursor).Next(SB) $scratch/w/G/pkg/x2fbench/private_test.go
  private_test.go:65	0x100634cf0		f9400b90		MOVD 16(R28), R16
  private_test.go:65	0x100634cf4		eb3063ff		CMP R16, RSP
  private_test.go:65	0x100634cf8		54000969		BLS 75(PC)
  private_test.go:65	0x100634cfc		f81c0ffe		MOVD.W R30, -64(RSP)
  private_test.go:65	0x100634d00		f81f83fd		MOVD R29, -8(RSP)
  private_test.go:65	0x100634d04		d10023fd		SUB $8, RSP, R29
  private_test.go:65	0x100634d08		f9002be1		MOVD R1, 80(RSP)
  private_test.go:65	0x100634d0c		f9002fe2		MOVD R2, 88(RSP)
  private_test.go:69	0x100634d10		a9411c06		LDP 16(R0), (R6, R7)
  private_test.go:69	0x100634d14		b4000646		CBZ R6, 50(PC)
  private_test.go:69	0x100634d18		f90027e0		MOVD R0, 72(RSP)
  private_test.go:72	0x100634d1c		b5000247		CBNZ R7, 18(PC)
  private_test.go:73	0x100634d20		a9401000		LDP (R0), (R0, R4)
  private_test.go:73	0x100634d24		aa0203e3		MOVD R2, R3
  private_test.go:73	0x100634d28		aa0103e2		MOVD R1, R2
  private_test.go:73	0x100634d2c		aa0403e1		MOVD R4, R1
  private_test.go:73	0x100634d30		97fffc74		CALL github.com/MontFerret/ferret/v2/pkg/x2fbench.lazy(SB)
  private_test.go:74	0x100634d34		b5000421		CBNZ R1, 33(PC)
  private_test.go:77	0x100634d38		b0004c3b		ADRP 9981952(PC), R27
  private_test.go:77	0x100634d3c		b94b8362		MOVWU 2944(R27), R2
  private_test.go:77	0x100634d40		35000062		CBNZW R2, 3(PC)
  private_test.go:77	0x100634d44		f94027e2		MOVD 72(RSP), R2
  private_test.go:77	0x100634d48		14000005		JMP 5(PC)
  private_test.go:77	0x100634d4c		f94027e2		MOVD 72(RSP), R2
  private_test.go:77	0x100634d50		f9400c43		MOVD 24(R2), R3
  private_test.go:77	0x100634d54		97e94f9f		CALL runtime.gcWriteBarrier2(SB)
  private_test.go:77	0x100634d58		a9000f20		STP (R0, R3), (R25)
  private_test.go:77	0x100634d5c		f9000c40		MOVD R0, 24(R2)
  private_test.go:79	0x100634d60		aa0203e0		MOVD R2, R0
  private_test.go:79	0x100634d64		a9410c02		LDP 16(R0), (R2, R3)
  private_test.go:79	0x100634d68		39400063		MOVBU (R3), R3
  private_test.go:79	0x100634d6c		36000503		TBZ $0, R3, 40(PC)
  private_test.go:82	0x100634d70		d1000441		SUB $1, R2, R1
  private_test.go:82	0x100634d74		f9000801		MOVD R1, 16(R0)
  private_test.go:86	0x100634d78		aa0103e0		MOVD R1, R0
  private_test.go:86	0x100634d7c		97e92809		CALL runtime.convT64(SB)
  private_test.go:86	0x100634d80		f9001be0		MOVD R0, 48(RSP)
  private_test.go:86	0x100634d84		f94027e1		MOVD 72(RSP), R1
  private_test.go:86	0x100634d88		f9400820		MOVD 16(R1), R0
  private_test.go:86	0x100634d8c		97e92805		CALL runtime.convT64(SB)
  private_test.go:86	0x100634d90		f9401be1		MOVD 48(RSP), R1
  private_test.go:86	0x100634d94		f00045a2		ADRP 9138176(PC), R2
  private_test.go:86	0x100634d98		912b8042		ADD $2784, R2, R2
  private_test.go:86	0x100634d9c		aa0003e3		MOVD R0, R3
  private_test.go:86	0x100634da0		aa1f03e4		MOVD ZR, R4
  private_test.go:86	0x100634da4		aa1f03e5		MOVD ZR, R5
  private_test.go:86	0x100634da8		aa0203e0		MOVD R2, R0
  private_test.go:86	0x100634dac		f85f83fd		MOVD -8(RSP), R29
  private_test.go:86	0x100634db0		f84407fe		MOVD.P 64(RSP), R30
  private_test.go:86	0x100634db4		d65f03c0		RET
  private_test.go:75	0x100634db8		aa1f03e0		MOVD ZR, R0
  private_test.go:75	0x100634dbc		aa1f03e3		MOVD ZR, R3
  private_test.go:75	0x100634dc0		aa0103e4		MOVD R1, R4
  private_test.go:75	0x100634dc4		aa0203e5		MOVD R2, R5
  private_test.go:75	0x100634dc8		aa1f03e1		MOVD ZR, R1
  private_test.go:75	0x100634dcc		aa1f03e2		MOVD ZR, R2
  private_test.go:75	0x100634dd0		f85f83fd		MOVD -8(RSP), R29
  private_test.go:75	0x100634dd4		f84407fe		MOVD.P 64(RSP), R30
  private_test.go:75	0x100634dd8		d65f03c0		RET
  private_test.go:70	0x100634ddc		f000491b		ADRP 9580544(PC), R27
  private_test.go:70	0x100634de0		913b037b		ADD $3776, R27, R27
  private_test.go:70	0x100634de4		a9401764		LDP (R27), (R4, R5)
  private_test.go:70	0x100634de8		f000491b		ADRP 9580544(PC), R27
  private_test.go:70	0x100634dec		f9450363		MOVD 2560(R27), R3
  private_test.go:70	0x100634df0		f00045a0		ADRP 9138176(PC), R0
  private_test.go:70	0x100634df4		912d0000		ADD $2880, R0, R0
  private_test.go:70	0x100634df8		aa0303e1		MOVD R3, R1
  private_test.go:70	0x100634dfc		aa0003e2		MOVD R0, R2
  private_test.go:70	0x100634e00		f85f83fd		MOVD -8(RSP), R29
  private_test.go:70	0x100634e04		f84407fe		MOVD.P 64(RSP), R30
  private_test.go:70	0x100634e08		d65f03c0		RET
  private_test.go:80	0x100634e0c		d0003fe0		ADRP 8380416(PC), R0
  private_test.go:80	0x100634e10		9127a000		ADD $2536, R0, R0
  private_test.go:80	0x100634e14		90003741		ADRP 7241728(PC), R1
  private_test.go:80	0x100634e18		91194021		ADD $1616, R1, R1
  private_test.go:80	0x100634e1c		97e93179		CALL runtime.gopanic(SB)
  private_test.go:80	0x100634e20		d503201f		NOOP
  private_test.go:65	0x100634e24		a90087e0		STP (R0, R1), 8(RSP)
  private_test.go:65	0x100634e28		f9000fe2		MOVD R2, 24(RSP)
  private_test.go:65	0x100634e2c		aa1e03e3		MOVD R30, R3
  private_test.go:65	0x100634e30		97e947d8		CALL runtime.morestack_noctxt.abi0(SB)
  private_test.go:65	0x100634e34		a94087e0		LDP 8(RSP), (R0, R1)
  private_test.go:65	0x100634e38		f9400fe2		MOVD 24(RSP), R2
  private_test.go:65	0x100634e3c		17ffffad		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.(*cursor).Next(SB)

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor(SB) $scratch/w/G/pkg/x2fbench/private_test.go
  private_test.go:136	0x100635170		f9400b90		MOVD 16(R28), R16
  private_test.go:136	0x100635174		d10c03f1		SUB $768, RSP, R17
  private_test.go:136	0x100635178		eb10023f		CMP R16, R17
  private_test.go:136	0x10063517c		54000b89		BLS 92(PC)
  private_test.go:136	0x100635180		d10e03f4		SUB $896, RSP, R20
  private_test.go:136	0x100635184		a93ffa9d		STP (R29, R30), -8(R20)
  private_test.go:136	0x100635188		9100029f		MOVD R20, RSP
  private_test.go:136	0x10063518c		d10023fd		SUB $8, RSP, R29
  private_test.go:137	0x100635190		f901c7e0		MOVD R0, 904(RSP)
  private_test.go:147	0x100635194		9100e3e1		ADD $56, RSP, R1
  private_test.go:147	0x100635198		f00037a2		ADRP 7303168(PC), R2
  private_test.go:147	0x10063519c		91198042		ADD $1632, R2, R2
  private_test.go:147	0x1006351a0		d2800158		MOVD $10, R24
  private_test.go:147	0x1006351a4		acc14450		FLDPQ.P 32(R2), (F16, F17)
  private_test.go:147	0x1006351a8		ac814430		FSTPQ.P (F16, F17), 32(R1)
  private_test.go:147	0x1006351ac		acc14450		FLDPQ.P 32(R2), (F16, F17)
  private_test.go:147	0x1006351b0		ac814430		FSTPQ.P (F16, F17), 32(R1)
  private_test.go:147	0x1006351b4		d1000718		SUB $1, R24, R24
  private_test.go:147	0x1006351b8		b5ffff78		CBNZ R24, -5(PC)
  private_test.go:147	0x1006351bc		ad404450		FLDPQ (R2), (F16, F17)
  private_test.go:147	0x1006351c0		ad004430		FSTPQ (F16, F17), (R1)
  private_test.go:147	0x1006351c4		f9401059		MOVD 32(R2), R25
  private_test.go:147	0x1006351c8		f9001039		MOVD R25, 32(R1)
  private_test.go:137	0x1006351cc		9100e3e1		ADD $56, RSP, R1
  private_test.go:137	0x1006351d0		aa1f03e2		MOVD ZR, R2
  private_test.go:137	0x1006351d4		1400000b		JMP 11(PC)
  private_test.go:149	0x1006351d8		f9000404		MOVD R4, 8(R0)
  private_test.go:149	0x1006351dc		a9400881		LDP (R4), (R1, R2)
  private_test.go:149	0x1006351e0		aa0003e3		MOVD R0, R3
  private_test.go:149	0x1006351e4		f941c7e0		MOVD 904(RSP), R0
  private_test.go:149	0x1006351e8		97eb38b2		CALL testing.(*B).Run(SB)
  private_test.go:137	0x1006351ec		f941b7e4		MOVD 872(RSP), R4
  private_test.go:137	0x1006351f0		91022081		ADD $136, R4, R1
  private_test.go:137	0x1006351f4		f9401be4		MOVD 48(RSP), R4
  private_test.go:137	0x1006351f8		91000482		ADD $1, R4, R2
  private_test.go:149	0x1006351fc		f941c7e0		MOVD 904(RSP), R0
  private_test.go:137	0x100635200		f100145f		CMP $5, R2
  private_test.go:137	0x100635204		540006ea		BGE 55(PC)
  private_test.go:137	0x100635208		f9001be2		MOVD R2, 48(RSP)
  private_test.go:137	0x10063520c		f901b7e1		MOVD R1, 872(RSP)
  private_test.go:137	0x100635210		910b83e2		ADD $736, RSP, R2
  private_test.go:137	0x100635214		ad404430		FLDPQ (R1), (F16, F17)
  private_test.go:137	0x100635218		ad004450		FSTPQ (F16, F17), (R2)
  private_test.go:137	0x10063521c		ad414430		FLDPQ 32(R1), (F16, F17)
  private_test.go:137	0x100635220		ad014450		FSTPQ (F16, F17), 32(R2)
  private_test.go:137	0x100635224		ad424430		FLDPQ 64(R1), (F16, F17)
  private_test.go:137	0x100635228		ad024450		FSTPQ (F16, F17), 64(R2)
  private_test.go:137	0x10063522c		ad434430		FLDPQ 96(R1), (F16, F17)
  private_test.go:137	0x100635230		ad034450		FSTPQ (F16, F17), 96(R2)
  private_test.go:137	0x100635234		f9404039		MOVD 128(R1), R25
  private_test.go:137	0x100635238		f9004059		MOVD R25, 128(R2)
  private_test.go:137	0x10063523c		90003d80		ADRP 8060928(PC), R0
  private_test.go:137	0x100635240		9137a000		ADD $3560, R0, R0
  private_test.go:137	0x100635244		97e795bf		CALL runtime.newobject(SB)
  private_test.go:137	0x100635248		f901bbe0		MOVD R0, 880(RSP)
  private_test.go:137	0x10063524c		90004c3b		ADRP 9977856(PC), R27
  private_test.go:137	0x100635250		b94b8361		MOVWU 2944(R27), R1
  private_test.go:137	0x100635254		340000e1		CBZW R1, 7(PC)
  private_test.go:137	0x100635258		aa0003e1		MOVD R0, R1
  private_test.go:137	0x10063525c		910b83e2		ADD $736, RSP, R2
  private_test.go:137	0x100635260		90003d80		ADRP 8060928(PC), R0
  private_test.go:137	0x100635264		9137a000		ADD $3560, R0, R0
  private_test.go:137	0x100635268		97e7a542		CALL runtime.wbMove(SB)
  private_test.go:137	0x10063526c		f941bbe0		MOVD 880(RSP), R0
  private_test.go:137	0x100635270		910b83e3		ADD $736, RSP, R3
  private_test.go:137	0x100635274		ad404470		FLDPQ (R3), (F16, F17)
  private_test.go:137	0x100635278		ad004410		FSTPQ (F16, F17), (R0)
  private_test.go:137	0x10063527c		ad414470		FLDPQ 32(R3), (F16, F17)
  private_test.go:137	0x100635280		ad014410		FSTPQ (F16, F17), 32(R0)
  private_test.go:137	0x100635284		ad424470		FLDPQ 64(R3), (F16, F17)
  private_test.go:137	0x100635288		ad024410		FSTPQ (F16, F17), 64(R0)
  private_test.go:137	0x10063528c		ad434470		FLDPQ 96(R3), (F16, F17)
  private_test.go:137	0x100635290		ad034410		FSTPQ (F16, F17), 96(R0)
  private_test.go:137	0x100635294		f9404079		MOVD 128(R3), R25
  private_test.go:137	0x100635298		f9004019		MOVD R25, 128(R0)
  private_test.go:149	0x10063529c		b27c03e0		ORR $16, ZR, R0
  private_test.go:149	0x1006352a0		b0004101		ADRP 8523776(PC), R1
  private_test.go:149	0x1006352a4		91196021		ADD $1624, R1, R1
  private_test.go:149	0x1006352a8		b24003e2		ORR $1, ZR, R2
  private_test.go:149	0x1006352ac		97e797e5		CALL runtime.mallocgcSmallScanNoHeaderSC2(SB)
  private_test.go:149	0x1006352b0		b0000003		ADRP 4096(PC), R3
  private_test.go:149	0x1006352b4		910e8063		ADD $928, R3, R3
  private_test.go:149	0x1006352b8		f9000003		MOVD R3, (R0)
  private_test.go:149	0x1006352bc		90004c3b		ADRP 9977856(PC), R27
  private_test.go:149	0x1006352c0		b94b8363		MOVWU 2944(R27), R3
  private_test.go:149	0x1006352c4		35000063		CBNZW R3, 3(PC)
  private_test.go:149	0x1006352c8		f941bbe4		MOVD 880(RSP), R4
  private_test.go:149	0x1006352cc		17ffffc3		JMP -61(PC)
  private_test.go:149	0x1006352d0		97e94e3c		CALL runtime.gcWriteBarrier1(SB)
  private_test.go:149	0x1006352d4		f941bbe4		MOVD 880(RSP), R4
  private_test.go:149	0x1006352d8		f9000324		MOVD R4, (R25)
  private_test.go:149	0x1006352dc		17ffffbf		JMP -65(PC)
  private_test.go:166	0x1006352e0		a97ffbfd		LDP -8(RSP), (R29, R30)
  private_test.go:166	0x1006352e4		910e03ff		ADD $896, RSP, RSP
  private_test.go:166	0x1006352e8		d65f03c0		RET
  private_test.go:136	0x1006352ec		f90007e0		MOVD R0, 8(RSP)
  private_test.go:136	0x1006352f0		aa1e03e3		MOVD R30, R3
  private_test.go:136	0x1006352f4		97e946a7		CALL runtime.morestack_noctxt.abi0(SB)
  private_test.go:136	0x1006352f8		f94007e0		MOVD 8(RSP), R0
  private_test.go:136	0x1006352fc		17ffff9d		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor(SB)

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor.func1(SB) $scratch/w/G/pkg/x2fbench/private_test.go
  private_test.go:149	0x1006363a0		f9400b90		MOVD 16(R28), R16
  private_test.go:149	0x1006363a4		d100c3f1		SUB $48, RSP, R17
  private_test.go:149	0x1006363a8		eb10023f		CMP R16, R17
  private_test.go:149	0x1006363ac		54000c29		BLS 97(PC)
  private_test.go:149	0x1006363b0		f8150ffe		MOVD.W R30, -176(RSP)
  private_test.go:149	0x1006363b4		f81f83fd		MOVD R29, -8(RSP)
  private_test.go:149	0x1006363b8		d10023fd		SUB $8, RSP, R29
  private_test.go:149	0x1006363bc		f90053ff		MOVD ZR, 160(RSP)
  private_test.go:154	0x1006363c0		f9005fe0		MOVD R0, 184(RSP)
  private_test.go:149	0x1006363c4		3900dfff		MOVB ZR, 55(RSP)
  private_test.go:149	0x1006363c8		f9400743		MOVD 8(R26), R3
  private_test.go:149	0x1006363cc		f9004fe3		MOVD R3, 152(RSP)
  private_test.go:150	0x1006363d0		d503201f		NOOP
  x2f_test.go:9		0x1006363d4		d503201f		NOOP
  acquisition.go:56	0x1006363d8		d503201f		NOOP
  boundary.go:105	0x1006363dc		b27c07e0		ORR $48, ZR, R0
  boundary.go:105	0x1006363e0		b00043a1		ADRP 8867840(PC), R1
  boundary.go:105	0x1006363e4		910ee021		ADD $952, R1, R1
  boundary.go:105	0x1006363e8		b24003e2		ORR $1, ZR, R2
  boundary.go:105	0x1006363ec		97e79635		CALL runtime.mallocgcSmallScanNoHeaderSC5(SB)
  boundary.go:105	0x1006363f0		f90027e0		MOVD R0, 72(RSP)
  boundary.go:105	0x1006363f4		d00045a3		ADRP 9134080(PC), R3
  boundary.go:105	0x1006363f8		912ce063		ADD $2872, R3, R3
  boundary.go:105	0x1006363fc		f0004c04		ADRP 9973760(PC), R4
  boundary.go:105	0x100636400		91180084		ADD $1536, R4, R4
  boundary.go:105	0x100636404		a9001003		STP (R3, R4), (R0)
  boundary.go:105	0x100636408		b27803e3		ORR $256, ZR, R3
  boundary.go:105	0x10063640c		f9000c03		MOVD R3, 24(R0)
  acquisition.go:57	0x100636410		d0ffeca3		ADRP -2531328(PC), R3
  acquisition.go:57	0x100636414		91010063		ADD $64, R3, R3
  acquisition.go:57	0x100636418		a90883e3		STP (R3, R0), 136(RSP)
  private_test.go:151	0x10063641c		90000003		ADRP 0(PC), R3
  private_test.go:151	0x100636420		9115c063		ADD $1392, R3, R3
  private_test.go:151	0x100636424		910223e4		ADD $136, RSP, R4
  private_test.go:151	0x100636428		a90793e3		STP (R3, R4), 120(RSP)
  private_test.go:151	0x10063642c		9101e3e3		ADD $120, RSP, R3
  private_test.go:151	0x100636430		f90053e3		MOVD R3, 160(RSP)
  private_test.go:151	0x100636434		b24003e3		ORR $1, ZR, R3
  private_test.go:151	0x100636438		3900dfe3		MOVB R3, 55(RSP)
  private_test.go:152	0x10063643c		3900e3ff		MOVB ZR, 56(RSP)
  private_test.go:152	0x100636440		f90023ff		MOVD ZR, 64(RSP)
  private_test.go:152	0x100636444		f9404fe3		MOVD 152(RSP), R3
  private_test.go:152	0x100636448		39404064		MOVBU 16(R3), R4
  private_test.go:152	0x10063644c		3900e3e4		MOVB R4, 56(RSP)
  private_test.go:152	0x100636450		f9400c63		MOVD 24(R3), R3
  private_test.go:152	0x100636454		f90023e3		MOVD R3, 64(RSP)
  private_test.go:152	0x100636458		b0004260		ADRP 8704000(PC), R0
  private_test.go:152	0x10063645c		91216000		ADD $2136, R0, R0
  private_test.go:152	0x100636460		9100e3e1		ADD $56, RSP, R1
  private_test.go:152	0x100636464		97e7827f		CALL runtime.convTnoptr(SB)
  private_test.go:152	0x100636468		f90033e0		MOVD R0, 96(RSP)
  private_test.go:153	0x10063646c		90000003		ADRP 0(PC), R3
  private_test.go:153	0x100636470		91154063		ADD $1360, R3, R3
  private_test.go:153	0x100636474		f9404fe4		MOVD 152(RSP), R4
  private_test.go:153	0x100636478		a90693e3		STP (R3, R4), 104(RSP)
  benchmark.go:193	0x10063647c		b24003e3		ORR $1, ZR, R3
  benchmark.go:193	0x100636480		f9405fe4		MOVD 184(RSP), R4
  benchmark.go:193	0x100636484		39094883		MOVB R3, 594(R4)
  private_test.go:154	0x100636488		14000003		JMP 3(PC)
  private_test.go:159	0x10063648c		f94033e0		MOVD 96(RSP), R0
  benchmark.go:515	0x100636490		f9405fe4		MOVD 184(RSP), R4
  benchmark.go:515	0x100636494		910ae09b		ADD $696, R4, R27
  benchmark.go:515	0x100636498		a9401b65		LDP (R27), (R5, R6)
  benchmark.go:515	0x10063649c		eb0600bf		CMP R6, R5
  benchmark.go:515	0x1006364a0		540000a9		BLS 5(PC)
  benchmark.go:516	0x1006364a4		910004c5		ADD $1, R6, R5
  benchmark.go:516	0x1006364a8		f9016085		MOVD R5, 704(R4)
  benchmark.go:516	0x1006364ac		b24003e1		ORR $1, ZR, R1
  private_test.go:155	0x1006364b0		14000006		JMP 6(PC)
  benchmark.go:519	0x1006364b4		aa0403e0		MOVD R4, R0
  benchmark.go:519	0x1006364b8		97eb2e12		CALL testing.(*B).loopSlowPath(SB)
  benchmark.go:515	0x1006364bc		f9405fe4		MOVD 184(RSP), R4
  private_test.go:155	0x1006364c0		aa0003e1		MOVD R0, R1
  private_test.go:159	0x1006364c4		f94033e0		MOVD 96(RSP), R0
  private_test.go:155	0x1006364c8		36000181		TBZ $0, R1, 12(PC)
  private_test.go:159	0x1006364cc		f94027e1		MOVD 72(RSP), R1
  private_test.go:159	0x1006364d0		b0004582		ADRP 9113600(PC), R2
  private_test.go:159	0x1006364d4		913e8042		ADD $4000, R2, R2
  private_test.go:159	0x1006364d8		aa0003e3		MOVD R0, R3
  private_test.go:159	0x1006364dc		9101a3e4		ADD $104, RSP, R4
  private_test.go:159	0x1006364e0		d00045a0		ADRP 9134080(PC), R0
  private_test.go:159	0x1006364e4		912ea000		ADD $2984, R0, R0
  private_test.go:159	0x1006364e8		97ee3bc6		CALL github.com/MontFerret/ferret/v2/pkg/runtime.ForEach(SB)
  private_test.go:159	0x1006364ec		a90507e0		STP (R0, R1), 80(RSP)
  common_test.go:196	0x1006364f0		b4fffce0		CBZ R0, -25(PC)
  common_test.go:196	0x1006364f4		14000008		JMP 8(PC)
  private_test.go:164	0x1006364f8		3900dfff		MOVB ZR, 55(RSP)
  private_test.go:164	0x1006364fc		f94053fa		MOVD 160(RSP), R26
  private_test.go:164	0x100636500		f9400340		MOVD (R26), R0
  private_test.go:164	0x100636504		d63f0000		CALL (R0)
  private_test.go:164	0x100636508		f85f83fd		MOVD -8(RSP), R29
  private_test.go:164	0x10063650c		f84b07fe		MOVD.P 176(RSP), R30
  private_test.go:164	0x100636510		d65f03c0		RET
  common_test.go:197	0x100636514		f9400400		MOVD 8(R0), R0
  common_test.go:197	0x100636518		97e92bba		CALL runtime.gopanic(SB)
  common_test.go:197	0x10063651c		d503201f		NOOP
  common_test.go:197	0x100636520		97e83e28		CALL runtime.deferreturn(SB)
  common_test.go:197	0x100636524		f85f83fd		MOVD -8(RSP), R29
  common_test.go:197	0x100636528		f84b07fe		MOVD.P 176(RSP), R30
  common_test.go:197	0x10063652c		d65f03c0		RET
  private_test.go:149	0x100636530		f90007e0		MOVD R0, 8(RSP)
  private_test.go:149	0x100636534		aa1e03e3		MOVD R30, R3
  private_test.go:149	0x100636538		97e941f6		CALL runtime.morestack.abi0(SB)
  private_test.go:149	0x10063653c		f94007e0		MOVD 8(RSP), R0
  private_test.go:149	0x100636540		17ffff98		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor.func1(SB)
  private_test.go:149	0x100636544		00000000		?
  private_test.go:149	0x100636548		00000000		?
  private_test.go:149	0x10063654c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor.func1.2(SB) $scratch/w/G/pkg/x2fbench/private_test.go
  private_test.go:153	0x100636550		f9400743		MOVD 8(R26), R3
  private_test.go:153	0x100636554		39404463		MOVBU 17(R3), R3
  private_test.go:153	0x100636558		d2400060		EOR $1, R3, R0
  private_test.go:153	0x10063655c		aa1f03e1		MOVD ZR, R1
  private_test.go:153	0x100636560		aa1f03e2		MOVD ZR, R2
  private_test.go:153	0x100636564		d65f03c0		RET
  private_test.go:153	0x100636568		00000000		?
  private_test.go:153	0x10063656c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor.func1.1(SB) $scratch/w/G/pkg/x2fbench/private_test.go
  private_test.go:151	0x100636570		f9400b90		MOVD 16(R28), R16
  private_test.go:151	0x100636574		eb3063ff		CMP R16, RSP
  private_test.go:151	0x100636578		540001c9		BLS 14(PC)
  private_test.go:151	0x10063657c		f81e0ffe		MOVD.W R30, -32(RSP)
  private_test.go:151	0x100636580		f81f83fd		MOVD R29, -8(RSP)
  private_test.go:151	0x100636584		d10023fd		SUB $8, RSP, R29
  private_test.go:151	0x100636588		f940075a		MOVD 8(R26), R26
  private_test.go:151	0x10063658c		f9400340		MOVD (R26), R0
  private_test.go:151	0x100636590		d63f0000		CALL (R0)
  common_test.go:196	0x100636594		b5000080		CBNZ R0, 4(PC)
  private_test.go:151	0x100636598		f85f83fd		MOVD -8(RSP), R29
  private_test.go:151	0x10063659c		f84207fe		MOVD.P 32(RSP), R30
  private_test.go:151	0x1006365a0		d65f03c0		RET
  common_test.go:197	0x1006365a4		f9400400		MOVD 8(R0), R0
  common_test.go:197	0x1006365a8		97e92b96		CALL runtime.gopanic(SB)
  common_test.go:197	0x1006365ac		d503201f		NOOP
  private_test.go:151	0x1006365b0		aa1e03e3		MOVD R30, R3
  private_test.go:151	0x1006365b4		97e941d7		CALL runtime.morestack.abi0(SB)
  private_test.go:151	0x1006365b8		17ffffee		JMP github.com/MontFerret/ferret/v2/pkg/x2fbench.BenchmarkCursor.func1.1(SB)
  private_test.go:151	0x1006365bc		00000000		?
