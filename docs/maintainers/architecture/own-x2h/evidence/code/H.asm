TEXT github.com/MontFerret/ferret/v2/pkg/internal/lifetime.lookup(SB) $scratch/w/H/pkg/internal/lifetime/boundary.go
  boundary.go:144	0x1001a3c40		f9400b90		MOVD 16(R28), R16
  boundary.go:144	0x1001a3c44		eb3063ff		CMP R16, RSP
  boundary.go:144	0x1001a3c48		540005a9		BLS 45(PC)
  boundary.go:144	0x1001a3c4c		f81d0ffe		MOVD.W R30, -48(RSP)
  boundary.go:144	0x1001a3c50		f81f83fd		MOVD R29, -8(RSP)
  boundary.go:144	0x1001a3c54		d10023fd		SUB $8, RSP, R29
  boundary.go:144	0x1001a3c58		f9001fe0		MOVD R0, 56(RSP)
  boundary.go:144	0x1001a3c5c		f90023e1		MOVD R1, 64(RSP)
  boundary.go:150	0x1001a3c60		b5000080		CBNZ R0, 4(PC)
  boundary.go:145	0x1001a3c64		aa1f03e0		MOVD ZR, R0
  boundary.go:145	0x1001a3c68		aa1f03e1		MOVD ZR, R1
  boundary.go:145	0x1001a3c6c		14000008		JMP 8(PC)
  boundary.go:154	0x1001a3c70		f9401803		MOVD 48(R0), R3
  boundary.go:154	0x1001a3c74		aa0103e0		MOVD R1, R0
  boundary.go:154	0x1001a3c78		f00064e1		ADRP 13234176(PC), R1
  boundary.go:154	0x1001a3c7c		9131c021		ADD $3184, R1, R1
  boundary.go:154	0x1001a3c80		d00070a2		ADRP 14770176(PC), R2
  boundary.go:154	0x1001a3c84		91180042		ADD $1536, R2, R2
  boundary.go:154	0x1001a3c88		d63f0060		CALL (R3)
  boundary.go:158	0x1001a3c8c		b40002e0		CBZ R0, 23(PC)
  boundary.go:158	0x1001a3c90		b9401002		MOVWU 16(R0), R2
  boundary.go:158	0x1001a3c94		d2953c83		MOVD $43492, R3
  boundary.go:158	0x1001a3c98		f2a2f883		MOVK $(6084<<16), R3
  boundary.go:158	0x1001a3c9c		6b03005f		CMPW R3, R2
  boundary.go:158	0x1001a3ca0		540000e1		BNE 7(PC)
  boundary.go:159	0x1001a3ca4		d0005f82		ADRP 12525568(PC), R2
  boundary.go:159	0x1001a3ca8		912a0042		ADD $2688, R2, R2
  boundary.go:159	0x1001a3cac		eb02001f		CMP R2, R0
  boundary.go:159	0x1001a3cb0		540001c1		BNE 14(PC)
  boundary.go:160	0x1001a3cb4		f9400c20		MOVD 24(R1), R0
  boundary.go:145	0x1001a3cb8		1400000e		JMP 14(PC)
  boundary.go:158	0x1001a3cbc		d2874083		MOVD $14852, R3
  boundary.go:158	0x1001a3cc0		f2a17b63		MOVK $(3035<<16), R3
  boundary.go:158	0x1001a3cc4		2b03005f		CMNW R3, R2
  boundary.go:158	0x1001a3cc8		54000101		BNE 8(PC)
  boundary.go:161	0x1001a3ccc		d0005f82		ADRP 12525568(PC), R2
  boundary.go:161	0x1001a3cd0		9131a042		ADD $3176, R2, R2
  boundary.go:161	0x1001a3cd4		eb02001f		CMP R2, R0
  boundary.go:161	0x1001a3cd8		54000081		BNE 4(PC)
  boundary.go:145	0x1001a3cdc		aa0103e0		MOVD R1, R0
  boundary.go:145	0x1001a3ce0		aa1f03e1		MOVD ZR, R1
  boundary.go:145	0x1001a3ce4		14000003		JMP 3(PC)
  boundary.go:145	0x1001a3ce8		aa1f03e0		MOVD ZR, R0
  boundary.go:145	0x1001a3cec		aa1f03e1		MOVD ZR, R1
  boundary.go:145	0x1001a3cf0		f85f83fd		MOVD -8(RSP), R29
  boundary.go:145	0x1001a3cf4		f84307fe		MOVD.P 48(RSP), R30
  boundary.go:145	0x1001a3cf8		d65f03c0		RET
  boundary.go:144	0x1001a3cfc		a90087e0		STP (R0, R1), 8(RSP)
  boundary.go:144	0x1001a3d00		aa1e03e3		MOVD R30, R3
  boundary.go:144	0x1001a3d04		97fb8c23		CALL runtime.morestack_noctxt.abi0(SB)
  boundary.go:144	0x1001a3d08		a94087e0		LDP 8(RSP), (R0, R1)
  boundary.go:144	0x1001a3d0c		17ffffcd		JMP github.com/MontFerret/ferret/v2/pkg/internal/lifetime.lookup(SB)

