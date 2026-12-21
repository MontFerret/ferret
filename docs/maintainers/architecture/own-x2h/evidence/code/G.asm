TEXT github.com/MontFerret/ferret/v2/pkg/internal/lifetime.lookup(SB) $scratch/w/G/pkg/internal/lifetime/boundary.go
  boundary.go:139	0x1001a3c40		f9400b90		MOVD 16(R28), R16
  boundary.go:139	0x1001a3c44		eb3063ff		CMP R16, RSP
  boundary.go:139	0x1001a3c48		540005c9		BLS 46(PC)
  boundary.go:139	0x1001a3c4c		f81d0ffe		MOVD.W R30, -48(RSP)
  boundary.go:139	0x1001a3c50		f81f83fd		MOVD R29, -8(RSP)
  boundary.go:139	0x1001a3c54		d10023fd		SUB $8, RSP, R29
  boundary.go:139	0x1001a3c58		f9001fe0		MOVD R0, 56(RSP)
  boundary.go:139	0x1001a3c5c		f90023e1		MOVD R1, 64(RSP)
  boundary.go:140	0x1001a3c60		b4000460		CBZ R0, 35(PC)
  boundary.go:141	0x1001a3c64		f9401803		MOVD 48(R0), R3
  boundary.go:141	0x1001a3c68		aa0103e0		MOVD R1, R0
  boundary.go:141	0x1001a3c6c		f00064e1		ADRP 13234176(PC), R1
  boundary.go:141	0x1001a3c70		9131c021		ADD $3184, R1, R1
  boundary.go:141	0x1001a3c74		d00070a2		ADRP 14770176(PC), R2
  boundary.go:141	0x1001a3c78		91180042		ADD $1536, R2, R2
  boundary.go:141	0x1001a3c7c		d63f0060		CALL (R3)
  boundary.go:141	0x1001a3c80		b4000360		CBZ R0, 27(PC)
  boundary.go:141	0x1001a3c84		b9401002		MOVWU 16(R0), R2
  boundary.go:141	0x1001a3c88		d2953c83		MOVD $43492, R3
  boundary.go:141	0x1001a3c8c		f2a2f883		MOVK $(6084<<16), R3
  boundary.go:141	0x1001a3c90		6b03005f		CMPW R3, R2
  boundary.go:141	0x1001a3c94		54000121		BNE 9(PC)
  boundary.go:142	0x1001a3c98		d0005f82		ADRP 12525568(PC), R2
  boundary.go:142	0x1001a3c9c		912a0042		ADD $2688, R2, R2
  boundary.go:142	0x1001a3ca0		eb02001f		CMP R2, R0
  boundary.go:142	0x1001a3ca4		54000241		BNE 18(PC)
  boundary.go:143	0x1001a3ca8		f9400c20		MOVD 24(R1), R0
  boundary.go:143	0x1001a3cac		f85f83fd		MOVD -8(RSP), R29
  boundary.go:143	0x1001a3cb0		f84307fe		MOVD.P 48(RSP), R30
  boundary.go:143	0x1001a3cb4		d65f03c0		RET
  boundary.go:141	0x1001a3cb8		d2874083		MOVD $14852, R3
  boundary.go:141	0x1001a3cbc		f2a17b63		MOVK $(3035<<16), R3
  boundary.go:141	0x1001a3cc0		2b03005f		CMNW R3, R2
  boundary.go:141	0x1001a3cc4		54000141		BNE 10(PC)
  boundary.go:144	0x1001a3cc8		d0005f82		ADRP 12525568(PC), R2
  boundary.go:144	0x1001a3ccc		9131a042		ADD $3176, R2, R2
  boundary.go:144	0x1001a3cd0		eb02001f		CMP R2, R0
  boundary.go:144	0x1001a3cd4		540000c1		BNE 6(PC)
  boundary.go:145	0x1001a3cd8		aa0103e0		MOVD R1, R0
  boundary.go:145	0x1001a3cdc		aa1f03e1		MOVD ZR, R1
  boundary.go:145	0x1001a3ce0		f85f83fd		MOVD -8(RSP), R29
  boundary.go:145	0x1001a3ce4		f84307fe		MOVD.P 48(RSP), R30
  boundary.go:145	0x1001a3ce8		d65f03c0		RET
  boundary.go:148	0x1001a3cec		aa1f03e0		MOVD ZR, R0
  boundary.go:148	0x1001a3cf0		aa1f03e1		MOVD ZR, R1
  boundary.go:148	0x1001a3cf4		f85f83fd		MOVD -8(RSP), R29
  boundary.go:148	0x1001a3cf8		f84307fe		MOVD.P 48(RSP), R30
  boundary.go:148	0x1001a3cfc		d65f03c0		RET
  boundary.go:139	0x1001a3d00		a90087e0		STP (R0, R1), 8(RSP)
  boundary.go:139	0x1001a3d04		aa1e03e3		MOVD R30, R3
  boundary.go:139	0x1001a3d08		97fb8c22		CALL runtime.morestack_noctxt.abi0(SB)
  boundary.go:139	0x1001a3d0c		a94087e0		LDP 8(RSP), (R0, R1)
  boundary.go:139	0x1001a3d10		17ffffcc		JMP github.com/MontFerret/ferret/v2/pkg/internal/lifetime.lookup(SB)
  boundary.go:139	0x1001a3d14		00000000		?
  boundary.go:139	0x1001a3d18		00000000		?
  boundary.go:139	0x1001a3d1c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB) $scratch/w/G/pkg/internal/lifetime/boundary.go
  boundary.go:150	0x1001a3d20		f9400b90		MOVD 16(R28), R16
  boundary.go:150	0x1001a3d24		eb3063ff		CMP R16, RSP
  boundary.go:150	0x1001a3d28		54000609		BLS 48(PC)
  boundary.go:150	0x1001a3d2c		f81b0ffe		MOVD.W R30, -80(RSP)
  boundary.go:150	0x1001a3d30		f81f83fd		MOVD R29, -8(RSP)
  boundary.go:150	0x1001a3d34		d10023fd		SUB $8, RSP, R29
  boundary.go:151	0x1001a3d38		3901a3e2		MOVB R2, 104(RSP)
  boundary.go:151	0x1001a3d3c		f90033e1		MOVD R1, 96(RSP)
  boundary.go:151	0x1001a3d40		f9002fe0		MOVD R0, 88(RSP)
  boundary.go:151	0x1001a3d44		97ffffbf		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.lookup(SB)
  boundary.go:151	0x1001a3d48		b4000440		CBZ R0, 34(PC)
  boundary.go:151	0x1001a3d4c		f90023e1		MOVD R1, 64(RSP)
  boundary.go:151	0x1001a3d50		f9001fe0		MOVD R0, 56(RSP)
  boundary.go:152	0x1001a3d54		b27c07e0		ORR $48, ZR, R0
  boundary.go:152	0x1001a3d58		90006841		ADRP 13664256(PC), R1
  boundary.go:152	0x1001a3d5c		9112a021		ADD $1192, R1, R1
  boundary.go:152	0x1001a3d60		b24003e2		ORR $1, ZR, R2
  boundary.go:152	0x1001a3d64		97f9dfd7		CALL runtime.mallocgcSmallScanNoHeaderSC5(SB)
  boundary.go:152	0x1001a3d68		f9402fe3		MOVD 88(RSP), R3
  boundary.go:152	0x1001a3d6c		f9000003		MOVD R3, (R0)
  boundary.go:152	0x1001a3d70		d00070bb		ADRP 14770176(PC), R27
  boundary.go:152	0x1001a3d74		b94b8363		MOVWU 2944(R27), R3
  boundary.go:152	0x1001a3d78		350000a3		CBNZW R3, 5(PC)
  boundary.go:152	0x1001a3d7c		f94033e3		MOVD 96(RSP), R3
  boundary.go:152	0x1001a3d80		f94023e4		MOVD 64(RSP), R4
  boundary.go:152	0x1001a3d84		f9401fe5		MOVD 56(RSP), R5
  boundary.go:152	0x1001a3d88		14000007		JMP 7(PC)
  boundary.go:152	0x1001a3d8c		97fb9395		CALL runtime.gcWriteBarrier3(SB)
  boundary.go:152	0x1001a3d90		f94033e3		MOVD 96(RSP), R3
  boundary.go:152	0x1001a3d94		f94023e4		MOVD 64(RSP), R4
  boundary.go:152	0x1001a3d98		a9001323		STP (R3, R4), (R25)
  boundary.go:152	0x1001a3d9c		f9401fe5		MOVD 56(RSP), R5
  boundary.go:152	0x1001a3da0		f9000b25		MOVD R5, 16(R25)
  boundary.go:152	0x1001a3da4		a9009003		STP (R3, R4), 8(R0)
  boundary.go:152	0x1001a3da8		f9000c05		MOVD R5, 24(R0)
  boundary.go:152	0x1001a3dac		3941a3e3		MOVBU 104(RSP), R3
  boundary.go:152	0x1001a3db0		3900b003		MOVB R3, 44(R0)
  boundary.go:153	0x1001a3db4		aa0003e1		MOVD R0, R1
  boundary.go:153	0x1001a3db8		aa0103e2		MOVD R1, R2
  boundary.go:153	0x1001a3dbc		b0006a40		ADRP 13930496(PC), R0
  boundary.go:153	0x1001a3dc0		913ae000		ADD $3768, R0, R0
  boundary.go:153	0x1001a3dc4		f85f83fd		MOVD -8(RSP), R29
  boundary.go:153	0x1001a3dc8		f84507fe		MOVD.P 80(RSP), R30
  boundary.go:153	0x1001a3dcc		d65f03c0		RET
  boundary.go:155	0x1001a3dd0		f9402fe0		MOVD 88(RSP), R0
  boundary.go:155	0x1001a3dd4		f94033e1		MOVD 96(RSP), R1
  boundary.go:155	0x1001a3dd8		aa1f03e2		MOVD ZR, R2
  boundary.go:155	0x1001a3ddc		f85f83fd		MOVD -8(RSP), R29
  boundary.go:155	0x1001a3de0		f84507fe		MOVD.P 80(RSP), R30
  boundary.go:155	0x1001a3de4		d65f03c0		RET
  boundary.go:150	0x1001a3de8		a90087e0		STP (R0, R1), 8(RSP)
  boundary.go:150	0x1001a3dec		390063e2		MOVB R2, 24(RSP)
  boundary.go:150	0x1001a3df0		aa1e03e3		MOVD R30, R3
  boundary.go:150	0x1001a3df4		97fb8be7		CALL runtime.morestack_noctxt.abi0(SB)
  boundary.go:150	0x1001a3df8		a94087e0		LDP 8(RSP), (R0, R1)
  boundary.go:150	0x1001a3dfc		394063e2		MOVBU 24(RSP), R2
  boundary.go:150	0x1001a3e00		17ffffc8		JMP github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB)
  boundary.go:150	0x1001a3e04		00000000		?
  boundary.go:150	0x1001a3e08		00000000		?
  boundary.go:150	0x1001a3e0c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/internal/lifetime.(*Boundary).Enter(SB) $scratch/w/G/pkg/internal/lifetime/boundary.go
  boundary.go:161	0x1001a3e10		f9400b90		MOVD 16(R28), R16
  boundary.go:161	0x1001a3e14		eb3063ff		CMP R16, RSP
  boundary.go:161	0x1001a3e18		540005a9		BLS 45(PC)
  boundary.go:161	0x1001a3e1c		f81e0ffe		MOVD.W R30, -32(RSP)
  boundary.go:161	0x1001a3e20		f81f83fd		MOVD R29, -8(RSP)
  boundary.go:161	0x1001a3e24		d10023fd		SUB $8, RSP, R29
  boundary.go:163	0x1001a3e28		f90017e0		MOVD R0, 40(RSP)
  boundary.go:163	0x1001a3e2c		f90023e3		MOVD R3, 64(RSP)
  boundary.go:163	0x1001a3e30		390123e4		MOVB R4, 72(RSP)
  boundary.go:163	0x1001a3e34		f9001fe2		MOVD R2, 56(RSP)
  boundary.go:163	0x1001a3e38		f9001be1		MOVD R1, 48(RSP)
  boundary.go:162	0x1001a3e3c		aa0103e0		MOVD R1, R0
  boundary.go:162	0x1001a3e40		aa0203e1		MOVD R2, R1
  boundary.go:162	0x1001a3e44		97ffff7f		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.lookup(SB)
  boundary.go:163	0x1001a3e48		b40003a0		CBZ R0, 29(PC)
  boundary.go:166	0x1001a3e4c		f94023e2		MOVD 64(RSP), R2
  boundary.go:166	0x1001a3e50		b4000062		CBZ R2, 3(PC)
  boundary.go:167	0x1001a3e54		f9400c40		MOVD 24(R2), R0
  boundary.go:167	0x1001a3e58		14000002		JMP 2(PC)
  boundary.go:169	0x1001a3e5c		aa0103e2		MOVD R1, R2
  boundary.go:169	0x1001a3e60		f9401be1		MOVD 48(RSP), R1
  boundary.go:169	0x1001a3e64		f94017e3		MOVD 40(RSP), R3
  boundary.go:169	0x1001a3e68		f9000061		MOVD R1, (R3)
  boundary.go:169	0x1001a3e6c		d00070bb		ADRP 14770176(PC), R27
  boundary.go:169	0x1001a3e70		b94b8361		MOVWU 2944(R27), R1
  boundary.go:169	0x1001a3e74		35000061		CBNZW R1, 3(PC)
  boundary.go:169	0x1001a3e78		f9401fe6		MOVD 56(RSP), R6
  boundary.go:169	0x1001a3e7c		14000008		JMP 8(PC)
  boundary.go:169	0x1001a3e80		a9409061		LDP 8(R3), (R1, R4)
  boundary.go:169	0x1001a3e84		f9400c65		MOVD 24(R3), R5
  boundary.go:169	0x1001a3e88		97fb9362		CALL runtime.gcWriteBarrier6(SB)
  boundary.go:169	0x1001a3e8c		f9401fe6		MOVD 56(RSP), R6
  boundary.go:169	0x1001a3e90		a9000726		STP (R6, R1), (R25)
  boundary.go:169	0x1001a3e94		a9011322		STP (R2, R4), 16(R25)
  boundary.go:169	0x1001a3e98		a9021720		STP (R0, R5), 32(R25)
  boundary.go:169	0x1001a3e9c		a9008866		STP (R6, R2), 8(R3)
  boundary.go:169	0x1001a3ea0		f9000c60		MOVD R0, 24(R3)
  boundary.go:169	0x1001a3ea4		394123e1		MOVBU 72(RSP), R1
  boundary.go:169	0x1001a3ea8		3900b061		MOVB R1, 44(R3)
  boundary.go:170	0x1001a3eac		b24003e0		ORR $1, ZR, R0
  boundary.go:170	0x1001a3eb0		f85f83fd		MOVD -8(RSP), R29
  boundary.go:170	0x1001a3eb4		f84207fe		MOVD.P 32(RSP), R30
  boundary.go:170	0x1001a3eb8		d65f03c0		RET
  boundary.go:164	0x1001a3ebc		aa1f03e0		MOVD ZR, R0
  boundary.go:164	0x1001a3ec0		f85f83fd		MOVD -8(RSP), R29
  boundary.go:164	0x1001a3ec4		f84207fe		MOVD.P 32(RSP), R30
  boundary.go:164	0x1001a3ec8		d65f03c0		RET
  boundary.go:161	0x1001a3ecc		a90087e0		STP (R0, R1), 8(RSP)
  boundary.go:161	0x1001a3ed0		a9018fe2		STP (R2, R3), 24(RSP)
  boundary.go:161	0x1001a3ed4		3900a3e4		MOVB R4, 40(RSP)
  boundary.go:161	0x1001a3ed8		aa1e03e3		MOVD R30, R3
  boundary.go:161	0x1001a3edc		97fb8bad		CALL runtime.morestack_noctxt.abi0(SB)
  boundary.go:161	0x1001a3ee0		a94087e0		LDP 8(RSP), (R0, R1)
  boundary.go:161	0x1001a3ee4		a9418fe2		LDP 24(RSP), (R2, R3)
  boundary.go:161	0x1001a3ee8		3940a3e4		MOVBU 40(RSP), R4
  boundary.go:161	0x1001a3eec		17ffffc9		JMP github.com/MontFerret/ferret/v2/pkg/internal/lifetime.(*Boundary).Enter(SB)