TEXT github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB) $scratch/w/H/pkg/internal/lifetime/boundary.go
  boundary.go:167	0x1001a3d10		f9400b90		MOVD 16(R28), R16
  boundary.go:167	0x1001a3d14		eb3063ff		CMP R16, RSP
  boundary.go:167	0x1001a3d18		54000ac9		BLS 86(PC)
  boundary.go:167	0x1001a3d1c		f81b0ffe		MOVD.W R30, -80(RSP)
  boundary.go:167	0x1001a3d20		f81f83fd		MOVD R29, -8(RSP)
  boundary.go:167	0x1001a3d24		d10023fd		SUB $8, RSP, R29
  boundary.go:150	0x1001a3d28		3901a3e2		MOVB R2, 104(RSP)
  boundary.go:150	0x1001a3d2c		f9002fe0		MOVD R0, 88(RSP)
  boundary.go:150	0x1001a3d30		f90033e1		MOVD R1, 96(RSP)
  boundary.go:150	0x1001a3d34		b5000080		CBNZ R0, 4(PC)
  boundary.go:168	0x1001a3d38		aa1f03e3		MOVD ZR, R3
  boundary.go:168	0x1001a3d3c		aa1f03e4		MOVD ZR, R4
  boundary.go:168	0x1001a3d40		1400000d		JMP 13(PC)
  boundary.go:154	0x1001a3d44		f9401803		MOVD 48(R0), R3
  boundary.go:154	0x1001a3d48		aa0103e0		MOVD R1, R0
  boundary.go:154	0x1001a3d4c		f00064e1		ADRP 13234176(PC), R1
  boundary.go:154	0x1001a3d50		9131c021		ADD $3184, R1, R1
  boundary.go:154	0x1001a3d54		d00070a2		ADRP 14770176(PC), R2
  boundary.go:154	0x1001a3d58		91180042		ADD $1536, R2, R2
  boundary.go:154	0x1001a3d5c		d63f0060		CALL (R3)
  boundary.go:169	0x1001a3d60		3941a3e2		MOVBU 104(RSP), R2
  boundary.go:168	0x1001a3d64		aa0003e3		MOVD R0, R3
  boundary.go:168	0x1001a3d68		aa0103e4		MOVD R1, R4
  boundary.go:172	0x1001a3d6c		f9402fe0		MOVD 88(RSP), R0
  boundary.go:172	0x1001a3d70		f94033e1		MOVD 96(RSP), R1
  boundary.go:158	0x1001a3d74		b40002e3		CBZ R3, 23(PC)
  boundary.go:158	0x1001a3d78		b9401065		MOVWU 16(R3), R5
  boundary.go:158	0x1001a3d7c		d2953c86		MOVD $43492, R6
  boundary.go:158	0x1001a3d80		f2a2f886		MOVK $(6084<<16), R6
  boundary.go:158	0x1001a3d84		6b0600bf		CMPW R6, R5
  boundary.go:158	0x1001a3d88		540000e1		BNE 7(PC)
  boundary.go:159	0x1001a3d8c		d0005f85		ADRP 12525568(PC), R5
  boundary.go:159	0x1001a3d90		912a00a5		ADD $2688, R5, R5
  boundary.go:159	0x1001a3d94		eb05007f		CMP R5, R3
  boundary.go:159	0x1001a3d98		540001c1		BNE 14(PC)
  boundary.go:160	0x1001a3d9c		f9400c83		MOVD 24(R4), R3
  boundary.go:168	0x1001a3da0		1400000e		JMP 14(PC)
  boundary.go:158	0x1001a3da4		d2874086		MOVD $14852, R6
  boundary.go:158	0x1001a3da8		f2a17b66		MOVK $(3035<<16), R6
  boundary.go:158	0x1001a3dac		2b0600bf		CMNW R6, R5
  boundary.go:158	0x1001a3db0		54000101		BNE 8(PC)
  boundary.go:161	0x1001a3db4		d0005f85		ADRP 12525568(PC), R5
  boundary.go:161	0x1001a3db8		9131a0a5		ADD $3176, R5, R5
  boundary.go:161	0x1001a3dbc		eb05007f		CMP R5, R3
  boundary.go:161	0x1001a3dc0		54000081		BNE 4(PC)
  boundary.go:168	0x1001a3dc4		aa0403e3		MOVD R4, R3
  boundary.go:168	0x1001a3dc8		aa1f03e4		MOVD ZR, R4
  boundary.go:168	0x1001a3dcc		14000003		JMP 3(PC)
  boundary.go:168	0x1001a3dd0		aa1f03e3		MOVD ZR, R3
  boundary.go:168	0x1001a3dd4		aa1f03e4		MOVD ZR, R4
  boundary.go:168	0x1001a3dd8		b4000443		CBZ R3, 34(PC)
  boundary.go:168	0x1001a3ddc		f9001fe4		MOVD R4, 56(RSP)
  boundary.go:168	0x1001a3de0		f90023e3		MOVD R3, 64(RSP)
  boundary.go:169	0x1001a3de4		b27c07e0		ORR $48, ZR, R0
  boundary.go:169	0x1001a3de8		90006841		ADRP 13664256(PC), R1
  boundary.go:169	0x1001a3dec		9112a021		ADD $1192, R1, R1
  boundary.go:169	0x1001a3df0		b24003e2		ORR $1, ZR, R2
  boundary.go:169	0x1001a3df4		97f9dfb3		CALL runtime.mallocgcSmallScanNoHeaderSC5(SB)
  boundary.go:169	0x1001a3df8		f9402fe3		MOVD 88(RSP), R3
  boundary.go:169	0x1001a3dfc		f9000003		MOVD R3, (R0)
  boundary.go:169	0x1001a3e00		d00070bb		ADRP 14770176(PC), R27
  boundary.go:169	0x1001a3e04		b94b8363		MOVWU 2944(R27), R3
  boundary.go:169	0x1001a3e08		350000a3		CBNZW R3, 5(PC)
  boundary.go:169	0x1001a3e0c		f94033e3		MOVD 96(RSP), R3
  boundary.go:169	0x1001a3e10		f9401fe4		MOVD 56(RSP), R4
  boundary.go:169	0x1001a3e14		f94023e5		MOVD 64(RSP), R5
  boundary.go:169	0x1001a3e18		14000007		JMP 7(PC)
  boundary.go:169	0x1001a3e1c		97fb9371		CALL runtime.gcWriteBarrier3(SB)
  boundary.go:169	0x1001a3e20		f94033e3		MOVD 96(RSP), R3
  boundary.go:169	0x1001a3e24		f9401fe4		MOVD 56(RSP), R4
  boundary.go:169	0x1001a3e28		a9001323		STP (R3, R4), (R25)
  boundary.go:169	0x1001a3e2c		f94023e5		MOVD 64(RSP), R5
  boundary.go:169	0x1001a3e30		f9000b25		MOVD R5, 16(R25)
  boundary.go:169	0x1001a3e34		a9009003		STP (R3, R4), 8(R0)
  boundary.go:169	0x1001a3e38		f9000c05		MOVD R5, 24(R0)
  boundary.go:169	0x1001a3e3c		3941a3e3		MOVBU 104(RSP), R3
  boundary.go:169	0x1001a3e40		3900b003		MOVB R3, 44(R0)
  boundary.go:170	0x1001a3e44		aa0003e1		MOVD R0, R1
  boundary.go:170	0x1001a3e48		aa0103e2		MOVD R1, R2
  boundary.go:170	0x1001a3e4c		b0006a40		ADRP 13930496(PC), R0
  boundary.go:170	0x1001a3e50		913ae000		ADD $3768, R0, R0
  boundary.go:170	0x1001a3e54		f85f83fd		MOVD -8(RSP), R29
  boundary.go:170	0x1001a3e58		f84507fe		MOVD.P 80(RSP), R30
  boundary.go:170	0x1001a3e5c		d65f03c0		RET
  boundary.go:172	0x1001a3e60		aa1f03e2		MOVD ZR, R2
  boundary.go:172	0x1001a3e64		f85f83fd		MOVD -8(RSP), R29
  boundary.go:172	0x1001a3e68		f84507fe		MOVD.P 80(RSP), R30
  boundary.go:172	0x1001a3e6c		d65f03c0		RET
  boundary.go:167	0x1001a3e70		a90087e0		STP (R0, R1), 8(RSP)
  boundary.go:167	0x1001a3e74		390063e2		MOVB R2, 24(RSP)
  boundary.go:167	0x1001a3e78		aa1e03e3		MOVD R30, R3
  boundary.go:167	0x1001a3e7c		97fb8bc5		CALL runtime.morestack_noctxt.abi0(SB)
  boundary.go:167	0x1001a3e80		a94087e0		LDP 8(RSP), (R0, R1)
  boundary.go:167	0x1001a3e84		394063e2		MOVBU 24(RSP), R2
  boundary.go:167	0x1001a3e88		17ffffa2		JMP github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB)
  boundary.go:167	0x1001a3e8c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/runtime.ForEach(SB) $scratch/w/H/pkg/runtime/iterator.go
  iterator.go:26	0x1001c53a0		f9400b90		MOVD 16(R28), R16
  iterator.go:26	0x1001c53a4		eb3063ff		CMP R16, RSP
  iterator.go:26	0x1001c53a8		54000bc9		BLS 94(PC)
  iterator.go:26	0x1001c53ac		f8180ffe		MOVD.W R30, -128(RSP)
  iterator.go:26	0x1001c53b0		f81f83fd		MOVD R29, -8(RSP)
  iterator.go:26	0x1001c53b4		d10023fd		SUB $8, RSP, R29
  iterator.go:26	0x1001c53b8		f90047e0		MOVD R0, 136(RSP)
  iterator.go:26	0x1001c53bc		f9004be1		MOVD R1, 144(RSP)
  iterator.go:26	0x1001c53c0		f9003bff		MOVD ZR, 112(RSP)
  iterator.go:29	0x1001c53c4		f90057e4		MOVD R4, 168(RSP)
  iterator.go:29	0x1001c53c8		f9004fe2		MOVD R2, 152(RSP)
  iterator.go:29	0x1001c53cc		f90053e3		MOVD R3, 160(RSP)
  iterator.go:26	0x1001c53d0		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:26	0x1001c53d4		a9047fff		STP (ZR, ZR), 64(RSP)
  iterator.go:29	0x1001c53d8		b40003c2		CBZ R2, 30(PC)
  iterator.go:29	0x1001c53dc		b9401045		MOVWU 16(R2), R5
  iterator.go:29	0x1001c53e0		d28c0ae6		MOVD $24663, R6
  iterator.go:29	0x1001c53e4		f2a2d866		MOVK $(5827<<16), R6
  iterator.go:29	0x1001c53e8		6b0600bf		CMPW R6, R5
  iterator.go:29	0x1001c53ec		540000c1		BNE 6(PC)
  iterator.go:30	0x1001c53f0		f0006905		ADRP 13774848(PC), R5
  iterator.go:30	0x1001c53f4		911200a5		ADD $1152, R5, R5
  iterator.go:30	0x1001c53f8		eb05005f		CMP R5, R2
  iterator.go:30	0x1001c53fc		54000260		BEQ 19(PC)
  iterator.go:30	0x1001c5400		14000014		JMP 20(PC)
  iterator.go:29	0x1001c5404		d28bd8e6		MOVD $24263, R6
  iterator.go:29	0x1001c5408		f2a6d806		MOVK $(14016<<16), R6
  iterator.go:29	0x1001c540c		6b0600bf		CMPW R6, R5
  iterator.go:29	0x1001c5410		540000c1		BNE 6(PC)
  iterator.go:30	0x1001c5414		f0006905		ADRP 13774848(PC), R5
  iterator.go:30	0x1001c5418		911180a5		ADD $1120, R5, R5
  iterator.go:30	0x1001c541c		eb05005f		CMP R5, R2
  iterator.go:30	0x1001c5420		54000140		BEQ 10(PC)
  iterator.go:30	0x1001c5424		1400000b		JMP 11(PC)
  iterator.go:29	0x1001c5428		d28b2f06		MOVD $22904, R6
  iterator.go:29	0x1001c542c		f2a8cd26		MOVK $(18025<<16), R6
  iterator.go:29	0x1001c5430		2b0600bf		CMNW R6, R5
  iterator.go:29	0x1001c5434		540000e1		BNE 7(PC)
  iterator.go:30	0x1001c5438		f0006905		ADRP 13774848(PC), R5
  iterator.go:30	0x1001c543c		911100a5		ADD $1088, R5, R5
  iterator.go:30	0x1001c5440		eb05005f		CMP R5, R2
  iterator.go:30	0x1001c5444		54000061		BNE 3(PC)
  iterator.go:35	0x1001c5448		aa1f03e5		MOVD ZR, R5
  iterator.go:29	0x1001c544c		14000006		JMP 6(PC)
  iterator.go:32	0x1001c5450		aa1f03e2		MOVD ZR, R2
  iterator.go:32	0x1001c5454		97ff7a2f		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB)
  iterator.go:36	0x1001c5458		f94053e3		MOVD 160(RSP), R3
  iterator.go:35	0x1001c545c		aa0203e5		MOVD R2, R5
  iterator.go:36	0x1001c5460		f9404fe2		MOVD 152(RSP), R2
  iterator.go:35	0x1001c5464		f9002be1		MOVD R1, 80(RSP)
  iterator.go:35	0x1001c5468		f9001fe0		MOVD R0, 56(RSP)
  iterator.go:35	0x1001c546c		b0000064		ADRP 53248(PC), R4
  iterator.go:35	0x1001c5470		9136c084		ADD $3504, R4, R4
  iterator.go:35	0x1001c5474		a90597e4		STP (R4, R5), 88(RSP)
  iterator.go:35	0x1001c5478		910103e4		ADD $64, RSP, R4
  iterator.go:35	0x1001c547c		f90037e4		MOVD R4, 104(RSP)
  iterator.go:35	0x1001c5480		910163e4		ADD $88, RSP, R4
  iterator.go:35	0x1001c5484		f9003be4		MOVD R4, 112(RSP)
  iterator.go:35	0x1001c5488		b24003e4		ORR $1, ZR, R4
  iterator.go:35	0x1001c548c		3900dfe4		MOVB R4, 55(RSP)
  iterator.go:36	0x1001c5490		f9400c44		MOVD 24(R2), R4
  iterator.go:36	0x1001c5494		aa0103e2		MOVD R1, R2
  iterator.go:36	0x1001c5498		aa0003e1		MOVD R0, R1
  iterator.go:36	0x1001c549c		aa0303e0		MOVD R3, R0
  iterator.go:36	0x1001c54a0		d63f0080		CALL (R4)
  iterator.go:36	0x1001c54a4		a9040fe2		STP (R2, R3), 64(RSP)
  iterator.go:37	0x1001c54a8		b4000122		CBZ R2, 9(PC)
  iterator.go:38	0x1001c54ac		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:38	0x1001c54b0		f9403bfa		MOVD 112(RSP), R26
  iterator.go:38	0x1001c54b4		f9400340		MOVD (R26), R0
  iterator.go:38	0x1001c54b8		d63f0000		CALL (R0)
  iterator.go:38	0x1001c54bc		a94407e0		LDP 64(RSP), (R0, R1)
  iterator.go:38	0x1001c54c0		f85f83fd		MOVD -8(RSP), R29
  iterator.go:38	0x1001c54c4		f84807fe		MOVD.P 128(RSP), R30
  iterator.go:38	0x1001c54c8		d65f03c0		RET
  iterator.go:40	0x1001c54cc		aa0003e2		MOVD R0, R2
  iterator.go:40	0x1001c54d0		aa0103e3		MOVD R1, R3
  iterator.go:40	0x1001c54d4		f94057e4		MOVD 168(RSP), R4
  iterator.go:40	0x1001c54d8		f9401fe0		MOVD 56(RSP), R0
  iterator.go:40	0x1001c54dc		f9402be1		MOVD 80(RSP), R1
  iterator.go:40	0x1001c54e0		9400001c		CALL github.com/MontFerret/ferret/v2/pkg/runtime.ForEachIter(SB)
  iterator.go:40	0x1001c54e4		a90407e0		STP (R0, R1), 64(RSP)
  iterator.go:40	0x1001c54e8		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:40	0x1001c54ec		f9403bfa		MOVD 112(RSP), R26
  iterator.go:40	0x1001c54f0		f9400345		MOVD (R26), R5
  iterator.go:40	0x1001c54f4		d63f00a0		CALL (R5)
  iterator.go:40	0x1001c54f8		a94407e0		LDP 64(RSP), (R0, R1)
  iterator.go:40	0x1001c54fc		f85f83fd		MOVD -8(RSP), R29
  iterator.go:40	0x1001c5500		f84807fe		MOVD.P 128(RSP), R30
  iterator.go:40	0x1001c5504		d65f03c0		RET
  iterator.go:40	0x1001c5508		97fa022e		CALL runtime.deferreturn(SB)
  iterator.go:40	0x1001c550c		f94023e0		MOVD 64(RSP), R0
  iterator.go:40	0x1001c5510		f94027e1		MOVD 72(RSP), R1
  iterator.go:40	0x1001c5514		f85f83fd		MOVD -8(RSP), R29
  iterator.go:40	0x1001c5518		f84807fe		MOVD.P 128(RSP), R30
  iterator.go:40	0x1001c551c		d65f03c0		RET
  iterator.go:26	0x1001c5520		a90087e0		STP (R0, R1), 8(RSP)
  iterator.go:26	0x1001c5524		a9018fe2		STP (R2, R3), 24(RSP)
  iterator.go:26	0x1001c5528		f90017e4		MOVD R4, 40(RSP)
  iterator.go:26	0x1001c552c		aa1e03e3		MOVD R30, R3
  iterator.go:26	0x1001c5530		97fb0618		CALL runtime.morestack_noctxt.abi0(SB)
  iterator.go:26	0x1001c5534		a94087e0		LDP 8(RSP), (R0, R1)
  iterator.go:26	0x1001c5538		a9418fe2		LDP 24(RSP), (R2, R3)
  iterator.go:26	0x1001c553c		f94017e4		MOVD 40(RSP), R4
  iterator.go:26	0x1001c5540		17ffff98		JMP github.com/MontFerret/ferret/v2/pkg/runtime.ForEach(SB)
  iterator.go:26	0x1001c5544		00000000		?
  iterator.go:26	0x1001c5548		00000000		?
  iterator.go:26	0x1001c554c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/vm.(*execState).iterate(SB) $scratch/w/H/pkg/vm/guard.go
  guard.go:66		0x1005d6360		f9400b90		MOVD 16(R28), R16
  guard.go:66		0x1005d6364		d104c3f1		SUB $304, RSP, R17
  guard.go:66		0x1005d6368		eb10023f		CMP R16, R17
  guard.go:66		0x1005d636c		540039a9		BLS 461(PC)
  guard.go:66		0x1005d6370		d106c3f4		SUB $432, RSP, R20
  guard.go:66		0x1005d6374		a93ffa9d		STP (R29, R30), -8(R20)
  guard.go:66		0x1005d6378		9100029f		MOVD R20, RSP
  guard.go:66		0x1005d637c		d10023fd		SUB $8, RSP, R29
  guard.go:68		0x1005d6380		f900dfe0		MOVD R0, 440(RSP)
  guard.go:68		0x1005d6384		f900f3e5		MOVD R5, 480(RSP)
  guard.go:68		0x1005d6388		f900f7e6		MOVD R6, 488(RSP)
  guard.go:68		0x1005d638c		f900efe4		MOVD R4, 472(RSP)
  guard.go:68		0x1005d6390		f900e7e2		MOVD R2, 456(RSP)
  guard.go:68		0x1005d6394		f900e3e1		MOVD R1, 448(RSP)
  guard.go:68		0x1005d6398		f900ebe3		MOVD R3, 464(RSP)
  guard.go:67		0x1005d639c		f9401401		MOVD 40(R0), R1
  guard.go:67		0x1005d63a0		90004040		ADRP 8421376(PC), R0
  guard.go:67		0x1005d63a4		91192000		ADD $1608, R0, R0
  guard.go:67		0x1005d63a8		aa0503e2		MOVD R5, R2
  guard.go:67		0x1005d63ac		97e8c7f9		CALL runtime.mapaccess2_fast64(SB)
  guard.go:67		0x1005d63b0		f9400003		MOVD (R0), R3
  guard.go:68		0x1005d63b4		36002881		TBZ $0, R1, 324(PC)
  guard.go:67		0x1005d63b8		f90037e3		MOVD R3, 104(RSP)
  guard.go:71		0x1005d63bc		f940ebe0		MOVD 464(RSP), R0
  guard.go:71		0x1005d63c0		b4000bc0		CBZ R0, 94(PC)
  guard.go:71		0x1005d63c4		b9401004		MOVWU 16(R0), R4
  guard.go:71		0x1005d63c8		d28c0ae5		MOVD $24663, R5
  guard.go:71		0x1005d63cc		f2a2d865		MOVK $(5827<<16), R5
  guard.go:71		0x1005d63d0		6b05009f		CMPW R5, R4
  guard.go:71		0x1005d63d4		540000c1		BNE 6(PC)
  guard.go:72		0x1005d63d8		d0004884		ADRP 9510912(PC), R4
  guard.go:72		0x1005d63dc		91120084		ADD $1152, R4, R4
  guard.go:72		0x1005d63e0		eb04001f		CMP R4, R0
  guard.go:72		0x1005d63e4		54000260		BEQ 19(PC)
  guard.go:72		0x1005d63e8		14000054		JMP 84(PC)
  guard.go:71		0x1005d63ec		d28bd8e5		MOVD $24263, R5
  guard.go:71		0x1005d63f0		f2a6d805		MOVK $(14016<<16), R5
  guard.go:71		0x1005d63f4		6b05009f		CMPW R5, R4
  guard.go:71		0x1005d63f8		540000c1		BNE 6(PC)
  guard.go:72		0x1005d63fc		d0004884		ADRP 9510912(PC), R4
  guard.go:72		0x1005d6400		91118084		ADD $1120, R4, R4
  guard.go:72		0x1005d6404		eb04001f		CMP R4, R0
  guard.go:72		0x1005d6408		54000140		BEQ 10(PC)
  guard.go:72		0x1005d640c		1400004b		JMP 75(PC)
  guard.go:71		0x1005d6410		d28b2f05		MOVD $22904, R5
  guard.go:71		0x1005d6414		f2a8cd25		MOVK $(18025<<16), R5
  guard.go:71		0x1005d6418		2b0400bf		CMNW R4, R5
  guard.go:71		0x1005d641c		540008e1		BNE 71(PC)
  guard.go:72		0x1005d6420		d0004884		ADRP 9510912(PC), R4
  guard.go:72		0x1005d6424		91110084		ADD $1088, R4, R4
  guard.go:72		0x1005d6428		eb04001f		CMP R4, R0
  guard.go:72		0x1005d642c		54000861		BNE 67(PC)
  guard.go:73		0x1005d6430		f9400c03		MOVD 24(R0), R3
  guard.go:73		0x1005d6434		f940efe0		MOVD 472(RSP), R0
  guard.go:73		0x1005d6438		f940e3e1		MOVD 448(RSP), R1
  guard.go:73		0x1005d643c		f940e7e2		MOVD 456(RSP), R2
  guard.go:73		0x1005d6440		d63f0060		CALL (R3)
  guard.go:74		0x1005d6444		b5000702		CBNZ R2, 56(PC)
  guard.go:73		0x1005d6448		f90087e3		MOVD R3, 264(RSP)
  guard.go:73		0x1005d644c		f9003be2		MOVD R2, 112(RSP)
  guard.go:75		0x1005d6450		d503201f		NOOP
  iterator.go:39	0x1005d6454		9102e3e3		ADD $184, RSP, R3
  iterator.go:39	0x1005d6458		a9007c7f		STP (ZR, ZR), (R3)
  iterator.go:39	0x1005d645c		a9017c7f		STP (ZR, ZR), 16(R3)
  iterator.go:39	0x1005d6460		a9027c7f		STP (ZR, ZR), 32(R3)
  iterator.go:62	0x1005d6464		a90b87e0		STP (R0, R1), 184(RSP)
  iterator.go:63	0x1005d6468		b0004c1b		ADRP 9965568(PC), R27
  iterator.go:63	0x1005d646c		f9450363		MOVD 2560(R27), R3
  iterator.go:63	0x1005d6470		b00048a4		ADRP 9523200(PC), R4
  iterator.go:63	0x1005d6474		912d0084		ADD $2880, R4, R4
  iterator.go:63	0x1005d6478		a90c8fe4		STP (R4, R3), 200(RSP)
  iterator.go:64	0x1005d647c		a90d8fe4		STP (R4, R3), 216(RSP)
  iterator.go:38	0x1005d6480		b27c07e0		ORR $48, ZR, R0
  iterator.go:38	0x1005d6484		b00043c1		ADRP 8884224(PC), R1
  iterator.go:38	0x1005d6488		91176021		ADD $1496, R1, R1
  iterator.go:38	0x1005d648c		b24003e2		ORR $1, ZR, R2
  iterator.go:38	0x1005d6490		97e9160c		CALL runtime.mallocgcSmallScanNoHeaderSC5(SB)
  iterator.go:39	0x1005d6494		f0004f1b		ADRP 10366976(PC), R27
  iterator.go:39	0x1005d6498		b94b8363		MOVWU 2944(R27), R3
  iterator.go:39	0x1005d649c		34000103		CBZW R3, 8(PC)
  iterator.go:38	0x1005d64a0		f90077e0		MOVD R0, 232(RSP)
  iterator.go:39	0x1005d64a4		aa0003e1		MOVD R0, R1
  iterator.go:39	0x1005d64a8		9102e3e2		ADD $184, RSP, R2
  iterator.go:39	0x1005d64ac		900045a0		ADRP 9125888(PC), R0
  iterator.go:39	0x1005d64b0		912cc000		ADD $2864, R0, R0
  iterator.go:39	0x1005d64b4		97e920af		CALL runtime.wbMove(SB)
  iterator.go:39	0x1005d64b8		f94077e0		MOVD 232(RSP), R0
  iterator.go:39	0x1005d64bc		9102e3fb		ADD $184, RSP, R27
  iterator.go:39	0x1005d64c0		ad400760		FLDPQ (R27), (F0, F1)
  iterator.go:39	0x1005d64c4		3ccd83e2		FMOVQ 216(RSP), F2
  iterator.go:39	0x1005d64c8		ad000400		FSTPQ (F0, F1), (R0)
  iterator.go:39	0x1005d64cc		3d800802		FMOVQ F2, 32(R0)
  guard.go:75		0x1005d64d0		d503201f		NOOP
  state.go:555		0x1005d64d4		d503201f		NOOP
  state.go:549		0x1005d64d8		f940f7e1		MOVD 488(RSP), R1
  state.go:549		0x1005d64dc		b7f80201		TBNZ $63, R1, 16(PC)
  state.go:550		0x1005d64e0		f940dfe2		MOVD 440(RSP), R2
  state.go:550		0x1005d64e4		a94d0c42		LDP 208(R2), (R2, R3)
  state.go:550		0x1005d64e8		eb03003f		CMP R3, R1
  state.go:550		0x1005d64ec		54002d62		BCS 363(PC)
  state.go:550		0x1005d64f0		8b011042		ADD R1<<4, R2, R2
  state.go:550		0x1005d64f4		d00048a3		ADRP 9527296(PC), R3
  state.go:550		0x1005d64f8		9102c063		ADD $176, R3, R3
  state.go:550		0x1005d64fc		f9000043		MOVD R3, (R2)
  state.go:550		0x1005d6500		f0004f1b		ADRP 10366976(PC), R27
  state.go:550		0x1005d6504		b94b8363		MOVWU 2944(R27), R3
  state.go:550		0x1005d6508		34000083		CBZW R3, 4(PC)
  state.go:550		0x1005d650c		f9400443		MOVD 8(R2), R3
  state.go:550		0x1005d6510		97eac9b0		CALL runtime.gcWriteBarrier2(SB)
  state.go:550		0x1005d6514		a9000f20		STP (R0, R3), (R25)
  state.go:550		0x1005d6518		f9000440		MOVD R0, 8(R2)
  guard.go:77		0x1005d651c		f9403be2		MOVD 112(RSP), R2
  guard.go:77		0x1005d6520		f94087e3		MOVD 264(RSP), R3
  guard.go:77		0x1005d6524		aa0203e0		MOVD R2, R0
  guard.go:77		0x1005d6528		aa0303e1		MOVD R3, R1
  guard.go:77		0x1005d652c		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:77		0x1005d6530		9106c3ff		ADD $432, RSP, RSP
  guard.go:77		0x1005d6534		d65f03c0		RET
  guard.go:79		0x1005d6538		900044c0		ADRP 9011200(PC), R0
  guard.go:79		0x1005d653c		91162000		ADD $1416, R0, R0
  guard.go:79		0x1005d6540		97e91100		CALL runtime.newobject(SB)
  guard.go:82		0x1005d6544		f940dfe1		MOVD 440(RSP), R1
  guard.go:82		0x1005d6548		a9400c22		LDP (R1), (R2, R3)
  guard.go:82		0x1005d654c		b4000183		CBZ R3, 12(PC)
  guard.go:83		0x1005d6550		d37df065		LSL $3, R3, R5
  guard.go:83		0x1005d6554		8b0508a5		ADD R5<<2, R5, R5
  guard.go:83		0x1005d6558		d100a0a5		SUB $40, R5, R5
  guard.go:83		0x1005d655c		8b0200a5		ADD R2, R5, R5
  guard.go:83		0x1005d6560		f94010a5		MOVD 32(R5), R5
  guard.go:28		0x1005d6564		f94024a6		MOVD 72(R5), R6
  guard.go:28		0x1005d6568		b4000066		CBZ R6, 3(PC)
  guard.go:28		0x1005d656c		9100c0a5		ADD $48, R5, R5
  guard.go:83		0x1005d6570		14000004		JMP 4(PC)
  guard.go:83		0x1005d6574		aa1f03e5		MOVD ZR, R5
  guard.go:83		0x1005d6578		14000002		JMP 2(PC)
  guard.go:85		0x1005d657c		aa1f03e5		MOVD ZR, R5
  guard.go:79		0x1005d6580		f9007fe0		MOVD R0, 248(RSP)
  boundary.go:150	0x1005d6584		f940e3e2		MOVD 448(RSP), R2
  boundary.go:150	0x1005d6588		b5000082		CBNZ R2, 4(PC)
  guard.go:85		0x1005d658c		aa1f03e3		MOVD ZR, R3
  guard.go:85		0x1005d6590		aa1f03e4		MOVD ZR, R4
  boundary.go:184	0x1005d6594		1400000f		JMP 15(PC)
  guard.go:85		0x1005d6598		f9007be5		MOVD R5, 240(RSP)
  boundary.go:154	0x1005d659c		f9401843		MOVD 48(R2), R3
  boundary.go:154	0x1005d65a0		f940e7e0		MOVD 456(RSP), R0
  boundary.go:154	0x1005d65a4		90004361		ADRP 8830976(PC), R1
  boundary.go:154	0x1005d65a8		9131c021		ADD $3184, R1, R1
  boundary.go:154	0x1005d65ac		f0004f02		ADRP 10366976(PC), R2
  boundary.go:154	0x1005d65b0		91180042		ADD $1536, R2, R2
  boundary.go:154	0x1005d65b4		d63f0060		CALL (R3)
  boundary.go:196	0x1005d65b8		f940e3e2		MOVD 448(RSP), R2
  boundary.go:193	0x1005d65bc		f9407be5		MOVD 240(RSP), R5
  guard.go:85		0x1005d65c0		aa0003e3		MOVD R0, R3
  guard.go:85		0x1005d65c4		aa0103e4		MOVD R1, R4
  boundary.go:196	0x1005d65c8		f9407fe0		MOVD 248(RSP), R0
  stack.go:33		0x1005d65cc		f940dfe1		MOVD 440(RSP), R1
  boundary.go:158	0x1005d65d0		b40002e3		CBZ R3, 23(PC)
  boundary.go:158	0x1005d65d4		b9401066		MOVWU 16(R3), R6
  boundary.go:158	0x1005d65d8		d2953c87		MOVD $43492, R7
  boundary.go:158	0x1005d65dc		f2a2f887		MOVK $(6084<<16), R7
  boundary.go:158	0x1005d65e0		6b0700df		CMPW R7, R6
  boundary.go:158	0x1005d65e4		540000e1		BNE 7(PC)
  boundary.go:159	0x1005d65e8		f0003de6		ADRP 8122368(PC), R6
  boundary.go:159	0x1005d65ec		912a00c6		ADD $2688, R6, R6
  boundary.go:159	0x1005d65f0		eb06007f		CMP R6, R3
  boundary.go:159	0x1005d65f4		540001c1		BNE 14(PC)
  boundary.go:160	0x1005d65f8		f9400c86		MOVD 24(R4), R6
  boundary.go:189	0x1005d65fc		1400000e		JMP 14(PC)
  boundary.go:158	0x1005d6600		d2874087		MOVD $14852, R7
  boundary.go:158	0x1005d6604		f2a17b67		MOVK $(3035<<16), R7
  boundary.go:158	0x1005d6608		2b0600ff		CMNW R6, R7
  boundary.go:158	0x1005d660c		54000101		BNE 8(PC)
  boundary.go:161	0x1005d6610		f0003de6		ADRP 8122368(PC), R6
  boundary.go:161	0x1005d6614		9131a0c6		ADD $3176, R6, R6
  boundary.go:161	0x1005d6618		eb06007f		CMP R6, R3
  boundary.go:161	0x1005d661c		54000081		BNE 4(PC)
  boundary.go:189	0x1005d6620		aa0403e6		MOVD R4, R6
  boundary.go:189	0x1005d6624		aa1f03e4		MOVD ZR, R4
  boundary.go:189	0x1005d6628		14000003		JMP 3(PC)
  boundary.go:189	0x1005d662c		aa1f03e6		MOVD ZR, R6
  boundary.go:189	0x1005d6630		aa1f03e4		MOVD ZR, R4
  boundary.go:190	0x1005d6634		b4001346		CBZ R6, 154(PC)
  boundary.go:193	0x1005d6638		b4000065		CBZ R5, 3(PC)
  boundary.go:194	0x1005d663c		f9400ca6		MOVD 24(R5), R6
  boundary.go:194	0x1005d6640		14000002		JMP 2(PC)
  boundary.go:196	0x1005d6644		aa0403e5		MOVD R4, R5
  boundary.go:196	0x1005d6648		f9001802		MOVD R2, 48(R0)
  boundary.go:196	0x1005d664c		f0004f1b		ADRP 10366976(PC), R27
  boundary.go:196	0x1005d6650		b94b8367		MOVWU 2944(R27), R7
  boundary.go:196	0x1005d6654		35000067		CBNZW R7, 3(PC)
  boundary.go:196	0x1005d6658		f940e7ea		MOVD 456(RSP), R10
  boundary.go:196	0x1005d665c		14000008		JMP 8(PC)
  boundary.go:196	0x1005d6660		a943a007		LDP 56(R0), (R7, R8)
  boundary.go:196	0x1005d6664		f9402409		MOVD 72(R0), R9
  boundary.go:196	0x1005d6668		97eac96a		CALL runtime.gcWriteBarrier6(SB)
  boundary.go:196	0x1005d666c		f940e7ea		MOVD 456(RSP), R10
  boundary.go:196	0x1005d6670		a9001f2a		STP (R10, R7), (R25)
  boundary.go:196	0x1005d6674		a9012325		STP (R5, R8), 16(R25)
  boundary.go:196	0x1005d6678		a9022726		STP (R6, R9), 32(R25)
  boundary.go:196	0x1005d667c		a903940a		STP (R10, R5), 56(R0)
  boundary.go:196	0x1005d6680		f9002406		MOVD R6, 72(R0)
  boundary.go:196	0x1005d6684		3901701f		MOVB ZR, 92(R0)
  stack.go:33		0x1005d6688		f9404825		MOVD 144(R1), R5
  guard.go:90		0x1005d668c		f940f3e6		MOVD 480(RSP), R6
  guard.go:90		0x1005d6690		a9181be5		STP (R5, R6), 384(RSP)
  guard.go:90		0x1005d6694		f94037e5		MOVD 104(RSP), R5
  guard.go:90		0x1005d6698		f940f7e6		MOVD 488(RSP), R6
  guard.go:90		0x1005d669c		a9191be5		STP (R5, R6), 400(RSP)
  guard.go:90		0x1005d66a0		f900d3e0		MOVD R0, 416(RSP)
  guard.go:90		0x1005d66a4		a9401c25		LDP (R1), (R5, R7)
  guard.go:90		0x1005d66a8		f9400822		MOVD 16(R1), R2
  guard.go:90		0x1005d66ac		910004e7		ADD $1, R7, R7
  guard.go:90		0x1005d66b0		eb07005f		CMP R7, R2
  guard.go:90		0x1005d66b4		540002a2		BCS 21(PC)
  guard.go:90		0x1005d66b8		aa0503e0		MOVD R5, R0
  guard.go:90		0x1005d66bc		aa0703e1		MOVD R7, R1
  guard.go:90		0x1005d66c0		b24003e3		ORR $1, ZR, R3
  guard.go:90		0x1005d66c4		90004664		ADRP 9224192(PC), R4
  guard.go:90		0x1005d66c8		91202084		ADD $2056, R4, R4
  guard.go:90		0x1005d66cc		97eab595		CALL runtime.growslice(SB)
  guard.go:90		0x1005d66d0		f940dfe5		MOVD 440(RSP), R5
  guard.go:90		0x1005d66d4		f90008a2		MOVD R2, 16(R5)
  guard.go:90		0x1005d66d8		f0004f1b		ADRP 10366976(PC), R27
  guard.go:90		0x1005d66dc		b94b8366		MOVWU 2944(R27), R6
  guard.go:90		0x1005d66e0		34000086		CBZW R6, 4(PC)
  guard.go:90		0x1005d66e4		f94000a3		MOVD (R5), R3
  guard.go:90		0x1005d66e8		97eac93a		CALL runtime.gcWriteBarrier2(SB)
  guard.go:90		0x1005d66ec		a9000f20		STP (R0, R3), (R25)
  guard.go:90		0x1005d66f0		f90000a0		MOVD R0, (R5)
  state.go:549		0x1005d66f4		f940f7e6		MOVD 488(RSP), R6
  guard.go:91		0x1005d66f8		aa0103e7		MOVD R1, R7
  guard.go:91		0x1005d66fc		aa0003e5		MOVD R0, R5
  guard.go:88		0x1005d6700		f9407fe0		MOVD 248(RSP), R0
  guard.go:90		0x1005d6704		f940dfe1		MOVD 440(RSP), R1
  guard.go:90		0x1005d6708		f9000427		MOVD R7, 8(R1)
  guard.go:90		0x1005d670c		d37df0e3		LSL $3, R7, R3
  guard.go:90		0x1005d6710		8b030863		ADD R3<<2, R3, R3
  guard.go:90		0x1005d6714		d100a063		SUB $40, R3, R3
  guard.go:90		0x1005d6718		8b0300a3		ADD R3, R5, R3
  guard.go:90		0x1005d671c		f0004f1b		ADRP 10366976(PC), R27
  guard.go:90		0x1005d6720		b94b8364		MOVWU 2944(R27), R4
  guard.go:90		0x1005d6724		34000124		CBZW R4, 9(PC)
  guard.go:90		0x1005d6728		f90097e3		MOVD R3, 296(RSP)
  guard.go:90		0x1005d672c		90004660		ADRP 9224192(PC), R0
  guard.go:90		0x1005d6730		91202000		ADD $2056, R0, R0
  guard.go:90		0x1005d6734		aa0303e1		MOVD R3, R1
  guard.go:90		0x1005d6738		910603e2		ADD $384, RSP, R2
  guard.go:90		0x1005d673c		97e9200d		CALL runtime.wbMove(SB)
  guard.go:88		0x1005d6740		f9407fe0		MOVD 248(RSP), R0
  guard.go:90		0x1005d6744		f94097e3		MOVD 296(RSP), R3
  guard.go:88		0x1005d6748		9100c002		ADD $48, R0, R2
  guard.go:90		0x1005d674c		ad4c07e0		FLDPQ 384(RSP), (F0, F1)
  guard.go:90		0x1005d6750		f940d3e4		MOVD 416(RSP), R4
  guard.go:90		0x1005d6754		ad000460		FSTPQ (F0, F1), (R3)
  guard.go:90		0x1005d6758		f9001064		MOVD R4, 32(R3)
  guard.go:91		0x1005d675c		f940ebe3		MOVD 464(RSP), R3
  guard.go:91		0x1005d6760		f9400c63		MOVD 24(R3), R3
  guard.go:91		0x1005d6764		f940efe0		MOVD 472(RSP), R0
  guard.go:91		0x1005d6768		d00048a1		ADRP 9527296(PC), R1
  guard.go:91		0x1005d676c		913ae021		ADD $3768, R1, R1
  guard.go:91		0x1005d6770		d63f0060		CALL (R3)
  guard.go:92		0x1005d6774		b4000242		CBZ R2, 18(PC)
  guard.go:91		0x1005d6778		f90093e3		MOVD R3, 288(RSP)
  guard.go:91		0x1005d677c		f90043e2		MOVD R2, 128(RSP)
  guard.go:93		0x1005d6780		f940dfe0		MOVD 440(RSP), R0
  guard.go:93		0x1005d6784		940000d3		CALL github.com/MontFerret/ferret/v2/pkg/vm.(*execState).popGuard(SB)
  guard.go:93		0x1005d6788		f940dfe2		MOVD 440(RSP), R2
  guard.go:93		0x1005d678c		a9419043		LDP 24(R2), (R3, R4)
  boundary.go:465	0x1005d6790		b4000103		CBZ R3, 8(PC)
  boundary.go:468	0x1005d6794		b4000ae0		CBZ R0, 87(PC)
  boundary.go:471	0x1005d6798		a91613e3		STP (R3, R4), 352(RSP)
  boundary.go:471	0x1005d679c		a91707e0		STP (R0, R1), 368(RSP)
  join.go:22		0x1005d67a0		910583e3		ADD $352, RSP, R3
  join.go:22		0x1005d67a4		aa1f03e4		MOVD ZR, R4
  join.go:22		0x1005d67a8		aa1f03e0		MOVD ZR, R0
  join.go:22		0x1005d67ac		14000064		JMP 100(PC)
  guard.go:93		0x1005d67b0		aa0003e3		MOVD R0, R3
  guard.go:93		0x1005d67b4		aa0103e4		MOVD R1, R4
  guard.go:93		0x1005d67b8		1400004e		JMP 78(PC)
  iterator.go:39	0x1005d67bc		910223e3		ADD $136, RSP, R3
  iterator.go:39	0x1005d67c0		a9007c7f		STP (ZR, ZR), (R3)
  iterator.go:39	0x1005d67c4		a9017c7f		STP (ZR, ZR), 16(R3)
  iterator.go:39	0x1005d67c8		a9027c7f		STP (ZR, ZR), 32(R3)
  iterator.go:62	0x1005d67cc		a90887e0		STP (R0, R1), 136(RSP)
  iterator.go:63	0x1005d67d0		b0004c1b		ADRP 9965568(PC), R27
  iterator.go:63	0x1005d67d4		f9450363		MOVD 2560(R27), R3
  iterator.go:63	0x1005d67d8		b00048a4		ADRP 9523200(PC), R4
  iterator.go:63	0x1005d67dc		912d0084		ADD $2880, R4, R4
  iterator.go:63	0x1005d67e0		a9098fe4		STP (R4, R3), 152(RSP)
  iterator.go:64	0x1005d67e4		a90a8fe4		STP (R4, R3), 168(RSP)
  iterator.go:38	0x1005d67e8		9104c3e2		ADD $304, RSP, R2
  iterator.go:38	0x1005d67ec		a9007c5f		STP (ZR, ZR), (R2)
  iterator.go:38	0x1005d67f0		a9017c5f		STP (ZR, ZR), 16(R2)
  iterator.go:38	0x1005d67f4		a9027c5f		STP (ZR, ZR), 32(R2)
  iterator.go:39	0x1005d67f8		910223fb		ADD $136, RSP, R27
  iterator.go:39	0x1005d67fc		ad400760		FLDPQ (R27), (F0, F1)
  iterator.go:39	0x1005d6800		3cca83e2		FMOVQ 168(RSP), F2
  iterator.go:39	0x1005d6804		ad0987e0		FSTPQ (F0, F1), 304(RSP)
  iterator.go:39	0x1005d6808		3d8057e2		FMOVQ F2, 336(RSP)
  guard.go:96		0x1005d680c		f0004f1b		ADRP 10366976(PC), R27
  guard.go:96		0x1005d6810		b94b8363		MOVWU 2944(R27), R3
  guard.go:96		0x1005d6814		340000a3		CBZW R3, 5(PC)
  guard.go:96		0x1005d6818		b00043c0		ADRP 8884224(PC), R0
  guard.go:96		0x1005d681c		91176000		ADD $1496, R0, R0
  guard.go:96		0x1005d6820		f9407fe1		MOVD 248(RSP), R1
  guard.go:96		0x1005d6824		97e91fd3		CALL runtime.wbMove(SB)
  guard.go:96		0x1005d6828		ad4987e0		FLDPQ 304(RSP), (F0, F1)
  guard.go:96		0x1005d682c		3dc057e2		FMOVQ 336(RSP), F2
  guard.go:96		0x1005d6830		f9407fe2		MOVD 248(RSP), R2
  guard.go:96		0x1005d6834		ad000440		FSTPQ (F0, F1), (R2)
  guard.go:96		0x1005d6838		3d800842		FMOVQ F2, 32(R2)
  guard.go:97		0x1005d683c		d503201f		NOOP
  state.go:555		0x1005d6840		d503201f		NOOP
  state.go:549		0x1005d6844		f940f7e0		MOVD 488(RSP), R0
  state.go:549		0x1005d6848		b7f80200		TBNZ $63, R0, 16(PC)
  state.go:550		0x1005d684c		f940dfe3		MOVD 440(RSP), R3
  state.go:550		0x1005d6850		a94d1063		LDP 208(R3), (R3, R4)
  state.go:550		0x1005d6854		eb04001f		CMP R4, R0
  state.go:550		0x1005d6858		540004a2		BCS 37(PC)
  state.go:550		0x1005d685c		8b001063		ADD R0<<4, R3, R3
  state.go:550		0x1005d6860		d00048a4		ADRP 9527296(PC), R4
  state.go:550		0x1005d6864		91080084		ADD $512, R4, R4
  state.go:550		0x1005d6868		f9000064		MOVD R4, (R3)
  state.go:550		0x1005d686c		f0004f1b		ADRP 10366976(PC), R27
  state.go:550		0x1005d6870		b94b8364		MOVWU 2944(R27), R4
  state.go:550		0x1005d6874		34000084		CBZW R4, 4(PC)
  state.go:550		0x1005d6878		f9400464		MOVD 8(R3), R4
  state.go:550		0x1005d687c		97eac8d5		CALL runtime.gcWriteBarrier2(SB)
  state.go:550		0x1005d6880		a9001322		STP (R2, R4), (R25)
  state.go:550		0x1005d6884		f9000462		MOVD R2, 8(R3)
  guard.go:98		0x1005d6888		aa1f03e0		MOVD ZR, R0
  guard.go:98		0x1005d688c		aa1f03e1		MOVD ZR, R1
  guard.go:98		0x1005d6890		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:98		0x1005d6894		9106c3ff		ADD $432, RSP, RSP
  guard.go:98		0x1005d6898		d65f03c0		RET
  guard.go:86		0x1005d689c		d0004c1b		ADRP 9969664(PC), R27
  guard.go:86		0x1005d68a0		9116c37b		ADD $1456, R27, R27
  guard.go:86		0x1005d68a4		a9400760		LDP (R27), (R0, R1)
  guard.go:86		0x1005d68a8		d00005e2		ADRP 778240(PC), R2
  guard.go:86		0x1005d68ac		91008842		ADD $34, R2, R2
  guard.go:86		0x1005d68b0		d2800263		MOVD $19, R3
  guard.go:86		0x1005d68b4		97efa7eb		CALL github.com/MontFerret/ferret/v2/pkg/runtime.Error(SB)
  guard.go:86		0x1005d68b8		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:86		0x1005d68bc		9106c3ff		ADD $432, RSP, RSP
  guard.go:86		0x1005d68c0		d65f03c0		RET
  guard.go:69		0x1005d68c4		d0004c1b		ADRP 9969664(PC), R27
  guard.go:69		0x1005d68c8		9116c37b		ADD $1456, R27, R27
  guard.go:69		0x1005d68cc		a9400760		LDP (R27), (R0, R1)
  guard.go:69		0x1005d68d0		d0000602		ADRP 794624(PC), R2
  guard.go:69		0x1005d68d4		9136f442		ADD $3517, R2, R2
  guard.go:69		0x1005d68d8		d2800323		MOVD $25, R3
  guard.go:69		0x1005d68dc		97efa7e1		CALL github.com/MontFerret/ferret/v2/pkg/runtime.Error(SB)
  guard.go:69		0x1005d68e0		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:69		0x1005d68e4		9106c3ff		ADD $432, RSP, RSP
  guard.go:69		0x1005d68e8		d65f03c0		RET
  state.go:550		0x1005d68ec		97eac96d		CALL runtime.panicBounds(SB)
  guard.go:93		0x1005d68f0		f9000c43		MOVD R3, 24(R2)
  guard.go:93		0x1005d68f4		f0004f1b		ADRP 10366976(PC), R27
  guard.go:93		0x1005d68f8		b94b8363		MOVWU 2944(R27), R3
  guard.go:93		0x1005d68fc		34000083		CBZW R3, 4(PC)
  guard.go:93		0x1005d6900		f9401043		MOVD 32(R2), R3
  guard.go:93		0x1005d6904		97eac8b3		CALL runtime.gcWriteBarrier2(SB)
  guard.go:93		0x1005d6908		a9000f24		STP (R4, R3), (R25)
  guard.go:93		0x1005d690c		f9001044		MOVD R4, 32(R2)
  guard.go:94		0x1005d6910		f94043e0		MOVD 128(RSP), R0
  guard.go:94		0x1005d6914		f94093e1		MOVD 288(RSP), R1
  guard.go:94		0x1005d6918		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:94		0x1005d691c		9106c3ff		ADD $432, RSP, RSP
  guard.go:94		0x1005d6920		d65f03c0		RET
  join.go:22		0x1005d6924		aa0303e5		MOVD R3, R5
  join.go:22		0x1005d6928		f9400066		MOVD (R3), R6
  join.go:23		0x1005d692c		f10000df		CMP $0, R6
  join.go:23		0x1005d6930		9a800400		CINC NE, R0, R0
  join.go:22		0x1005d6934		910040a3		ADD $16, R5, R3
  join.go:22		0x1005d6938		91000484		ADD $1, R4, R4
  join.go:22		0x1005d693c		f100089f		CMP $2, R4
  join.go:22		0x1005d6940		54ffff2b		BLT -7(PC)
  join.go:27		0x1005d6944		b4000380		CBZ R0, 28(PC)
  join.go:22		0x1005d6948		f9002fe0		MOVD R0, 88(RSP)
  join.go:31		0x1005d694c		aa1f03e1		MOVD ZR, R1
  join.go:31		0x1005d6950		aa0003e2		MOVD R0, R2
  join.go:31		0x1005d6954		f0004360		ADRP 8843264(PC), R0
  join.go:31		0x1005d6958		910f0000		ADD $960, R0, R0
  join.go:31		0x1005d695c		97eab4bd		CALL runtime.makeslice(SB)
  join.go:31		0x1005d6960		f9008fe0		MOVD R0, 280(RSP)
  join.go:30		0x1005d6964		b27d07e0		ORR $24, ZR, R0
  join.go:30		0x1005d6968		d00043a1		ADRP 8871936(PC), R1
  join.go:30		0x1005d696c		9110a021		ADD $1064, R1, R1
  join.go:30		0x1005d6970		b24003e2		ORR $1, ZR, R2
  join.go:30		0x1005d6974		97e91307		CALL runtime.mallocgcSmallScanNoHeaderSC3(SB)
  join.go:31		0x1005d6978		f9402fe3		MOVD 88(RSP), R3
  join.go:31		0x1005d697c		f9000803		MOVD R3, 16(R0)
  join.go:31		0x1005d6980		f0004f1b		ADRP 10366976(PC), R27
  join.go:31		0x1005d6984		b94b8363		MOVWU 2944(R27), R3
  join.go:31		0x1005d6988		35000063		CBNZW R3, 3(PC)
  join.go:31		0x1005d698c		f9408fe5		MOVD 280(RSP), R5
  join.go:31		0x1005d6990		14000004		JMP 4(PC)
  join.go:31		0x1005d6994		97eac88b		CALL runtime.gcWriteBarrier1(SB)
  join.go:31		0x1005d6998		f9408fe5		MOVD 280(RSP), R5
  join.go:31		0x1005d699c		f9000325		MOVD R5, (R25)
  join.go:30		0x1005d69a0		f9008be0		MOVD R0, 272(RSP)
  join.go:31		0x1005d69a4		f9000005		MOVD R5, (R0)
  join.go:33		0x1005d69a8		910583e5		ADD $352, RSP, R5
  join.go:33		0x1005d69ac		aa1f03e6		MOVD ZR, R6
  join.go:33		0x1005d69b0		14000008		JMP 8(PC)
  guard.go:93		0x1005d69b4		aa1f03e0		MOVD ZR, R0
  guard.go:93		0x1005d69b8		aa1f03e1		MOVD ZR, R1
  guard.go:93		0x1005d69bc		aa0003e3		MOVD R0, R3
  guard.go:93		0x1005d69c0		aa0103e4		MOVD R1, R4
  guard.go:93		0x1005d69c4		17ffffcb		JMP -53(PC)
  join.go:33		0x1005d69c8		910040a5		ADD $16, R5, R5
  join.go:33		0x1005d69cc		910004c6		ADD $1, R6, R6
  join.go:33		0x1005d69d0		f10008df		CMP $2, R6
  join.go:33		0x1005d69d4		5400058a		BGE 44(PC)
  join.go:33		0x1005d69d8		a94020a7		LDP (R5), (R7, R8)
  join.go:34		0x1005d69dc		b4ffff67		CBZ R7, -5(PC)
  join.go:35		0x1005d69e0		a9402809		LDP (R0), (R9, R10)
  join.go:35		0x1005d69e4		91000541		ADD $1, R10, R1
  join.go:35		0x1005d69e8		f9400802		MOVD 16(R0), R2
  join.go:35		0x1005d69ec		eb01005f		CMP R1, R2
  join.go:35		0x1005d69f0		54000322		BCS 25(PC)
  join.go:33		0x1005d69f4		f90083e8		MOVD R8, 256(RSP)
  join.go:33		0x1005d69f8		f90033e7		MOVD R7, 96(RSP)
  join.go:33		0x1005d69fc		f9003fe6		MOVD R6, 120(RSP)
  join.go:33		0x1005d6a00		f9008fe5		MOVD R5, 280(RSP)
  join.go:35		0x1005d6a04		aa0903e0		MOVD R9, R0
  join.go:35		0x1005d6a08		b24003e3		ORR $1, ZR, R3
  join.go:35		0x1005d6a0c		f0004364		ADRP 8843264(PC), R4
  join.go:35		0x1005d6a10		910f0084		ADD $960, R4, R4
  join.go:35		0x1005d6a14		97eab4c3		CALL runtime.growslice(SB)
  join.go:35		0x1005d6a18		f9408be5		MOVD 272(RSP), R5
  join.go:35		0x1005d6a1c		f90008a2		MOVD R2, 16(R5)
  join.go:35		0x1005d6a20		f0004f1b		ADRP 10366976(PC), R27
  join.go:35		0x1005d6a24		b94b8366		MOVWU 2944(R27), R6
  join.go:35		0x1005d6a28		34000086		CBZW R6, 4(PC)
  join.go:35		0x1005d6a2c		f94000a6		MOVD (R5), R6
  join.go:35		0x1005d6a30		97eac868		CALL runtime.gcWriteBarrier2(SB)
  join.go:35		0x1005d6a34		a9001b20		STP (R0, R6), (R25)
  join.go:35		0x1005d6a38		f90000a0		MOVD R0, (R5)
  join.go:33		0x1005d6a3c		f9408fe5		MOVD 280(RSP), R5
  join.go:33		0x1005d6a40		f9403fe6		MOVD 120(RSP), R6
  join.go:35		0x1005d6a44		f94033e7		MOVD 96(RSP), R7
  join.go:35		0x1005d6a48		f94083e8		MOVD 256(RSP), R8
  join.go:35		0x1005d6a4c		aa0003e9		MOVD R0, R9
  join.go:35		0x1005d6a50		f9408be0		MOVD 272(RSP), R0
  join.go:35		0x1005d6a54		f9000401		MOVD R1, 8(R0)
  join.go:35		0x1005d6a58		d100042a		SUB $1, R1, R10
  join.go:35		0x1005d6a5c		8b0a1129		ADD R10<<4, R9, R9
  join.go:35		0x1005d6a60		f9000127		MOVD R7, (R9)
  join.go:35		0x1005d6a64		f0004f1b		ADRP 10366976(PC), R27
  join.go:35		0x1005d6a68		b94b8367		MOVWU 2944(R27), R7
  join.go:35		0x1005d6a6c		34000087		CBZW R7, 4(PC)
  join.go:35		0x1005d6a70		f9400527		MOVD 8(R9), R7
  join.go:35		0x1005d6a74		97eac857		CALL runtime.gcWriteBarrier2(SB)
  join.go:35		0x1005d6a78		a9001f28		STP (R8, R7), (R25)
  join.go:35		0x1005d6a7c		f9000528		MOVD R8, 8(R9)
  join.go:35		0x1005d6a80		17ffffd2		JMP -46(PC)
  guard.go:93		0x1005d6a84		f940dfe2		MOVD 440(RSP), R2
  guard.go:93		0x1005d6a88		d0004880		ADRP 9510912(PC), R0
  guard.go:93		0x1005d6a8c		91000000		ADD $0, R0, R0
  guard.go:93		0x1005d6a90		f9408be1		MOVD 272(RSP), R1
  boundary.go:471	0x1005d6a94		17ffffca		JMP -54(PC)
  state.go:550		0x1005d6a98		97eac902		CALL runtime.panicBounds(SB)
  state.go:550		0x1005d6a9c		d503201f		NOOP
  guard.go:66		0x1005d6aa0		a90087e0		STP (R0, R1), 8(RSP)
  guard.go:66		0x1005d6aa4		a9018fe2		STP (R2, R3), 24(RSP)
  guard.go:66		0x1005d6aa8		a90297e4		STP (R4, R5), 40(RSP)
  guard.go:66		0x1005d6aac		f9001fe6		MOVD R6, 56(RSP)
  guard.go:66		0x1005d6ab0		aa1e03e3		MOVD R30, R3
  guard.go:66		0x1005d6ab4		97eac0b7		CALL runtime.morestack_noctxt.abi0(SB)
  guard.go:66		0x1005d6ab8		a94087e0		LDP 8(RSP), (R0, R1)
  guard.go:66		0x1005d6abc		a9418fe2		LDP 24(RSP), (R2, R3)
  guard.go:66		0x1005d6ac0		a94297e4		LDP 40(RSP), (R4, R5)
  guard.go:66		0x1005d6ac4		f9401fe6		MOVD 56(RSP), R6
  guard.go:66		0x1005d6ac8		17fffe26		JMP github.com/MontFerret/ferret/v2/pkg/vm.(*execState).iterate(SB)
  guard.go:66		0x1005d6acc		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/stdlib/collections.reverseList(SB) $scratch/w/H/pkg/stdlib/collections/reverse.go
  reverse.go:38		0x1006033e0		f9400b90		MOVD 16(R28), R16
  reverse.go:38		0x1006033e4		d10103f1		SUB $64, RSP, R17
  reverse.go:38		0x1006033e8		eb10023f		CMP R16, R17
  reverse.go:38		0x1006033ec		54001b49		BLS 218(PC)
  reverse.go:38		0x1006033f0		f8140ffe		MOVD.W R30, -192(RSP)
  reverse.go:38		0x1006033f4		f81f83fd		MOVD R29, -8(RSP)
  reverse.go:38		0x1006033f8		d10023fd		SUB $8, RSP, R29
  reverse.go:38		0x1006033fc		f9005bff		MOVD ZR, 176(RSP)
  reverse.go:40		0x100603400		f90067e0		MOVD R0, 200(RSP)
  reverse.go:40		0x100603404		f90073e3		MOVD R3, 224(RSP)
  reverse.go:40		0x100603408		f9006fe2		MOVD R2, 216(RSP)
  reverse.go:40		0x10060340c		f9006be1		MOVD R1, 208(RSP)
  reverse.go:38		0x100603410		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:38		0x100603414		a9067fff		STP (ZR, ZR), 96(RSP)
  reverse.go:38		0x100603418		a9087fff		STP (ZR, ZR), 128(RSP)
  reverse.go:39		0x10060341c		f9405444		MOVD 168(R2), R4
  reverse.go:39		0x100603420		aa0103e2		MOVD R1, R2
  reverse.go:39		0x100603424		aa0003e1		MOVD R0, R1
  reverse.go:39		0x100603428		aa0303e0		MOVD R3, R0
  reverse.go:39		0x10060342c		d63f0080		CALL (R4)
  reverse.go:39		0x100603430		a9080be1		STP (R1, R2), 128(RSP)
  reverse.go:40		0x100603434		b5000981		CBNZ R1, 76(PC)
  reverse.go:44		0x100603438		b7f806c0		TBNZ $63, R0, 54(PC)
  reverse.go:39		0x10060343c		f90027e0		MOVD R0, 72(RSP)
  reverse.go:49		0x100603440		f9406fe3		MOVD 216(RSP), R3
  reverse.go:49		0x100603444		d0004764		ADRP 9363456(PC), R4
  reverse.go:49		0x100603448		912f8084		ADD $3040, R4, R4
  reverse.go:49		0x10060344c		eb04007f		CMP R4, R3
  reverse.go:49		0x100603450		540000a1		BNE 5(PC)
  reverse.go:52		0x100603454		aa1f03e2		MOVD ZR, R2
  reverse.go:52		0x100603458		f94067e1		MOVD 200(RSP), R1
  reverse.go:52		0x10060345c		f9406be4		MOVD 208(RSP), R4
  reverse.go:49		0x100603460		14000008		JMP 8(PC)
  reverse.go:50		0x100603464		f94067e0		MOVD 200(RSP), R0
  reverse.go:50		0x100603468		f9406be1		MOVD 208(RSP), R1
  reverse.go:50		0x10060346c		b24003e2		ORR $1, ZR, R2
  reverse.go:50		0x100603470		97ee8228		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB)
  reverse.go:53		0x100603474		f9406fe3		MOVD 216(RSP), R3
  reverse.go:52		0x100603478		aa0103e4		MOVD R1, R4
  reverse.go:52		0x10060347c		aa0003e1		MOVD R0, R1
  reverse.go:52		0x100603480		f9003fe2		MOVD R2, 120(RSP)
  reverse.go:52		0x100603484		f9004be4		MOVD R4, 144(RSP)
  reverse.go:52		0x100603488		f9002fe1		MOVD R1, 88(RSP)
  reverse.go:52		0x10060348c		90000005		ADRP 0(PC), R5
  reverse.go:52		0x100603490		9125c0a5		ADD $2416, R5, R5
  reverse.go:52		0x100603494		a9098be5		STP (R5, R2), 152(RSP)
  reverse.go:52		0x100603498		910203e5		ADD $128, RSP, R5
  reverse.go:52		0x10060349c		f90057e5		MOVD R5, 168(RSP)
  reverse.go:52		0x1006034a0		910263e5		ADD $152, RSP, R5
  reverse.go:52		0x1006034a4		f9005be5		MOVD R5, 176(RSP)
  reverse.go:52		0x1006034a8		b24003e5		ORR $1, ZR, R5
  reverse.go:52		0x1006034ac		3900ffe5		MOVB R5, 63(RSP)
  reverse.go:53		0x1006034b0		f9405c63		MOVD 184(R3), R3
  reverse.go:53		0x1006034b4		f94073e0		MOVD 224(RSP), R0
  reverse.go:53		0x1006034b8		aa0403e2		MOVD R4, R2
  reverse.go:53		0x1006034bc		d63f0060		CALL (R3)
  reverse.go:53		0x1006034c0		a9080fe2		STP (R2, R3), 128(RSP)
  reverse.go:54		0x1006034c4		b50000a2		CBNZ R2, 5(PC)
  reverse.go:53		0x1006034c8		f9003be1		MOVD R1, 112(RSP)
  reverse.go:53		0x1006034cc		f90023e0		MOVD R0, 64(RSP)
  reverse.go:58		0x1006034d0		f94027e2		MOVD 72(RSP), R2
  reverse.go:58		0x1006034d4		14000031		JMP 49(PC)
  reverse.go:55		0x1006034d8		90004abb		ADRP 9781248(PC), R27
  reverse.go:55		0x1006034dc		f9450360		MOVD 2560(R27), R0
  reverse.go:55		0x1006034e0		90004741		ADRP 9338880(PC), R1
  reverse.go:55		0x1006034e4		912d0021		ADD $2880, R1, R1
  reverse.go:55		0x1006034e8		a90603e1		STP (R1, R0), 96(RSP)
  reverse.go:55		0x1006034ec		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:55		0x1006034f0		f9405bfa		MOVD 176(RSP), R26
  reverse.go:55		0x1006034f4		f9400340		MOVD (R26), R0
  reverse.go:55		0x1006034f8		d63f0000		CALL (R0)
  reverse.go:55		0x1006034fc		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:55		0x100603500		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:55		0x100603504		f85f83fd		MOVD -8(RSP), R29
  reverse.go:55		0x100603508		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:55		0x10060350c		d65f03c0		RET
  reverse.go:45		0x100603510		b0004abb		ADRP 9785344(PC), R27
  reverse.go:45		0x100603514		9116c37b		ADD $1456, R27, R27
  reverse.go:45		0x100603518		a9400760		LDP (R27), (R0, R1)
  reverse.go:45		0x10060351c		b0000482		ADRP 593920(PC), R2
  reverse.go:45		0x100603520		9133e442		ADD $3321, R2, R2
  reverse.go:45		0x100603524		d2800283		MOVD $20, R3
  reverse.go:45		0x100603528		97eef4ce		CALL github.com/MontFerret/ferret/v2/pkg/runtime.Error(SB)
  reverse.go:45		0x10060352c		90004abb		ADRP 9781248(PC), R27
  reverse.go:45		0x100603530		f9450364		MOVD 2560(R27), R4
  reverse.go:45		0x100603534		90004745		ADRP 9338880(PC), R5
  reverse.go:45		0x100603538		912d00a5		ADD $2880, R5, R5
  reverse.go:45		0x10060353c		a90613e5		STP (R5, R4), 96(RSP)
  reverse.go:45		0x100603540		a90807e0		STP (R0, R1), 128(RSP)
  reverse.go:45		0x100603544		a94617e4		LDP 96(RSP), (R4, R5)
  reverse.go:45		0x100603548		aa0003e2		MOVD R0, R2
  reverse.go:45		0x10060354c		aa0103e3		MOVD R1, R3
  reverse.go:45		0x100603550		aa0403e0		MOVD R4, R0
  reverse.go:45		0x100603554		aa0503e1		MOVD R5, R1
  reverse.go:45		0x100603558		f85f83fd		MOVD -8(RSP), R29
  reverse.go:45		0x10060355c		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:45		0x100603560		d65f03c0		RET
  reverse.go:41		0x100603564		90004abb		ADRP 9781248(PC), R27
  reverse.go:41		0x100603568		f9450361		MOVD 2560(R27), R1
  reverse.go:41		0x10060356c		90004744		ADRP 9338880(PC), R4
  reverse.go:41		0x100603570		912d0084		ADD $2880, R4, R4
  reverse.go:41		0x100603574		a90607e4		STP (R4, R1), 96(RSP)
  reverse.go:41		0x100603578		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:41		0x10060357c		f94033e0		MOVD 96(RSP), R0
  reverse.go:41		0x100603580		f85f83fd		MOVD -8(RSP), R29
  reverse.go:41		0x100603584		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:41		0x100603588		d65f03c0		RET
  reverse.go:64		0x10060358c		f94023e0		MOVD 64(RSP), R0
  reverse.go:64		0x100603590		f9403be1		MOVD 112(RSP), R1
  reverse.go:58		0x100603594		f9402be2		MOVD 80(RSP), R2
  reverse.go:58		0x100603598		f100005f		CMP $0, R2
  reverse.go:58		0x10060359c		5400062d		BLE 49(PC)
  reverse.go:59		0x1006035a0		f9406fe4		MOVD 216(RSP), R4
  reverse.go:59		0x1006035a4		f9401084		MOVD 32(R4), R4
  reverse.go:59		0x1006035a8		d1000443		SUB $1, R2, R3
  reverse.go:59		0x1006035ac		f9002be3		MOVD R3, 80(RSP)
  reverse.go:59		0x1006035b0		f94073e0		MOVD 224(RSP), R0
  reverse.go:59		0x1006035b4		f9402fe1		MOVD 88(RSP), R1
  reverse.go:59		0x1006035b8		f9404be2		MOVD 144(RSP), R2
  reverse.go:59		0x1006035bc		d63f0080		CALL (R4)
  reverse.go:60		0x1006035c0		b5000322		CBNZ R2, 25(PC)
  reverse.go:64		0x1006035c4		f94023e5		MOVD 64(RSP), R5
  reverse.go:64		0x1006035c8		f9400ca5		MOVD 24(R5), R5
  reverse.go:64		0x1006035cc		f9404be2		MOVD 144(RSP), R2
  reverse.go:64		0x1006035d0		aa0003e3		MOVD R0, R3
  reverse.go:64		0x1006035d4		aa0103e4		MOVD R1, R4
  reverse.go:64		0x1006035d8		f9403be0		MOVD 112(RSP), R0
  reverse.go:64		0x1006035dc		f9402fe1		MOVD 88(RSP), R1
  reverse.go:64		0x1006035e0		d63f00a0		CALL (R5)
  reverse.go:64		0x1006035e4		b4fffd40		CBZ R0, -22(PC)
  reverse.go:65		0x1006035e8		90004abb		ADRP 9781248(PC), R27
  reverse.go:65		0x1006035ec		f9450362		MOVD 2560(R27), R2
  reverse.go:65		0x1006035f0		90004743		ADRP 9338880(PC), R3
  reverse.go:65		0x1006035f4		912d0063		ADD $2880, R3, R3
  reverse.go:65		0x1006035f8		a9060be3		STP (R3, R2), 96(RSP)
  reverse.go:65		0x1006035fc		a90807e0		STP (R0, R1), 128(RSP)
  reverse.go:65		0x100603600		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:65		0x100603604		f9405bfa		MOVD 176(RSP), R26
  reverse.go:65		0x100603608		f9400340		MOVD (R26), R0
  reverse.go:65		0x10060360c		d63f0000		CALL (R0)
  reverse.go:65		0x100603610		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:65		0x100603614		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:65		0x100603618		f85f83fd		MOVD -8(RSP), R29
  reverse.go:65		0x10060361c		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:65		0x100603620		d65f03c0		RET
  reverse.go:61		0x100603624		90004abb		ADRP 9781248(PC), R27
  reverse.go:61		0x100603628		f9450360		MOVD 2560(R27), R0
  reverse.go:61		0x10060362c		90004741		ADRP 9338880(PC), R1
  reverse.go:61		0x100603630		912d0021		ADD $2880, R1, R1
  reverse.go:61		0x100603634		a90603e1		STP (R1, R0), 96(RSP)
  reverse.go:61		0x100603638		a9080fe2		STP (R2, R3), 128(RSP)
  reverse.go:61		0x10060363c		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:61		0x100603640		f9405bfa		MOVD 176(RSP), R26
  reverse.go:61		0x100603644		f9400340		MOVD (R26), R0
  reverse.go:61		0x100603648		d63f0000		CALL (R0)
  reverse.go:61		0x10060364c		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:61		0x100603650		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:61		0x100603654		f85f83fd		MOVD -8(RSP), R29
  reverse.go:61		0x100603658		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:61		0x10060365c		d65f03c0		RET
  reverse.go:69		0x100603660		f9403fe0		MOVD 120(RSP), R0
  reverse.go:69		0x100603664		97ee802f		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.(*Boundary).Complete(SB)
  reverse.go:69		0x100603668		b5000140		CBNZ R0, 10(PC)
  reverse.go:72		0x10060366c		f94023e0		MOVD 64(RSP), R0
  reverse.go:72		0x100603670		b40002e0		CBZ R0, 23(PC)
  reverse.go:72		0x100603674		f9400401		MOVD 8(R0), R1
  reverse.go:72		0x100603678		b0004ac2		ADRP 9801728(PC), R2
  reverse.go:72		0x10060367c		91140042		ADD $1280, R2, R2
  reverse.go:72		0x100603680		c8dffc43		LDAR (R2), R3
  reverse.go:72		0x100603684		b9401004		MOVWU 16(R0), R4
  reverse.go:72		0x100603688		f9400065		MOVD (R3), R5
  reverse.go:72		0x10060368c		1400001c		JMP 28(PC)
  reverse.go:70		0x100603690		90004abb		ADRP 9781248(PC), R27
  reverse.go:70		0x100603694		f9450362		MOVD 2560(R27), R2
  reverse.go:70		0x100603698		90004743		ADRP 9338880(PC), R3
  reverse.go:70		0x10060369c		912d0063		ADD $2880, R3, R3
  reverse.go:70		0x1006036a0		a9060be3		STP (R3, R2), 96(RSP)
  reverse.go:70		0x1006036a4		a90807e0		STP (R0, R1), 128(RSP)
  reverse.go:70		0x1006036a8		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:70		0x1006036ac		f9405bfa		MOVD 176(RSP), R26
  reverse.go:70		0x1006036b0		f9400340		MOVD (R26), R0
  reverse.go:70		0x1006036b4		d63f0000		CALL (R0)
  reverse.go:70		0x1006036b8		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:70		0x1006036bc		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:70		0x1006036c0		f85f83fd		MOVD -8(RSP), R29
  reverse.go:70		0x1006036c4		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:70		0x1006036c8		d65f03c0		RET
  reverse.go:72		0x1006036cc		f9403be1		MOVD 112(RSP), R1
  reverse.go:72		0x1006036d0		a90607e0		STP (R0, R1), 96(RSP)
  reverse.go:72		0x1006036d4		a9087fff		STP (ZR, ZR), 128(RSP)
  reverse.go:72		0x1006036d8		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:72		0x1006036dc		f9405bfa		MOVD 176(RSP), R26
  reverse.go:72		0x1006036e0		f9400340		MOVD (R26), R0
  reverse.go:72		0x1006036e4		d63f0000		CALL (R0)
  reverse.go:72		0x1006036e8		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:72		0x1006036ec		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:72		0x1006036f0		f85f83fd		MOVD -8(RSP), R29
  reverse.go:72		0x1006036f4		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:72		0x1006036f8		d65f03c0		RET
  reverse.go:72		0x1006036fc		8a050086		AND R5, R4, R6
  reverse.go:72		0x100603700		d37cecc6		LSL $4, R6, R6
  reverse.go:72		0x100603704		910020c6		ADD $8, R6, R6
  reverse.go:72		0x100603708		f8666867		MOVD (R3)(R6), R7
  reverse.go:72		0x10060370c		8b060066		ADD R6, R3, R6
  reverse.go:72		0x100603710		eb0100ff		CMP R1, R7
  reverse.go:72		0x100603714		540000c0		BEQ 6(PC)
  reverse.go:72		0x100603718		91000484		ADD $1, R4, R4
  reverse.go:72		0x10060371c		b5ffff07		CBNZ R7, -8(PC)
  reverse.go:72		0x100603720		aa0203e0		MOVD R2, R0
  reverse.go:72		0x100603724		97e84e43		CALL runtime.typeAssert(SB)
  reverse.go:72		0x100603728		17ffffe9		JMP -23(PC)
  reverse.go:72		0x10060372c		f94004c0		MOVD 8(R6), R0
  reverse.go:72		0x100603730		17ffffe7		JMP -25(PC)
  reverse.go:72		0x100603734		97e909a3		CALL runtime.deferreturn(SB)
  reverse.go:72		0x100603738		f94033e0		MOVD 96(RSP), R0
  reverse.go:72		0x10060373c		f94037e1		MOVD 104(RSP), R1
  reverse.go:72		0x100603740		f94043e2		MOVD 128(RSP), R2
  reverse.go:72		0x100603744		f94047e3		MOVD 136(RSP), R3
  reverse.go:72		0x100603748		f85f83fd		MOVD -8(RSP), R29
  reverse.go:72		0x10060374c		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:72		0x100603750		d65f03c0		RET
  reverse.go:38		0x100603754		a90087e0		STP (R0, R1), 8(RSP)
  reverse.go:38		0x100603758		a9018fe2		STP (R2, R3), 24(RSP)
  reverse.go:38		0x10060375c		aa1e03e3		MOVD R30, R3
  reverse.go:38		0x100603760		97ea0d8c		CALL runtime.morestack_noctxt.abi0(SB)
  reverse.go:38		0x100603764		a94087e0		LDP 8(RSP), (R0, R1)
  reverse.go:38		0x100603768		a9418fe2		LDP 24(RSP), (R2, R3)
  reverse.go:38		0x10060376c		17ffff1d		JMP github.com/MontFerret/ferret/v2/pkg/stdlib/collections.reverseList(SB)