TEXT github.com/MontFerret/ferret/v2/pkg/runtime.ForEach(SB) $scratch/w/G/pkg/runtime/iterator.go
  iterator.go:26	0x1001c5400		f9400b90		MOVD 16(R28), R16
  iterator.go:26	0x1001c5404		eb3063ff		CMP R16, RSP
  iterator.go:26	0x1001c5408		54000bc9		BLS 94(PC)
  iterator.go:26	0x1001c540c		f8180ffe		MOVD.W R30, -128(RSP)
  iterator.go:26	0x1001c5410		f81f83fd		MOVD R29, -8(RSP)
  iterator.go:26	0x1001c5414		d10023fd		SUB $8, RSP, R29
  iterator.go:26	0x1001c5418		f90047e0		MOVD R0, 136(RSP)
  iterator.go:26	0x1001c541c		f9004be1		MOVD R1, 144(RSP)
  iterator.go:26	0x1001c5420		f9003bff		MOVD ZR, 112(RSP)
  iterator.go:29	0x1001c5424		f90057e4		MOVD R4, 168(RSP)
  iterator.go:29	0x1001c5428		f9004fe2		MOVD R2, 152(RSP)
  iterator.go:29	0x1001c542c		f90053e3		MOVD R3, 160(RSP)
  iterator.go:26	0x1001c5430		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:26	0x1001c5434		a9047fff		STP (ZR, ZR), 64(RSP)
  iterator.go:29	0x1001c5438		b40003c2		CBZ R2, 30(PC)
  iterator.go:29	0x1001c543c		b9401045		MOVWU 16(R2), R5
  iterator.go:29	0x1001c5440		d28c0ae6		MOVD $24663, R6
  iterator.go:29	0x1001c5444		f2a2d866		MOVK $(5827<<16), R6
  iterator.go:29	0x1001c5448		6b0600bf		CMPW R6, R5
  iterator.go:29	0x1001c544c		540000c1		BNE 6(PC)
  iterator.go:30	0x1001c5450		f0006905		ADRP 13774848(PC), R5
  iterator.go:30	0x1001c5454		911200a5		ADD $1152, R5, R5
  iterator.go:30	0x1001c5458		eb05005f		CMP R5, R2
  iterator.go:30	0x1001c545c		54000260		BEQ 19(PC)
  iterator.go:30	0x1001c5460		14000014		JMP 20(PC)
  iterator.go:29	0x1001c5464		d28bd8e6		MOVD $24263, R6
  iterator.go:29	0x1001c5468		f2a6d806		MOVK $(14016<<16), R6
  iterator.go:29	0x1001c546c		6b0600bf		CMPW R6, R5
  iterator.go:29	0x1001c5470		540000c1		BNE 6(PC)
  iterator.go:30	0x1001c5474		f0006905		ADRP 13774848(PC), R5
  iterator.go:30	0x1001c5478		911180a5		ADD $1120, R5, R5
  iterator.go:30	0x1001c547c		eb05005f		CMP R5, R2
  iterator.go:30	0x1001c5480		54000140		BEQ 10(PC)
  iterator.go:30	0x1001c5484		1400000b		JMP 11(PC)
  iterator.go:29	0x1001c5488		d28b2f06		MOVD $22904, R6
  iterator.go:29	0x1001c548c		f2a8cd26		MOVK $(18025<<16), R6
  iterator.go:29	0x1001c5490		2b0600bf		CMNW R6, R5
  iterator.go:29	0x1001c5494		540000e1		BNE 7(PC)
  iterator.go:30	0x1001c5498		f0006905		ADRP 13774848(PC), R5
  iterator.go:30	0x1001c549c		911100a5		ADD $1088, R5, R5
  iterator.go:30	0x1001c54a0		eb05005f		CMP R5, R2
  iterator.go:30	0x1001c54a4		54000061		BNE 3(PC)
  iterator.go:35	0x1001c54a8		aa1f03e5		MOVD ZR, R5
  iterator.go:29	0x1001c54ac		14000006		JMP 6(PC)
  iterator.go:32	0x1001c54b0		aa1f03e2		MOVD ZR, R2
  iterator.go:32	0x1001c54b4		97ff7a1b		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB)
  iterator.go:36	0x1001c54b8		f94053e3		MOVD 160(RSP), R3
  iterator.go:35	0x1001c54bc		aa0203e5		MOVD R2, R5
  iterator.go:36	0x1001c54c0		f9404fe2		MOVD 152(RSP), R2
  iterator.go:35	0x1001c54c4		f9002be1		MOVD R1, 80(RSP)
  iterator.go:35	0x1001c54c8		f9001fe0		MOVD R0, 56(RSP)
  iterator.go:35	0x1001c54cc		b0000064		ADRP 53248(PC), R4
  iterator.go:35	0x1001c54d0		91384084		ADD $3600, R4, R4
  iterator.go:35	0x1001c54d4		a90597e4		STP (R4, R5), 88(RSP)
  iterator.go:35	0x1001c54d8		910103e4		ADD $64, RSP, R4
  iterator.go:35	0x1001c54dc		f90037e4		MOVD R4, 104(RSP)
  iterator.go:35	0x1001c54e0		910163e4		ADD $88, RSP, R4
  iterator.go:35	0x1001c54e4		f9003be4		MOVD R4, 112(RSP)
  iterator.go:35	0x1001c54e8		b24003e4		ORR $1, ZR, R4
  iterator.go:35	0x1001c54ec		3900dfe4		MOVB R4, 55(RSP)
  iterator.go:36	0x1001c54f0		f9400c44		MOVD 24(R2), R4
  iterator.go:36	0x1001c54f4		aa0103e2		MOVD R1, R2
  iterator.go:36	0x1001c54f8		aa0003e1		MOVD R0, R1
  iterator.go:36	0x1001c54fc		aa0303e0		MOVD R3, R0
  iterator.go:36	0x1001c5500		d63f0080		CALL (R4)
  iterator.go:36	0x1001c5504		a9040fe2		STP (R2, R3), 64(RSP)
  iterator.go:37	0x1001c5508		b4000122		CBZ R2, 9(PC)
  iterator.go:38	0x1001c550c		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:38	0x1001c5510		f9403bfa		MOVD 112(RSP), R26
  iterator.go:38	0x1001c5514		f9400340		MOVD (R26), R0
  iterator.go:38	0x1001c5518		d63f0000		CALL (R0)
  iterator.go:38	0x1001c551c		a94407e0		LDP 64(RSP), (R0, R1)
  iterator.go:38	0x1001c5520		f85f83fd		MOVD -8(RSP), R29
  iterator.go:38	0x1001c5524		f84807fe		MOVD.P 128(RSP), R30
  iterator.go:38	0x1001c5528		d65f03c0		RET
  iterator.go:40	0x1001c552c		aa0003e2		MOVD R0, R2
  iterator.go:40	0x1001c5530		aa0103e3		MOVD R1, R3
  iterator.go:40	0x1001c5534		f94057e4		MOVD 168(RSP), R4
  iterator.go:40	0x1001c5538		f9401fe0		MOVD 56(RSP), R0
  iterator.go:40	0x1001c553c		f9402be1		MOVD 80(RSP), R1
  iterator.go:40	0x1001c5540		9400001c		CALL github.com/MontFerret/ferret/v2/pkg/runtime.ForEachIter(SB)
  iterator.go:40	0x1001c5544		a90407e0		STP (R0, R1), 64(RSP)
  iterator.go:40	0x1001c5548		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:40	0x1001c554c		f9403bfa		MOVD 112(RSP), R26
  iterator.go:40	0x1001c5550		f9400345		MOVD (R26), R5
  iterator.go:40	0x1001c5554		d63f00a0		CALL (R5)
  iterator.go:40	0x1001c5558		a94407e0		LDP 64(RSP), (R0, R1)
  iterator.go:40	0x1001c555c		f85f83fd		MOVD -8(RSP), R29
  iterator.go:40	0x1001c5560		f84807fe		MOVD.P 128(RSP), R30
  iterator.go:40	0x1001c5564		d65f03c0		RET
  iterator.go:40	0x1001c5568		97fa0216		CALL runtime.deferreturn(SB)
  iterator.go:40	0x1001c556c		f94023e0		MOVD 64(RSP), R0
  iterator.go:40	0x1001c5570		f94027e1		MOVD 72(RSP), R1
  iterator.go:40	0x1001c5574		f85f83fd		MOVD -8(RSP), R29
  iterator.go:40	0x1001c5578		f84807fe		MOVD.P 128(RSP), R30
  iterator.go:40	0x1001c557c		d65f03c0		RET
  iterator.go:26	0x1001c5580		a90087e0		STP (R0, R1), 8(RSP)
  iterator.go:26	0x1001c5584		a9018fe2		STP (R2, R3), 24(RSP)
  iterator.go:26	0x1001c5588		f90017e4		MOVD R4, 40(RSP)
  iterator.go:26	0x1001c558c		aa1e03e3		MOVD R30, R3
  iterator.go:26	0x1001c5590		97fb0600		CALL runtime.morestack_noctxt.abi0(SB)
  iterator.go:26	0x1001c5594		a94087e0		LDP 8(RSP), (R0, R1)
  iterator.go:26	0x1001c5598		a9418fe2		LDP 24(RSP), (R2, R3)
  iterator.go:26	0x1001c559c		f94017e4		MOVD 40(RSP), R4
  iterator.go:26	0x1001c55a0		17ffff98		JMP github.com/MontFerret/ferret/v2/pkg/runtime.ForEach(SB)
  iterator.go:26	0x1001c55a4		00000000		?
  iterator.go:26	0x1001c55a8		00000000		?
  iterator.go:26	0x1001c55ac		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/vm.(*execState).iterate(SB) $scratch/w/G/pkg/vm/guard.go
  guard.go:66		0x1005d63c0		f9400b90		MOVD 16(R28), R16
  guard.go:66		0x1005d63c4		d104c3f1		SUB $304, RSP, R17
  guard.go:66		0x1005d63c8		eb10023f		CMP R16, R17
  guard.go:66		0x1005d63cc		540031a9		BLS 397(PC)
  guard.go:66		0x1005d63d0		d106c3f4		SUB $432, RSP, R20
  guard.go:66		0x1005d63d4		a93ffa9d		STP (R29, R30), -8(R20)
  guard.go:66		0x1005d63d8		9100029f		MOVD R20, RSP
  guard.go:66		0x1005d63dc		d10023fd		SUB $8, RSP, R29
  guard.go:68		0x1005d63e0		f900dfe0		MOVD R0, 440(RSP)
  guard.go:68		0x1005d63e4		f900f3e5		MOVD R5, 480(RSP)
  guard.go:68		0x1005d63e8		f900f7e6		MOVD R6, 488(RSP)
  guard.go:68		0x1005d63ec		f900efe4		MOVD R4, 472(RSP)
  guard.go:68		0x1005d63f0		f900e7e2		MOVD R2, 456(RSP)
  guard.go:68		0x1005d63f4		f900e3e1		MOVD R1, 448(RSP)
  guard.go:68		0x1005d63f8		f900ebe3		MOVD R3, 464(RSP)
  guard.go:67		0x1005d63fc		f9401401		MOVD 40(R0), R1
  guard.go:67		0x1005d6400		90004040		ADRP 8421376(PC), R0
  guard.go:67		0x1005d6404		91192000		ADD $1608, R0, R0
  guard.go:67		0x1005d6408		aa0503e2		MOVD R5, R2
  guard.go:67		0x1005d640c		97e8c7e1		CALL runtime.mapaccess2_fast64(SB)
  guard.go:67		0x1005d6410		f9400003		MOVD (R0), R3
  guard.go:68		0x1005d6414		36002081		TBZ $0, R1, 260(PC)
  guard.go:67		0x1005d6418		f90037e3		MOVD R3, 104(RSP)
  guard.go:71		0x1005d641c		f940ebe0		MOVD 464(RSP), R0
  guard.go:71		0x1005d6420		b4000bc0		CBZ R0, 94(PC)
  guard.go:71		0x1005d6424		b9401004		MOVWU 16(R0), R4
  guard.go:71		0x1005d6428		d28c0ae5		MOVD $24663, R5
  guard.go:71		0x1005d642c		f2a2d865		MOVK $(5827<<16), R5
  guard.go:71		0x1005d6430		6b05009f		CMPW R5, R4
  guard.go:71		0x1005d6434		540000c1		BNE 6(PC)
  guard.go:72		0x1005d6438		d0004884		ADRP 9510912(PC), R4
  guard.go:72		0x1005d643c		91120084		ADD $1152, R4, R4
  guard.go:72		0x1005d6440		eb04001f		CMP R4, R0
  guard.go:72		0x1005d6444		54000260		BEQ 19(PC)
  guard.go:72		0x1005d6448		14000054		JMP 84(PC)
  guard.go:71		0x1005d644c		d28bd8e5		MOVD $24263, R5
  guard.go:71		0x1005d6450		f2a6d805		MOVK $(14016<<16), R5
  guard.go:71		0x1005d6454		6b05009f		CMPW R5, R4
  guard.go:71		0x1005d6458		540000c1		BNE 6(PC)
  guard.go:72		0x1005d645c		d0004884		ADRP 9510912(PC), R4
  guard.go:72		0x1005d6460		91118084		ADD $1120, R4, R4
  guard.go:72		0x1005d6464		eb04001f		CMP R4, R0
  guard.go:72		0x1005d6468		54000140		BEQ 10(PC)
  guard.go:72		0x1005d646c		1400004b		JMP 75(PC)
  guard.go:71		0x1005d6470		d28b2f05		MOVD $22904, R5
  guard.go:71		0x1005d6474		f2a8cd25		MOVK $(18025<<16), R5
  guard.go:71		0x1005d6478		2b05009f		CMNW R5, R4
  guard.go:71		0x1005d647c		540008e1		BNE 71(PC)
  guard.go:72		0x1005d6480		d0004884		ADRP 9510912(PC), R4
  guard.go:72		0x1005d6484		91110084		ADD $1088, R4, R4
  guard.go:72		0x1005d6488		eb04001f		CMP R4, R0
  guard.go:72		0x1005d648c		54000861		BNE 67(PC)
  guard.go:73		0x1005d6490		f9400c03		MOVD 24(R0), R3
  guard.go:73		0x1005d6494		f940efe0		MOVD 472(RSP), R0
  guard.go:73		0x1005d6498		f940e3e1		MOVD 448(RSP), R1
  guard.go:73		0x1005d649c		f940e7e2		MOVD 456(RSP), R2
  guard.go:73		0x1005d64a0		d63f0060		CALL (R3)
  guard.go:74		0x1005d64a4		b5000702		CBNZ R2, 56(PC)
  guard.go:73		0x1005d64a8		f90083e3		MOVD R3, 256(RSP)
  guard.go:73		0x1005d64ac		f9003be2		MOVD R2, 112(RSP)
  guard.go:75		0x1005d64b0		d503201f		NOOP
  iterator.go:39	0x1005d64b4		9102e3e3		ADD $184, RSP, R3
  iterator.go:39	0x1005d64b8		a9007c7f		STP (ZR, ZR), (R3)
  iterator.go:39	0x1005d64bc		a9017c7f		STP (ZR, ZR), 16(R3)
  iterator.go:39	0x1005d64c0		a9027c7f		STP (ZR, ZR), 32(R3)
  iterator.go:62	0x1005d64c4		a90b87e0		STP (R0, R1), 184(RSP)
  iterator.go:63	0x1005d64c8		b0004c1b		ADRP 9965568(PC), R27
  iterator.go:63	0x1005d64cc		f9450363		MOVD 2560(R27), R3
  iterator.go:63	0x1005d64d0		b00048a4		ADRP 9523200(PC), R4
  iterator.go:63	0x1005d64d4		912d0084		ADD $2880, R4, R4
  iterator.go:63	0x1005d64d8		a90c8fe4		STP (R4, R3), 200(RSP)
  iterator.go:64	0x1005d64dc		a90d8fe4		STP (R4, R3), 216(RSP)
  iterator.go:38	0x1005d64e0		b27c07e0		ORR $48, ZR, R0
  iterator.go:38	0x1005d64e4		b00043c1		ADRP 8884224(PC), R1
  iterator.go:38	0x1005d64e8		91176021		ADD $1496, R1, R1
  iterator.go:38	0x1005d64ec		b24003e2		ORR $1, ZR, R2
  iterator.go:38	0x1005d64f0		97e915f4		CALL runtime.mallocgcSmallScanNoHeaderSC5(SB)
  iterator.go:39	0x1005d64f4		f0004f1b		ADRP 10366976(PC), R27
  iterator.go:39	0x1005d64f8		b94b8363		MOVWU 2944(R27), R3
  iterator.go:39	0x1005d64fc		34000103		CBZW R3, 8(PC)
  iterator.go:38	0x1005d6500		f90077e0		MOVD R0, 232(RSP)
  iterator.go:39	0x1005d6504		aa0003e1		MOVD R0, R1
  iterator.go:39	0x1005d6508		9102e3e2		ADD $184, RSP, R2
  iterator.go:39	0x1005d650c		900045a0		ADRP 9125888(PC), R0
  iterator.go:39	0x1005d6510		912cc000		ADD $2864, R0, R0
  iterator.go:39	0x1005d6514		97e92097		CALL runtime.wbMove(SB)
  iterator.go:39	0x1005d6518		f94077e0		MOVD 232(RSP), R0
  iterator.go:39	0x1005d651c		9102e3fb		ADD $184, RSP, R27
  iterator.go:39	0x1005d6520		ad400760		FLDPQ (R27), (F0, F1)
  iterator.go:39	0x1005d6524		3ccd83e2		FMOVQ 216(RSP), F2
  iterator.go:39	0x1005d6528		ad000400		FSTPQ (F0, F1), (R0)
  iterator.go:39	0x1005d652c		3d800802		FMOVQ F2, 32(R0)
  guard.go:75		0x1005d6530		d503201f		NOOP
  state.go:555		0x1005d6534		d503201f		NOOP
  state.go:549		0x1005d6538		f940f7e1		MOVD 488(RSP), R1
  state.go:549		0x1005d653c		b7f80201		TBNZ $63, R1, 16(PC)
  state.go:550		0x1005d6540		f940dfe2		MOVD 440(RSP), R2
  state.go:550		0x1005d6544		a94d0c42		LDP 208(R2), (R2, R3)
  state.go:550		0x1005d6548		eb03003f		CMP R3, R1
  state.go:550		0x1005d654c		54002562		BCS 299(PC)
  state.go:550		0x1005d6550		8b011042		ADD R1<<4, R2, R2
  state.go:550		0x1005d6554		d00048a3		ADRP 9527296(PC), R3
  state.go:550		0x1005d6558		9102c063		ADD $176, R3, R3
  state.go:550		0x1005d655c		f9000043		MOVD R3, (R2)
  state.go:550		0x1005d6560		f0004f1b		ADRP 10366976(PC), R27
  state.go:550		0x1005d6564		b94b8363		MOVWU 2944(R27), R3
  state.go:550		0x1005d6568		34000083		CBZW R3, 4(PC)
  state.go:550		0x1005d656c		f9400443		MOVD 8(R2), R3
  state.go:550		0x1005d6570		97eac998		CALL runtime.gcWriteBarrier2(SB)
  state.go:550		0x1005d6574		a9000f20		STP (R0, R3), (R25)
  state.go:550		0x1005d6578		f9000440		MOVD R0, 8(R2)
  guard.go:77		0x1005d657c		f9403be2		MOVD 112(RSP), R2
  guard.go:77		0x1005d6580		f94083e3		MOVD 256(RSP), R3
  guard.go:77		0x1005d6584		aa0203e0		MOVD R2, R0
  guard.go:77		0x1005d6588		aa0303e1		MOVD R3, R1
  guard.go:77		0x1005d658c		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:77		0x1005d6590		9106c3ff		ADD $432, RSP, RSP
  guard.go:77		0x1005d6594		d65f03c0		RET
  guard.go:79		0x1005d6598		900044c0		ADRP 9011200(PC), R0
  guard.go:79		0x1005d659c		91162000		ADD $1416, R0, R0
  guard.go:79		0x1005d65a0		97e910e8		CALL runtime.newobject(SB)
  guard.go:82		0x1005d65a4		f940dfe1		MOVD 440(RSP), R1
  guard.go:82		0x1005d65a8		a9400c22		LDP (R1), (R2, R3)
  guard.go:82		0x1005d65ac		b4000163		CBZ R3, 11(PC)
  guard.go:83		0x1005d65b0		d37df065		LSL $3, R3, R5
  guard.go:83		0x1005d65b4		8b0508a5		ADD R5<<2, R5, R5
  guard.go:83		0x1005d65b8		d100a0a5		SUB $40, R5, R5
  guard.go:83		0x1005d65bc		8b0200a5		ADD R2, R5, R5
  guard.go:83		0x1005d65c0		f94010a5		MOVD 32(R5), R5
  guard.go:28		0x1005d65c4		9100c0a6		ADD $48, R5, R6
  guard.go:28		0x1005d65c8		f94024a5		MOVD 72(R5), R5
  boundary.go:174	0x1005d65cc		f10000bf		CMP $0, R5
  guard.go:83		0x1005d65d0		9a9f10c3		CSEL NE, R6, ZR, R3
  guard.go:28		0x1005d65d4		14000002		JMP 2(PC)
  guard.go:85		0x1005d65d8		aa1f03e3		MOVD ZR, R3
  guard.go:79		0x1005d65dc		f9007be0		MOVD R0, 240(RSP)
  guard.go:85		0x1005d65e0		9100c000		ADD $48, R0, R0
  guard.go:85		0x1005d65e4		f900d3e0		MOVD R0, 416(RSP)
  guard.go:85		0x1005d65e8		f940e3e1		MOVD 448(RSP), R1
  guard.go:85		0x1005d65ec		f940e7e2		MOVD 456(RSP), R2
  guard.go:85		0x1005d65f0		aa1f03e4		MOVD ZR, R4
  guard.go:85		0x1005d65f4		97ef3607		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.(*Boundary).Enter(SB)
  guard.go:85		0x1005d65f8		36001020		TBZ $0, R0, 129(PC)
  stack.go:33		0x1005d65fc		f940dfe5		MOVD 440(RSP), R5
  stack.go:33		0x1005d6600		f94048a6		MOVD 144(R5), R6
  guard.go:90		0x1005d6604		f940f3e7		MOVD 480(RSP), R7
  guard.go:90		0x1005d6608		a9161fe6		STP (R6, R7), 352(RSP)
  guard.go:90		0x1005d660c		f94037e6		MOVD 104(RSP), R6
  guard.go:90		0x1005d6610		f940f7e7		MOVD 488(RSP), R7
  guard.go:90		0x1005d6614		a9171fe6		STP (R6, R7), 368(RSP)
  guard.go:90		0x1005d6618		f9407be6		MOVD 240(RSP), R6
  guard.go:90		0x1005d661c		f900c3e6		MOVD R6, 384(RSP)
  guard.go:90		0x1005d6620		f94008a2		MOVD 16(R5), R2
  guard.go:90		0x1005d6624		a94020a0		LDP (R5), (R0, R8)
  guard.go:90		0x1005d6628		91000501		ADD $1, R8, R1
  guard.go:90		0x1005d662c		eb01005f		CMP R1, R2
  guard.go:90		0x1005d6630		54000202		BCS 16(PC)
  guard.go:90		0x1005d6634		b24003e3		ORR $1, ZR, R3
  guard.go:90		0x1005d6638		90004664		ADRP 9224192(PC), R4
  guard.go:90		0x1005d663c		91202084		ADD $2056, R4, R4
  guard.go:90		0x1005d6640		97eab5b8		CALL runtime.growslice(SB)
  guard.go:90		0x1005d6644		f940dfe5		MOVD 440(RSP), R5
  guard.go:90		0x1005d6648		f90008a2		MOVD R2, 16(R5)
  guard.go:90		0x1005d664c		f0004f1b		ADRP 10366976(PC), R27
  guard.go:90		0x1005d6650		b94b8366		MOVWU 2944(R27), R6
  guard.go:90		0x1005d6654		34000086		CBZW R6, 4(PC)
  guard.go:90		0x1005d6658		f94000a3		MOVD (R5), R3
  guard.go:90		0x1005d665c		97eac95d		CALL runtime.gcWriteBarrier2(SB)
  guard.go:90		0x1005d6660		a9000f20		STP (R0, R3), (R25)
  guard.go:90		0x1005d6664		f90000a0		MOVD R0, (R5)
  guard.go:96		0x1005d6668		f9407be6		MOVD 240(RSP), R6
  state.go:549		0x1005d666c		f940f7e7		MOVD 488(RSP), R7
  guard.go:90		0x1005d6670		f90004a1		MOVD R1, 8(R5)
  guard.go:90		0x1005d6674		d37df023		LSL $3, R1, R3
  guard.go:90		0x1005d6678		8b030863		ADD R3<<2, R3, R3
  guard.go:90		0x1005d667c		d100a063		SUB $40, R3, R3
  guard.go:90		0x1005d6680		8b030001		ADD R3, R0, R1
  guard.go:90		0x1005d6684		f0004f1b		ADRP 10366976(PC), R27
  guard.go:90		0x1005d6688		b94b8363		MOVWU 2944(R27), R3
  guard.go:90		0x1005d668c		340000e3		CBZW R3, 7(PC)
  guard.go:90		0x1005d6690		f900cfe1		MOVD R1, 408(RSP)
  guard.go:90		0x1005d6694		90004660		ADRP 9224192(PC), R0
  guard.go:90		0x1005d6698		91202000		ADD $2056, R0, R0
  guard.go:90		0x1005d669c		910583e2		ADD $352, RSP, R2
  guard.go:90		0x1005d66a0		97e92034		CALL runtime.wbMove(SB)
  guard.go:90		0x1005d66a4		f940cfe1		MOVD 408(RSP), R1
  guard.go:90		0x1005d66a8		ad4b07e0		FLDPQ 352(RSP), (F0, F1)
  guard.go:90		0x1005d66ac		f940c3e3		MOVD 384(RSP), R3
  guard.go:90		0x1005d66b0		ad000420		FSTPQ (F0, F1), (R1)
  guard.go:90		0x1005d66b4		f9001023		MOVD R3, 32(R1)
  guard.go:91		0x1005d66b8		f940ebe3		MOVD 464(RSP), R3
  guard.go:91		0x1005d66bc		f9400c63		MOVD 24(R3), R3
  guard.go:91		0x1005d66c0		f940efe0		MOVD 472(RSP), R0
  guard.go:91		0x1005d66c4		d00048a1		ADRP 9527296(PC), R1
  guard.go:91		0x1005d66c8		913ae021		ADD $3768, R1, R1
  guard.go:91		0x1005d66cc		f940d3e2		MOVD 416(RSP), R2
  guard.go:91		0x1005d66d0		d63f0060		CALL (R3)
  guard.go:92		0x1005d66d4		b4000242		CBZ R2, 18(PC)
  guard.go:91		0x1005d66d8		f90043e2		MOVD R2, 128(RSP)
  guard.go:91		0x1005d66dc		f900cbe3		MOVD R3, 400(RSP)
  guard.go:93		0x1005d66e0		f940dfe0		MOVD 440(RSP), R0
  guard.go:93		0x1005d66e4		940000d3		CALL github.com/MontFerret/ferret/v2/pkg/vm.(*execState).popGuard(SB)
  guard.go:93		0x1005d66e8		f940dfe2		MOVD 440(RSP), R2
  guard.go:93		0x1005d66ec		a9419043		LDP 24(R2), (R3, R4)
  boundary.go:438	0x1005d66f0		b4000103		CBZ R3, 8(PC)
  boundary.go:441	0x1005d66f4		b4000ae0		CBZ R0, 87(PC)
  boundary.go:444	0x1005d66f8		a91413e3		STP (R3, R4), 320(RSP)
  boundary.go:444	0x1005d66fc		a91507e0		STP (R0, R1), 336(RSP)
  join.go:22		0x1005d6700		910503e3		ADD $320, RSP, R3
  join.go:22		0x1005d6704		aa1f03e4		MOVD ZR, R4
  join.go:22		0x1005d6708		aa1f03e0		MOVD ZR, R0
  join.go:22		0x1005d670c		14000064		JMP 100(PC)
  guard.go:93		0x1005d6710		aa0003e3		MOVD R0, R3
  guard.go:93		0x1005d6714		aa0103e4		MOVD R1, R4
  guard.go:93		0x1005d6718		1400004e		JMP 78(PC)
  iterator.go:39	0x1005d671c		910223e3		ADD $136, RSP, R3
  iterator.go:39	0x1005d6720		a9007c7f		STP (ZR, ZR), (R3)
  iterator.go:39	0x1005d6724		a9017c7f		STP (ZR, ZR), 16(R3)
  iterator.go:39	0x1005d6728		a9027c7f		STP (ZR, ZR), 32(R3)
  iterator.go:62	0x1005d672c		a90887e0		STP (R0, R1), 136(RSP)
  iterator.go:63	0x1005d6730		b0004c1b		ADRP 9965568(PC), R27
  iterator.go:63	0x1005d6734		f9450363		MOVD 2560(R27), R3
  iterator.go:63	0x1005d6738		b00048a4		ADRP 9523200(PC), R4
  iterator.go:63	0x1005d673c		912d0084		ADD $2880, R4, R4
  iterator.go:63	0x1005d6740		a9098fe4		STP (R4, R3), 152(RSP)
  iterator.go:64	0x1005d6744		a90a8fe4		STP (R4, R3), 168(RSP)
  iterator.go:38	0x1005d6748		910443e2		ADD $272, RSP, R2
  iterator.go:38	0x1005d674c		a9007c5f		STP (ZR, ZR), (R2)
  iterator.go:38	0x1005d6750		a9017c5f		STP (ZR, ZR), 16(R2)
  iterator.go:38	0x1005d6754		a9027c5f		STP (ZR, ZR), 32(R2)
  iterator.go:39	0x1005d6758		910223fb		ADD $136, RSP, R27
  iterator.go:39	0x1005d675c		ad400760		FLDPQ (R27), (F0, F1)
  iterator.go:39	0x1005d6760		3cca83e2		FMOVQ 168(RSP), F2
  iterator.go:39	0x1005d6764		ad0887e0		FSTPQ (F0, F1), 272(RSP)
  iterator.go:39	0x1005d6768		3d804fe2		FMOVQ F2, 304(RSP)
  guard.go:96		0x1005d676c		f0004f1b		ADRP 10366976(PC), R27
  guard.go:96		0x1005d6770		b94b8363		MOVWU 2944(R27), R3
  guard.go:96		0x1005d6774		340000a3		CBZW R3, 5(PC)
  guard.go:96		0x1005d6778		b00043c0		ADRP 8884224(PC), R0
  guard.go:96		0x1005d677c		91176000		ADD $1496, R0, R0
  guard.go:96		0x1005d6780		f9407be1		MOVD 240(RSP), R1
  guard.go:96		0x1005d6784		97e91ffb		CALL runtime.wbMove(SB)
  guard.go:96		0x1005d6788		ad4887e0		FLDPQ 272(RSP), (F0, F1)
  guard.go:96		0x1005d678c		3dc04fe2		FMOVQ 304(RSP), F2
  guard.go:96		0x1005d6790		f9407be2		MOVD 240(RSP), R2
  guard.go:96		0x1005d6794		ad000440		FSTPQ (F0, F1), (R2)
  guard.go:96		0x1005d6798		3d800842		FMOVQ F2, 32(R2)
  guard.go:97		0x1005d679c		d503201f		NOOP
  state.go:555		0x1005d67a0		d503201f		NOOP
  state.go:549		0x1005d67a4		f940f7e0		MOVD 488(RSP), R0
  state.go:549		0x1005d67a8		b7f80200		TBNZ $63, R0, 16(PC)
  state.go:550		0x1005d67ac		f940dfe3		MOVD 440(RSP), R3
  state.go:550		0x1005d67b0		a94d1063		LDP 208(R3), (R3, R4)
  state.go:550		0x1005d67b4		eb04001f		CMP R4, R0
  state.go:550		0x1005d67b8		540004a2		BCS 37(PC)
  state.go:550		0x1005d67bc		8b001063		ADD R0<<4, R3, R3
  state.go:550		0x1005d67c0		d00048a4		ADRP 9527296(PC), R4
  state.go:550		0x1005d67c4		91080084		ADD $512, R4, R4
  state.go:550		0x1005d67c8		f9000064		MOVD R4, (R3)
  state.go:550		0x1005d67cc		f0004f1b		ADRP 10366976(PC), R27
  state.go:550		0x1005d67d0		b94b8364		MOVWU 2944(R27), R4
  state.go:550		0x1005d67d4		34000084		CBZW R4, 4(PC)
  state.go:550		0x1005d67d8		f9400464		MOVD 8(R3), R4
  state.go:550		0x1005d67dc		97eac8fd		CALL runtime.gcWriteBarrier2(SB)
  state.go:550		0x1005d67e0		a9001322		STP (R2, R4), (R25)
  state.go:550		0x1005d67e4		f9000462		MOVD R2, 8(R3)
  guard.go:98		0x1005d67e8		aa1f03e0		MOVD ZR, R0
  guard.go:98		0x1005d67ec		aa1f03e1		MOVD ZR, R1
  guard.go:98		0x1005d67f0		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:98		0x1005d67f4		9106c3ff		ADD $432, RSP, RSP
  guard.go:98		0x1005d67f8		d65f03c0		RET
  guard.go:86		0x1005d67fc		d0004c1b		ADRP 9969664(PC), R27
  guard.go:86		0x1005d6800		9116c37b		ADD $1456, R27, R27
  guard.go:86		0x1005d6804		a9400760		LDP (R27), (R0, R1)
  guard.go:86		0x1005d6808		b00005e2		ADRP 774144(PC), R2
  guard.go:86		0x1005d680c		913e0842		ADD $3970, R2, R2
  guard.go:86		0x1005d6810		d2800263		MOVD $19, R3
  guard.go:86		0x1005d6814		97efa82b		CALL github.com/MontFerret/ferret/v2/pkg/runtime.Error(SB)
  guard.go:86		0x1005d6818		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:86		0x1005d681c		9106c3ff		ADD $432, RSP, RSP
  guard.go:86		0x1005d6820		d65f03c0		RET
  guard.go:69		0x1005d6824		d0004c1b		ADRP 9969664(PC), R27
  guard.go:69		0x1005d6828		9116c37b		ADD $1456, R27, R27
  guard.go:69		0x1005d682c		a9400760		LDP (R27), (R0, R1)
  guard.go:69		0x1005d6830		d0000602		ADRP 794624(PC), R2
  guard.go:69		0x1005d6834		91347442		ADD $3357, R2, R2
  guard.go:69		0x1005d6838		d2800323		MOVD $25, R3
  guard.go:69		0x1005d683c		97efa821		CALL github.com/MontFerret/ferret/v2/pkg/runtime.Error(SB)
  guard.go:69		0x1005d6840		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:69		0x1005d6844		9106c3ff		ADD $432, RSP, RSP
  guard.go:69		0x1005d6848		d65f03c0		RET
  state.go:550		0x1005d684c		97eac995		CALL runtime.panicBounds(SB)
  guard.go:93		0x1005d6850		f9000c43		MOVD R3, 24(R2)
  guard.go:93		0x1005d6854		f0004f1b		ADRP 10366976(PC), R27
  guard.go:93		0x1005d6858		b94b8363		MOVWU 2944(R27), R3
  guard.go:93		0x1005d685c		34000083		CBZW R3, 4(PC)
  guard.go:93		0x1005d6860		f9401043		MOVD 32(R2), R3
  guard.go:93		0x1005d6864		97eac8db		CALL runtime.gcWriteBarrier2(SB)
  guard.go:93		0x1005d6868		a9000f24		STP (R4, R3), (R25)
  guard.go:93		0x1005d686c		f9001044		MOVD R4, 32(R2)
  guard.go:94		0x1005d6870		f94043e0		MOVD 128(RSP), R0
  guard.go:94		0x1005d6874		f940cbe1		MOVD 400(RSP), R1
  guard.go:94		0x1005d6878		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:94		0x1005d687c		9106c3ff		ADD $432, RSP, RSP
  guard.go:94		0x1005d6880		d65f03c0		RET
  join.go:22		0x1005d6884		aa0303e5		MOVD R3, R5
  join.go:22		0x1005d6888		f9400066		MOVD (R3), R6
  join.go:23		0x1005d688c		f10000df		CMP $0, R6
  join.go:23		0x1005d6890		9a800400		CINC NE, R0, R0
  join.go:22		0x1005d6894		910040a3		ADD $16, R5, R3
  join.go:22		0x1005d6898		91000484		ADD $1, R4, R4
  join.go:22		0x1005d689c		f100089f		CMP $2, R4
  join.go:22		0x1005d68a0		54ffff2b		BLT -7(PC)
  join.go:27		0x1005d68a4		b4000380		CBZ R0, 28(PC)
  join.go:22		0x1005d68a8		f9002fe0		MOVD R0, 88(RSP)
  join.go:31		0x1005d68ac		aa1f03e1		MOVD ZR, R1
  join.go:31		0x1005d68b0		aa0003e2		MOVD R0, R2
  join.go:31		0x1005d68b4		f0004360		ADRP 8843264(PC), R0
  join.go:31		0x1005d68b8		910f0000		ADD $960, R0, R0
  join.go:31		0x1005d68bc		97eab4e5		CALL runtime.makeslice(SB)
  join.go:31		0x1005d68c0		f900c7e0		MOVD R0, 392(RSP)
  join.go:30		0x1005d68c4		b27d07e0		ORR $24, ZR, R0
  join.go:30		0x1005d68c8		d00043a1		ADRP 8871936(PC), R1
  join.go:30		0x1005d68cc		9110a021		ADD $1064, R1, R1
  join.go:30		0x1005d68d0		b24003e2		ORR $1, ZR, R2
  join.go:30		0x1005d68d4		97e9132f		CALL runtime.mallocgcSmallScanNoHeaderSC3(SB)
  join.go:31		0x1005d68d8		f9402fe3		MOVD 88(RSP), R3
  join.go:31		0x1005d68dc		f9000803		MOVD R3, 16(R0)
  join.go:31		0x1005d68e0		f0004f1b		ADRP 10366976(PC), R27
  join.go:31		0x1005d68e4		b94b8363		MOVWU 2944(R27), R3
  join.go:31		0x1005d68e8		35000063		CBNZW R3, 3(PC)
  join.go:31		0x1005d68ec		f940c7e5		MOVD 392(RSP), R5
  join.go:31		0x1005d68f0		14000004		JMP 4(PC)
  join.go:31		0x1005d68f4		97eac8b3		CALL runtime.gcWriteBarrier1(SB)
  join.go:31		0x1005d68f8		f940c7e5		MOVD 392(RSP), R5
  join.go:31		0x1005d68fc		f9000325		MOVD R5, (R25)
  join.go:30		0x1005d6900		f90087e0		MOVD R0, 264(RSP)
  join.go:31		0x1005d6904		f9000005		MOVD R5, (R0)
  join.go:33		0x1005d6908		910503e5		ADD $320, RSP, R5
  join.go:33		0x1005d690c		aa1f03e6		MOVD ZR, R6
  join.go:33		0x1005d6910		14000008		JMP 8(PC)
  guard.go:93		0x1005d6914		aa1f03e0		MOVD ZR, R0
  guard.go:93		0x1005d6918		aa1f03e1		MOVD ZR, R1
  guard.go:93		0x1005d691c		aa0003e3		MOVD R0, R3
  guard.go:93		0x1005d6920		aa0103e4		MOVD R1, R4
  guard.go:93		0x1005d6924		17ffffcb		JMP -53(PC)
  join.go:33		0x1005d6928		910040a5		ADD $16, R5, R5
  join.go:33		0x1005d692c		910004c6		ADD $1, R6, R6
  join.go:33		0x1005d6930		f10008df		CMP $2, R6
  join.go:33		0x1005d6934		5400058a		BGE 44(PC)
  join.go:33		0x1005d6938		a94020a7		LDP (R5), (R7, R8)
  join.go:34		0x1005d693c		b4ffff67		CBZ R7, -5(PC)
  join.go:35		0x1005d6940		a9402809		LDP (R0), (R9, R10)
  join.go:35		0x1005d6944		91000541		ADD $1, R10, R1
  join.go:35		0x1005d6948		f9400802		MOVD 16(R0), R2
  join.go:35		0x1005d694c		eb01005f		CMP R1, R2
  join.go:35		0x1005d6950		54000322		BCS 25(PC)
  join.go:33		0x1005d6954		f9003fe6		MOVD R6, 120(RSP)
  join.go:33		0x1005d6958		f900c7e5		MOVD R5, 392(RSP)
  join.go:33		0x1005d695c		f9007fe8		MOVD R8, 248(RSP)
  join.go:33		0x1005d6960		f90033e7		MOVD R7, 96(RSP)
  join.go:35		0x1005d6964		aa0903e0		MOVD R9, R0
  join.go:35		0x1005d6968		b24003e3		ORR $1, ZR, R3
  join.go:35		0x1005d696c		f0004364		ADRP 8843264(PC), R4
  join.go:35		0x1005d6970		910f0084		ADD $960, R4, R4
  join.go:35		0x1005d6974		97eab4eb		CALL runtime.growslice(SB)
  join.go:35		0x1005d6978		f94087e5		MOVD 264(RSP), R5
  join.go:35		0x1005d697c		f90008a2		MOVD R2, 16(R5)
  join.go:35		0x1005d6980		f0004f1b		ADRP 10366976(PC), R27
  join.go:35		0x1005d6984		b94b8366		MOVWU 2944(R27), R6
  join.go:35		0x1005d6988		34000086		CBZW R6, 4(PC)
  join.go:35		0x1005d698c		f94000a6		MOVD (R5), R6
  join.go:35		0x1005d6990		97eac890		CALL runtime.gcWriteBarrier2(SB)
  join.go:35		0x1005d6994		a9001b20		STP (R0, R6), (R25)
  join.go:35		0x1005d6998		f90000a0		MOVD R0, (R5)
  join.go:33		0x1005d699c		f940c7e5		MOVD 392(RSP), R5
  join.go:33		0x1005d69a0		f9403fe6		MOVD 120(RSP), R6
  join.go:35		0x1005d69a4		f94033e7		MOVD 96(RSP), R7
  join.go:35		0x1005d69a8		f9407fe8		MOVD 248(RSP), R8
  join.go:35		0x1005d69ac		aa0003e9		MOVD R0, R9
  join.go:35		0x1005d69b0		f94087e0		MOVD 264(RSP), R0
  join.go:35		0x1005d69b4		f9000401		MOVD R1, 8(R0)
  join.go:35		0x1005d69b8		d100042a		SUB $1, R1, R10
  join.go:35		0x1005d69bc		8b0a1129		ADD R10<<4, R9, R9
  join.go:35		0x1005d69c0		f9000127		MOVD R7, (R9)
  join.go:35		0x1005d69c4		f0004f1b		ADRP 10366976(PC), R27
  join.go:35		0x1005d69c8		b94b8367		MOVWU 2944(R27), R7
  join.go:35		0x1005d69cc		34000087		CBZW R7, 4(PC)
  join.go:35		0x1005d69d0		f9400527		MOVD 8(R9), R7
  join.go:35		0x1005d69d4		97eac87f		CALL runtime.gcWriteBarrier2(SB)
  join.go:35		0x1005d69d8		a9001f28		STP (R8, R7), (R25)
  join.go:35		0x1005d69dc		f9000528		MOVD R8, 8(R9)
  join.go:35		0x1005d69e0		17ffffd2		JMP -46(PC)
  guard.go:93		0x1005d69e4		f940dfe2		MOVD 440(RSP), R2
  guard.go:93		0x1005d69e8		d0004880		ADRP 9510912(PC), R0
  guard.go:93		0x1005d69ec		91000000		ADD $0, R0, R0
  guard.go:93		0x1005d69f0		f94087e1		MOVD 264(RSP), R1
  boundary.go:444	0x1005d69f4		17ffffca		JMP -54(PC)
  state.go:550		0x1005d69f8		97eac92a		CALL runtime.panicBounds(SB)
  state.go:550		0x1005d69fc		d503201f		NOOP
  guard.go:66		0x1005d6a00		a90087e0		STP (R0, R1), 8(RSP)
  guard.go:66		0x1005d6a04		a9018fe2		STP (R2, R3), 24(RSP)
  guard.go:66		0x1005d6a08		a90297e4		STP (R4, R5), 40(RSP)
  guard.go:66		0x1005d6a0c		f9001fe6		MOVD R6, 56(RSP)
  guard.go:66		0x1005d6a10		aa1e03e3		MOVD R30, R3
  guard.go:66		0x1005d6a14		97eac0df		CALL runtime.morestack_noctxt.abi0(SB)
  guard.go:66		0x1005d6a18		a94087e0		LDP 8(RSP), (R0, R1)
  guard.go:66		0x1005d6a1c		a9418fe2		LDP 24(RSP), (R2, R3)
  guard.go:66		0x1005d6a20		a94297e4		LDP 40(RSP), (R4, R5)
  guard.go:66		0x1005d6a24		f9401fe6		MOVD 56(RSP), R6
  guard.go:66		0x1005d6a28		17fffe66		JMP github.com/MontFerret/ferret/v2/pkg/vm.(*execState).iterate(SB)
  guard.go:66		0x1005d6a2c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/stdlib/collections.reverseList(SB) $scratch/w/G/pkg/stdlib/collections/reverse.go
  reverse.go:38		0x100603340		f9400b90		MOVD 16(R28), R16
  reverse.go:38		0x100603344		d10103f1		SUB $64, RSP, R17
  reverse.go:38		0x100603348		eb10023f		CMP R16, R17
  reverse.go:38		0x10060334c		54001b49		BLS 218(PC)
  reverse.go:38		0x100603350		f8140ffe		MOVD.W R30, -192(RSP)
  reverse.go:38		0x100603354		f81f83fd		MOVD R29, -8(RSP)
  reverse.go:38		0x100603358		d10023fd		SUB $8, RSP, R29
  reverse.go:38		0x10060335c		f9005bff		MOVD ZR, 176(RSP)
  reverse.go:40		0x100603360		f90067e0		MOVD R0, 200(RSP)
  reverse.go:40		0x100603364		f90073e3		MOVD R3, 224(RSP)
  reverse.go:40		0x100603368		f9006fe2		MOVD R2, 216(RSP)
  reverse.go:40		0x10060336c		f9006be1		MOVD R1, 208(RSP)
  reverse.go:38		0x100603370		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:38		0x100603374		a9067fff		STP (ZR, ZR), 96(RSP)
  reverse.go:38		0x100603378		a9087fff		STP (ZR, ZR), 128(RSP)
  reverse.go:39		0x10060337c		f9405444		MOVD 168(R2), R4
  reverse.go:39		0x100603380		aa0103e2		MOVD R1, R2
  reverse.go:39		0x100603384		aa0003e1		MOVD R0, R1
  reverse.go:39		0x100603388		aa0303e0		MOVD R3, R0
  reverse.go:39		0x10060338c		d63f0080		CALL (R4)
  reverse.go:39		0x100603390		a9080be1		STP (R1, R2), 128(RSP)
  reverse.go:40		0x100603394		b5000981		CBNZ R1, 76(PC)
  reverse.go:44		0x100603398		b7f806c0		TBNZ $63, R0, 54(PC)
  reverse.go:39		0x10060339c		f90027e0		MOVD R0, 72(RSP)
  reverse.go:49		0x1006033a0		f9406fe3		MOVD 216(RSP), R3
  reverse.go:49		0x1006033a4		d0004764		ADRP 9363456(PC), R4
  reverse.go:49		0x1006033a8		912f8084		ADD $3040, R4, R4
  reverse.go:49		0x1006033ac		eb04007f		CMP R4, R3
  reverse.go:49		0x1006033b0		540000a1		BNE 5(PC)
  reverse.go:52		0x1006033b4		aa1f03e2		MOVD ZR, R2
  reverse.go:52		0x1006033b8		f94067e1		MOVD 200(RSP), R1
  reverse.go:52		0x1006033bc		f9406be4		MOVD 208(RSP), R4
  reverse.go:49		0x1006033c0		14000008		JMP 8(PC)
  reverse.go:50		0x1006033c4		f94067e0		MOVD 200(RSP), R0
  reverse.go:50		0x1006033c8		f9406be1		MOVD 208(RSP), R1
  reverse.go:50		0x1006033cc		b24003e2		ORR $1, ZR, R2
  reverse.go:50		0x1006033d0		97ee8254		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB)
  reverse.go:53		0x1006033d4		f9406fe3		MOVD 216(RSP), R3
  reverse.go:52		0x1006033d8		aa0103e4		MOVD R1, R4
  reverse.go:52		0x1006033dc		aa0003e1		MOVD R0, R1
  reverse.go:52		0x1006033e0		f9003fe2		MOVD R2, 120(RSP)
  reverse.go:52		0x1006033e4		f9004be4		MOVD R4, 144(RSP)
  reverse.go:52		0x1006033e8		f9002fe1		MOVD R1, 88(RSP)
  reverse.go:52		0x1006033ec		90000005		ADRP 0(PC), R5
  reverse.go:52		0x1006033f0		912340a5		ADD $2256, R5, R5
  reverse.go:52		0x1006033f4		a9098be5		STP (R5, R2), 152(RSP)
  reverse.go:52		0x1006033f8		910203e5		ADD $128, RSP, R5
  reverse.go:52		0x1006033fc		f90057e5		MOVD R5, 168(RSP)
  reverse.go:52		0x100603400		910263e5		ADD $152, RSP, R5
  reverse.go:52		0x100603404		f9005be5		MOVD R5, 176(RSP)
  reverse.go:52		0x100603408		b24003e5		ORR $1, ZR, R5
  reverse.go:52		0x10060340c		3900ffe5		MOVB R5, 63(RSP)
  reverse.go:53		0x100603410		f9405c63		MOVD 184(R3), R3
  reverse.go:53		0x100603414		f94073e0		MOVD 224(RSP), R0
  reverse.go:53		0x100603418		aa0403e2		MOVD R4, R2
  reverse.go:53		0x10060341c		d63f0060		CALL (R3)
  reverse.go:53		0x100603420		a9080fe2		STP (R2, R3), 128(RSP)
  reverse.go:54		0x100603424		b50000a2		CBNZ R2, 5(PC)
  reverse.go:53		0x100603428		f9003be1		MOVD R1, 112(RSP)
  reverse.go:53		0x10060342c		f90023e0		MOVD R0, 64(RSP)
  reverse.go:58		0x100603430		f94027e2		MOVD 72(RSP), R2
  reverse.go:58		0x100603434		14000031		JMP 49(PC)
  reverse.go:55		0x100603438		90004abb		ADRP 9781248(PC), R27
  reverse.go:55		0x10060343c		f9450360		MOVD 2560(R27), R0
  reverse.go:55		0x100603440		90004741		ADRP 9338880(PC), R1
  reverse.go:55		0x100603444		912d0021		ADD $2880, R1, R1
  reverse.go:55		0x100603448		a90603e1		STP (R1, R0), 96(RSP)
  reverse.go:55		0x10060344c		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:55		0x100603450		f9405bfa		MOVD 176(RSP), R26
  reverse.go:55		0x100603454		f9400340		MOVD (R26), R0
  reverse.go:55		0x100603458		d63f0000		CALL (R0)
  reverse.go:55		0x10060345c		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:55		0x100603460		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:55		0x100603464		f85f83fd		MOVD -8(RSP), R29
  reverse.go:55		0x100603468		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:55		0x10060346c		d65f03c0		RET
  reverse.go:45		0x100603470		b0004abb		ADRP 9785344(PC), R27
  reverse.go:45		0x100603474		9116c37b		ADD $1456, R27, R27
  reverse.go:45		0x100603478		a9400760		LDP (R27), (R0, R1)
  reverse.go:45		0x10060347c		b0000482		ADRP 593920(PC), R2
  reverse.go:45		0x100603480		91316442		ADD $3161, R2, R2
  reverse.go:45		0x100603484		d2800283		MOVD $20, R3
  reverse.go:45		0x100603488		97eef50e		CALL github.com/MontFerret/ferret/v2/pkg/runtime.Error(SB)
  reverse.go:45		0x10060348c		90004abb		ADRP 9781248(PC), R27
  reverse.go:45		0x100603490		f9450364		MOVD 2560(R27), R4
  reverse.go:45		0x100603494		90004745		ADRP 9338880(PC), R5
  reverse.go:45		0x100603498		912d00a5		ADD $2880, R5, R5
  reverse.go:45		0x10060349c		a90613e5		STP (R5, R4), 96(RSP)
  reverse.go:45		0x1006034a0		a90807e0		STP (R0, R1), 128(RSP)
  reverse.go:45		0x1006034a4		a94617e4		LDP 96(RSP), (R4, R5)
  reverse.go:45		0x1006034a8		aa0003e2		MOVD R0, R2
  reverse.go:45		0x1006034ac		aa0103e3		MOVD R1, R3
  reverse.go:45		0x1006034b0		aa0403e0		MOVD R4, R0
  reverse.go:45		0x1006034b4		aa0503e1		MOVD R5, R1
  reverse.go:45		0x1006034b8		f85f83fd		MOVD -8(RSP), R29
  reverse.go:45		0x1006034bc		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:45		0x1006034c0		d65f03c0		RET
  reverse.go:41		0x1006034c4		90004abb		ADRP 9781248(PC), R27
  reverse.go:41		0x1006034c8		f9450361		MOVD 2560(R27), R1
  reverse.go:41		0x1006034cc		90004744		ADRP 9338880(PC), R4
  reverse.go:41		0x1006034d0		912d0084		ADD $2880, R4, R4
  reverse.go:41		0x1006034d4		a90607e4		STP (R4, R1), 96(RSP)
  reverse.go:41		0x1006034d8		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:41		0x1006034dc		f94033e0		MOVD 96(RSP), R0
  reverse.go:41		0x1006034e0		f85f83fd		MOVD -8(RSP), R29
  reverse.go:41		0x1006034e4		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:41		0x1006034e8		d65f03c0		RET
  reverse.go:64		0x1006034ec		f94023e0		MOVD 64(RSP), R0
  reverse.go:64		0x1006034f0		f9403be1		MOVD 112(RSP), R1
  reverse.go:58		0x1006034f4		f9402be2		MOVD 80(RSP), R2
  reverse.go:58		0x1006034f8		f100005f		CMP $0, R2
  reverse.go:58		0x1006034fc		5400062d		BLE 49(PC)
  reverse.go:59		0x100603500		f9406fe4		MOVD 216(RSP), R4
  reverse.go:59		0x100603504		f9401084		MOVD 32(R4), R4
  reverse.go:59		0x100603508		d1000443		SUB $1, R2, R3
  reverse.go:59		0x10060350c		f9002be3		MOVD R3, 80(RSP)
  reverse.go:59		0x100603510		f94073e0		MOVD 224(RSP), R0
  reverse.go:59		0x100603514		f9402fe1		MOVD 88(RSP), R1
  reverse.go:59		0x100603518		f9404be2		MOVD 144(RSP), R2
  reverse.go:59		0x10060351c		d63f0080		CALL (R4)
  reverse.go:60		0x100603520		b5000322		CBNZ R2, 25(PC)
  reverse.go:64		0x100603524		f94023e5		MOVD 64(RSP), R5
  reverse.go:64		0x100603528		f9400ca5		MOVD 24(R5), R5
  reverse.go:64		0x10060352c		f9404be2		MOVD 144(RSP), R2
  reverse.go:64		0x100603530		aa0003e3		MOVD R0, R3
  reverse.go:64		0x100603534		aa0103e4		MOVD R1, R4
  reverse.go:64		0x100603538		f9403be0		MOVD 112(RSP), R0
  reverse.go:64		0x10060353c		f9402fe1		MOVD 88(RSP), R1
  reverse.go:64		0x100603540		d63f00a0		CALL (R5)
  reverse.go:64		0x100603544		b4fffd40		CBZ R0, -22(PC)
  reverse.go:65		0x100603548		90004abb		ADRP 9781248(PC), R27
  reverse.go:65		0x10060354c		f9450362		MOVD 2560(R27), R2
  reverse.go:65		0x100603550		90004743		ADRP 9338880(PC), R3
  reverse.go:65		0x100603554		912d0063		ADD $2880, R3, R3
  reverse.go:65		0x100603558		a9060be3		STP (R3, R2), 96(RSP)
  reverse.go:65		0x10060355c		a90807e0		STP (R0, R1), 128(RSP)
  reverse.go:65		0x100603560		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:65		0x100603564		f9405bfa		MOVD 176(RSP), R26
  reverse.go:65		0x100603568		f9400340		MOVD (R26), R0
  reverse.go:65		0x10060356c		d63f0000		CALL (R0)
  reverse.go:65		0x100603570		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:65		0x100603574		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:65		0x100603578		f85f83fd		MOVD -8(RSP), R29
  reverse.go:65		0x10060357c		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:65		0x100603580		d65f03c0		RET
  reverse.go:61		0x100603584		90004abb		ADRP 9781248(PC), R27
  reverse.go:61		0x100603588		f9450360		MOVD 2560(R27), R0
  reverse.go:61		0x10060358c		90004741		ADRP 9338880(PC), R1
  reverse.go:61		0x100603590		912d0021		ADD $2880, R1, R1
  reverse.go:61		0x100603594		a90603e1		STP (R1, R0), 96(RSP)
  reverse.go:61		0x100603598		a9080fe2		STP (R2, R3), 128(RSP)
  reverse.go:61		0x10060359c		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:61		0x1006035a0		f9405bfa		MOVD 176(RSP), R26
  reverse.go:61		0x1006035a4		f9400340		MOVD (R26), R0
  reverse.go:61		0x1006035a8		d63f0000		CALL (R0)
  reverse.go:61		0x1006035ac		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:61		0x1006035b0		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:61		0x1006035b4		f85f83fd		MOVD -8(RSP), R29
  reverse.go:61		0x1006035b8		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:61		0x1006035bc		d65f03c0		RET
  reverse.go:69		0x1006035c0		f9403fe0		MOVD 120(RSP), R0
  reverse.go:69		0x1006035c4		97ee8057		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.(*Boundary).Complete(SB)
  reverse.go:69		0x1006035c8		b5000140		CBNZ R0, 10(PC)
  reverse.go:72		0x1006035cc		f94023e0		MOVD 64(RSP), R0
  reverse.go:72		0x1006035d0		b40002e0		CBZ R0, 23(PC)
  reverse.go:72		0x1006035d4		f9400401		MOVD 8(R0), R1
  reverse.go:72		0x1006035d8		b0004ac2		ADRP 9801728(PC), R2
  reverse.go:72		0x1006035dc		91140042		ADD $1280, R2, R2
  reverse.go:72		0x1006035e0		c8dffc43		LDAR (R2), R3
  reverse.go:72		0x1006035e4		b9401004		MOVWU 16(R0), R4
  reverse.go:72		0x1006035e8		f9400065		MOVD (R3), R5
  reverse.go:72		0x1006035ec		1400001c		JMP 28(PC)
  reverse.go:70		0x1006035f0		90004abb		ADRP 9781248(PC), R27
  reverse.go:70		0x1006035f4		f9450362		MOVD 2560(R27), R2
  reverse.go:70		0x1006035f8		90004743		ADRP 9338880(PC), R3
  reverse.go:70		0x1006035fc		912d0063		ADD $2880, R3, R3
  reverse.go:70		0x100603600		a9060be3		STP (R3, R2), 96(RSP)
  reverse.go:70		0x100603604		a90807e0		STP (R0, R1), 128(RSP)
  reverse.go:70		0x100603608		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:70		0x10060360c		f9405bfa		MOVD 176(RSP), R26
  reverse.go:70		0x100603610		f9400340		MOVD (R26), R0
  reverse.go:70		0x100603614		d63f0000		CALL (R0)
  reverse.go:70		0x100603618		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:70		0x10060361c		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:70		0x100603620		f85f83fd		MOVD -8(RSP), R29
  reverse.go:70		0x100603624		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:70		0x100603628		d65f03c0		RET
  reverse.go:72		0x10060362c		f9403be1		MOVD 112(RSP), R1
  reverse.go:72		0x100603630		a90607e0		STP (R0, R1), 96(RSP)
  reverse.go:72		0x100603634		a9087fff		STP (ZR, ZR), 128(RSP)
  reverse.go:72		0x100603638		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:72		0x10060363c		f9405bfa		MOVD 176(RSP), R26
  reverse.go:72		0x100603640		f9400340		MOVD (R26), R0
  reverse.go:72		0x100603644		d63f0000		CALL (R0)
  reverse.go:72		0x100603648		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:72		0x10060364c		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:72		0x100603650		f85f83fd		MOVD -8(RSP), R29
  reverse.go:72		0x100603654		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:72		0x100603658		d65f03c0		RET
  reverse.go:72		0x10060365c		8a050086		AND R5, R4, R6
  reverse.go:72		0x100603660		d37cecc6		LSL $4, R6, R6
  reverse.go:72		0x100603664		910020c6		ADD $8, R6, R6
  reverse.go:72		0x100603668		f8666867		MOVD (R3)(R6), R7
  reverse.go:72		0x10060366c		8b060066		ADD R6, R3, R6
  reverse.go:72		0x100603670		eb0100ff		CMP R1, R7
  reverse.go:72		0x100603674		540000c0		BEQ 6(PC)
  reverse.go:72		0x100603678		91000484		ADD $1, R4, R4
  reverse.go:72		0x10060367c		b5ffff07		CBNZ R7, -8(PC)
  reverse.go:72		0x100603680		aa0203e0		MOVD R2, R0
  reverse.go:72		0x100603684		97e84e6b		CALL runtime.typeAssert(SB)
  reverse.go:72		0x100603688		17ffffe9		JMP -23(PC)
  reverse.go:72		0x10060368c		f94004c0		MOVD 8(R6), R0
  reverse.go:72		0x100603690		17ffffe7		JMP -25(PC)
  reverse.go:72		0x100603694		97e909cb		CALL runtime.deferreturn(SB)
  reverse.go:72		0x100603698		f94033e0		MOVD 96(RSP), R0
  reverse.go:72		0x10060369c		f94037e1		MOVD 104(RSP), R1
  reverse.go:72		0x1006036a0		f94043e2		MOVD 128(RSP), R2
  reverse.go:72		0x1006036a4		f94047e3		MOVD 136(RSP), R3
  reverse.go:72		0x1006036a8		f85f83fd		MOVD -8(RSP), R29
  reverse.go:72		0x1006036ac		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:72		0x1006036b0		d65f03c0		RET
  reverse.go:38		0x1006036b4		a90087e0		STP (R0, R1), 8(RSP)
  reverse.go:38		0x1006036b8		a9018fe2		STP (R2, R3), 24(RSP)
  reverse.go:38		0x1006036bc		aa1e03e3		MOVD R30, R3
  reverse.go:38		0x1006036c0		97ea0db4		CALL runtime.morestack_noctxt.abi0(SB)
  reverse.go:38		0x1006036c4		a94087e0		LDP 8(RSP), (R0, R1)
  reverse.go:38		0x1006036c8		a9418fe2		LDP 24(RSP), (R2, R3)
  reverse.go:38		0x1006036cc		17ffff1d		JMP github.com/MontFerret/ferret/v2/pkg/stdlib/collections.reverseList(SB)
