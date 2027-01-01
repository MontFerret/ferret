TEXT github.com/MontFerret/ferret/v2/pkg/internal/lifetime.lookup(SB) $scratch/w/H/pkg/internal/lifetime/boundary.go
  boundary.go:139	0x1001a3c40		f9400b90		MOVD 16(R28), R16
  boundary.go:139	0x1001a3c44		eb3063ff		CMP R16, RSP
  boundary.go:139	0x1001a3c48		540005a9		BLS 45(PC)
  boundary.go:139	0x1001a3c4c		f81d0ffe		MOVD.W R30, -48(RSP)
  boundary.go:139	0x1001a3c50		f81f83fd		MOVD R29, -8(RSP)
  boundary.go:139	0x1001a3c54		d10023fd		SUB $8, RSP, R29
  boundary.go:139	0x1001a3c58		f9001fe0		MOVD R0, 56(RSP)
  boundary.go:139	0x1001a3c5c		f90023e1		MOVD R1, 64(RSP)
  boundary.go:145	0x1001a3c60		b5000080		CBNZ R0, 4(PC)
  boundary.go:140	0x1001a3c64		aa1f03e0		MOVD ZR, R0
  boundary.go:140	0x1001a3c68		aa1f03e1		MOVD ZR, R1
  boundary.go:140	0x1001a3c6c		14000008		JMP 8(PC)
  boundary.go:149	0x1001a3c70		f9401803		MOVD 48(R0), R3
  boundary.go:149	0x1001a3c74		aa0103e0		MOVD R1, R0
  boundary.go:149	0x1001a3c78		f00064e1		ADRP 13234176(PC), R1
  boundary.go:149	0x1001a3c7c		9131c021		ADD $3184, R1, R1
  boundary.go:149	0x1001a3c80		d00070a2		ADRP 14770176(PC), R2
  boundary.go:149	0x1001a3c84		91180042		ADD $1536, R2, R2
  boundary.go:149	0x1001a3c88		d63f0060		CALL (R3)
  boundary.go:153	0x1001a3c8c		b40002e0		CBZ R0, 23(PC)
  boundary.go:153	0x1001a3c90		b9401002		MOVWU 16(R0), R2
  boundary.go:153	0x1001a3c94		d2953c83		MOVD $43492, R3
  boundary.go:153	0x1001a3c98		f2a2f883		MOVK $(6084<<16), R3
  boundary.go:153	0x1001a3c9c		6b03005f		CMPW R3, R2
  boundary.go:153	0x1001a3ca0		540000e1		BNE 7(PC)
  boundary.go:154	0x1001a3ca4		d0005f82		ADRP 12525568(PC), R2
  boundary.go:154	0x1001a3ca8		912a0042		ADD $2688, R2, R2
  boundary.go:154	0x1001a3cac		eb02001f		CMP R2, R0
  boundary.go:154	0x1001a3cb0		540001c1		BNE 14(PC)
  boundary.go:155	0x1001a3cb4		f9400c20		MOVD 24(R1), R0
  boundary.go:140	0x1001a3cb8		1400000e		JMP 14(PC)
  boundary.go:153	0x1001a3cbc		d2874083		MOVD $14852, R3
  boundary.go:153	0x1001a3cc0		f2a17b63		MOVK $(3035<<16), R3
  boundary.go:153	0x1001a3cc4		2b03005f		CMNW R3, R2
  boundary.go:153	0x1001a3cc8		54000101		BNE 8(PC)
  boundary.go:156	0x1001a3ccc		d0005f82		ADRP 12525568(PC), R2
  boundary.go:156	0x1001a3cd0		9131a042		ADD $3176, R2, R2
  boundary.go:156	0x1001a3cd4		eb02001f		CMP R2, R0
  boundary.go:156	0x1001a3cd8		54000081		BNE 4(PC)
  boundary.go:140	0x1001a3cdc		aa0103e0		MOVD R1, R0
  boundary.go:140	0x1001a3ce0		aa1f03e1		MOVD ZR, R1
  boundary.go:140	0x1001a3ce4		14000003		JMP 3(PC)
  boundary.go:140	0x1001a3ce8		aa1f03e0		MOVD ZR, R0
  boundary.go:140	0x1001a3cec		aa1f03e1		MOVD ZR, R1
  boundary.go:140	0x1001a3cf0		f85f83fd		MOVD -8(RSP), R29
  boundary.go:140	0x1001a3cf4		f84307fe		MOVD.P 48(RSP), R30
  boundary.go:140	0x1001a3cf8		d65f03c0		RET
  boundary.go:139	0x1001a3cfc		a90087e0		STP (R0, R1), 8(RSP)
  boundary.go:139	0x1001a3d00		aa1e03e3		MOVD R30, R3
  boundary.go:139	0x1001a3d04		97fb8c23		CALL runtime.morestack_noctxt.abi0(SB)
  boundary.go:139	0x1001a3d08		a94087e0		LDP 8(RSP), (R0, R1)
  boundary.go:139	0x1001a3d0c		17ffffcd		JMP github.com/MontFerret/ferret/v2/pkg/internal/lifetime.lookup(SB)

TEXT github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB) $scratch/w/H/pkg/internal/lifetime/boundary.go
  boundary.go:162	0x1001a3d10		f9400b90		MOVD 16(R28), R16
  boundary.go:162	0x1001a3d14		eb3063ff		CMP R16, RSP
  boundary.go:162	0x1001a3d18		54000ac9		BLS 86(PC)
  boundary.go:162	0x1001a3d1c		f81b0ffe		MOVD.W R30, -80(RSP)
  boundary.go:162	0x1001a3d20		f81f83fd		MOVD R29, -8(RSP)
  boundary.go:162	0x1001a3d24		d10023fd		SUB $8, RSP, R29
  boundary.go:145	0x1001a3d28		3901a3e2		MOVB R2, 104(RSP)
  boundary.go:145	0x1001a3d2c		f9002fe0		MOVD R0, 88(RSP)
  boundary.go:145	0x1001a3d30		f90033e1		MOVD R1, 96(RSP)
  boundary.go:145	0x1001a3d34		b5000080		CBNZ R0, 4(PC)
  boundary.go:163	0x1001a3d38		aa1f03e3		MOVD ZR, R3
  boundary.go:163	0x1001a3d3c		aa1f03e4		MOVD ZR, R4
  boundary.go:163	0x1001a3d40		1400000d		JMP 13(PC)
  boundary.go:149	0x1001a3d44		f9401803		MOVD 48(R0), R3
  boundary.go:149	0x1001a3d48		aa0103e0		MOVD R1, R0
  boundary.go:149	0x1001a3d4c		f00064e1		ADRP 13234176(PC), R1
  boundary.go:149	0x1001a3d50		9131c021		ADD $3184, R1, R1
  boundary.go:149	0x1001a3d54		d00070a2		ADRP 14770176(PC), R2
  boundary.go:149	0x1001a3d58		91180042		ADD $1536, R2, R2
  boundary.go:149	0x1001a3d5c		d63f0060		CALL (R3)
  boundary.go:164	0x1001a3d60		3941a3e2		MOVBU 104(RSP), R2
  boundary.go:163	0x1001a3d64		aa0003e3		MOVD R0, R3
  boundary.go:163	0x1001a3d68		aa0103e4		MOVD R1, R4
  boundary.go:167	0x1001a3d6c		f9402fe0		MOVD 88(RSP), R0
  boundary.go:167	0x1001a3d70		f94033e1		MOVD 96(RSP), R1
  boundary.go:153	0x1001a3d74		b40002e3		CBZ R3, 23(PC)
  boundary.go:153	0x1001a3d78		b9401065		MOVWU 16(R3), R5
  boundary.go:153	0x1001a3d7c		d2953c86		MOVD $43492, R6
  boundary.go:153	0x1001a3d80		f2a2f886		MOVK $(6084<<16), R6
  boundary.go:153	0x1001a3d84		6b0600bf		CMPW R6, R5
  boundary.go:153	0x1001a3d88		540000e1		BNE 7(PC)
  boundary.go:154	0x1001a3d8c		d0005f85		ADRP 12525568(PC), R5
  boundary.go:154	0x1001a3d90		912a00a5		ADD $2688, R5, R5
  boundary.go:154	0x1001a3d94		eb05007f		CMP R5, R3
  boundary.go:154	0x1001a3d98		540001c1		BNE 14(PC)
  boundary.go:155	0x1001a3d9c		f9400c83		MOVD 24(R4), R3
  boundary.go:163	0x1001a3da0		1400000e		JMP 14(PC)
  boundary.go:153	0x1001a3da4		d2874086		MOVD $14852, R6
  boundary.go:153	0x1001a3da8		f2a17b66		MOVK $(3035<<16), R6
  boundary.go:153	0x1001a3dac		2b0600bf		CMNW R6, R5
  boundary.go:153	0x1001a3db0		54000101		BNE 8(PC)
  boundary.go:156	0x1001a3db4		d0005f85		ADRP 12525568(PC), R5
  boundary.go:156	0x1001a3db8		9131a0a5		ADD $3176, R5, R5
  boundary.go:156	0x1001a3dbc		eb05007f		CMP R5, R3
  boundary.go:156	0x1001a3dc0		54000081		BNE 4(PC)
  boundary.go:163	0x1001a3dc4		aa0403e3		MOVD R4, R3
  boundary.go:163	0x1001a3dc8		aa1f03e4		MOVD ZR, R4
  boundary.go:163	0x1001a3dcc		14000003		JMP 3(PC)
  boundary.go:163	0x1001a3dd0		aa1f03e3		MOVD ZR, R3
  boundary.go:163	0x1001a3dd4		aa1f03e4		MOVD ZR, R4
  boundary.go:163	0x1001a3dd8		b4000443		CBZ R3, 34(PC)
  boundary.go:163	0x1001a3ddc		f9001fe4		MOVD R4, 56(RSP)
  boundary.go:163	0x1001a3de0		f90023e3		MOVD R3, 64(RSP)
  boundary.go:164	0x1001a3de4		b27c07e0		ORR $48, ZR, R0
  boundary.go:164	0x1001a3de8		90006841		ADRP 13664256(PC), R1
  boundary.go:164	0x1001a3dec		9112a021		ADD $1192, R1, R1
  boundary.go:164	0x1001a3df0		b24003e2		ORR $1, ZR, R2
  boundary.go:164	0x1001a3df4		97f9dfb3		CALL runtime.mallocgcSmallScanNoHeaderSC5(SB)
  boundary.go:164	0x1001a3df8		f9402fe3		MOVD 88(RSP), R3
  boundary.go:164	0x1001a3dfc		f9000003		MOVD R3, (R0)
  boundary.go:164	0x1001a3e00		d00070bb		ADRP 14770176(PC), R27
  boundary.go:164	0x1001a3e04		b94b8363		MOVWU 2944(R27), R3
  boundary.go:164	0x1001a3e08		350000a3		CBNZW R3, 5(PC)
  boundary.go:164	0x1001a3e0c		f94033e3		MOVD 96(RSP), R3
  boundary.go:164	0x1001a3e10		f9401fe4		MOVD 56(RSP), R4
  boundary.go:164	0x1001a3e14		f94023e5		MOVD 64(RSP), R5
  boundary.go:164	0x1001a3e18		14000007		JMP 7(PC)
  boundary.go:164	0x1001a3e1c		97fb9371		CALL runtime.gcWriteBarrier3(SB)
  boundary.go:164	0x1001a3e20		f94033e3		MOVD 96(RSP), R3
  boundary.go:164	0x1001a3e24		f9401fe4		MOVD 56(RSP), R4
  boundary.go:164	0x1001a3e28		a9001323		STP (R3, R4), (R25)
  boundary.go:164	0x1001a3e2c		f94023e5		MOVD 64(RSP), R5
  boundary.go:164	0x1001a3e30		f9000b25		MOVD R5, 16(R25)
  boundary.go:164	0x1001a3e34		a9009003		STP (R3, R4), 8(R0)
  boundary.go:164	0x1001a3e38		f9000c05		MOVD R5, 24(R0)
  boundary.go:164	0x1001a3e3c		3941a3e3		MOVBU 104(RSP), R3
  boundary.go:164	0x1001a3e40		3900b003		MOVB R3, 44(R0)
  boundary.go:165	0x1001a3e44		aa0003e1		MOVD R0, R1
  boundary.go:165	0x1001a3e48		aa0103e2		MOVD R1, R2
  boundary.go:165	0x1001a3e4c		b0006a40		ADRP 13930496(PC), R0
  boundary.go:165	0x1001a3e50		913ae000		ADD $3768, R0, R0
  boundary.go:165	0x1001a3e54		f85f83fd		MOVD -8(RSP), R29
  boundary.go:165	0x1001a3e58		f84507fe		MOVD.P 80(RSP), R30
  boundary.go:165	0x1001a3e5c		d65f03c0		RET
  boundary.go:167	0x1001a3e60		aa1f03e2		MOVD ZR, R2
  boundary.go:167	0x1001a3e64		f85f83fd		MOVD -8(RSP), R29
  boundary.go:167	0x1001a3e68		f84507fe		MOVD.P 80(RSP), R30
  boundary.go:167	0x1001a3e6c		d65f03c0		RET
  boundary.go:162	0x1001a3e70		a90087e0		STP (R0, R1), 8(RSP)
  boundary.go:162	0x1001a3e74		390063e2		MOVB R2, 24(RSP)
  boundary.go:162	0x1001a3e78		aa1e03e3		MOVD R30, R3
  boundary.go:162	0x1001a3e7c		97fb8bc5		CALL runtime.morestack_noctxt.abi0(SB)
  boundary.go:162	0x1001a3e80		a94087e0		LDP 8(RSP), (R0, R1)
  boundary.go:162	0x1001a3e84		394063e2		MOVBU 24(RSP), R2
  boundary.go:162	0x1001a3e88		17ffffa2		JMP github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB)
  boundary.go:162	0x1001a3e8c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/internal/lifetime.(*Boundary).Enter(SB) $scratch/w/H/pkg/internal/lifetime/boundary.go
  boundary.go:173	0x1001a3e90		f9400b90		MOVD 16(R28), R16
  boundary.go:173	0x1001a3e94		eb3063ff		CMP R16, RSP
  boundary.go:173	0x1001a3e98		54000a09		BLS 80(PC)
  boundary.go:173	0x1001a3e9c		f81d0ffe		MOVD.W R30, -48(RSP)
  boundary.go:173	0x1001a3ea0		f81f83fd		MOVD R29, -8(RSP)
  boundary.go:173	0x1001a3ea4		d10023fd		SUB $8, RSP, R29
  boundary.go:173	0x1001a3ea8		f90023e1		MOVD R1, 64(RSP)
  boundary.go:173	0x1001a3eac		f90027e2		MOVD R2, 72(RSP)
  boundary.go:145	0x1001a3eb0		b5000081		CBNZ R1, 4(PC)
  boundary.go:174	0x1001a3eb4		aa1f03e5		MOVD ZR, R5
  boundary.go:174	0x1001a3eb8		aa1f03e6		MOVD ZR, R6
  boundary.go:174	0x1001a3ebc		14000014		JMP 20(PC)
  boundary.go:145	0x1001a3ec0		f9001fe0		MOVD R0, 56(RSP)
  boundary.go:145	0x1001a3ec4		f9002be3		MOVD R3, 80(RSP)
  boundary.go:145	0x1001a3ec8		390163e4		MOVB R4, 88(RSP)
  boundary.go:145	0x1001a3ecc		f90027e2		MOVD R2, 72(RSP)
  boundary.go:145	0x1001a3ed0		f90023e1		MOVD R1, 64(RSP)
  boundary.go:149	0x1001a3ed4		f9401823		MOVD 48(R1), R3
  boundary.go:149	0x1001a3ed8		aa0203e0		MOVD R2, R0
  boundary.go:149	0x1001a3edc		f00064e1		ADRP 13234176(PC), R1
  boundary.go:149	0x1001a3ee0		9131c021		ADD $3184, R1, R1
  boundary.go:149	0x1001a3ee4		d00070a2		ADRP 14770176(PC), R2
  boundary.go:149	0x1001a3ee8		91180042		ADD $1536, R2, R2
  boundary.go:149	0x1001a3eec		d63f0060		CALL (R3)
  boundary.go:181	0x1001a3ef0		f94027e2		MOVD 72(RSP), R2
  boundary.go:178	0x1001a3ef4		f9402be3		MOVD 80(RSP), R3
  boundary.go:181	0x1001a3ef8		394163e4		MOVBU 88(RSP), R4
  boundary.go:174	0x1001a3efc		aa0003e5		MOVD R0, R5
  boundary.go:174	0x1001a3f00		aa0103e6		MOVD R1, R6
  boundary.go:181	0x1001a3f04		f9401fe0		MOVD 56(RSP), R0
  boundary.go:181	0x1001a3f08		f94023e1		MOVD 64(RSP), R1
  boundary.go:153	0x1001a3f0c		b40002e5		CBZ R5, 23(PC)
  boundary.go:153	0x1001a3f10		b94010a7		MOVWU 16(R5), R7
  boundary.go:153	0x1001a3f14		d2953c88		MOVD $43492, R8
  boundary.go:153	0x1001a3f18		f2a2f888		MOVK $(6084<<16), R8
  boundary.go:153	0x1001a3f1c		6b0800ff		CMPW R8, R7
  boundary.go:153	0x1001a3f20		540000e1		BNE 7(PC)
  boundary.go:154	0x1001a3f24		d0005f87		ADRP 12525568(PC), R7
  boundary.go:154	0x1001a3f28		912a00e7		ADD $2688, R7, R7
  boundary.go:154	0x1001a3f2c		eb0700bf		CMP R7, R5
  boundary.go:154	0x1001a3f30		540001c1		BNE 14(PC)
  boundary.go:155	0x1001a3f34		f9400cc5		MOVD 24(R6), R5
  boundary.go:174	0x1001a3f38		1400000e		JMP 14(PC)
  boundary.go:153	0x1001a3f3c		d2874088		MOVD $14852, R8
  boundary.go:153	0x1001a3f40		f2a17b68		MOVK $(3035<<16), R8
  boundary.go:153	0x1001a3f44		2b0800ff		CMNW R8, R7
  boundary.go:153	0x1001a3f48		54000101		BNE 8(PC)
  boundary.go:156	0x1001a3f4c		d0005f87		ADRP 12525568(PC), R7
  boundary.go:156	0x1001a3f50		9131a0e7		ADD $3176, R7, R7
  boundary.go:156	0x1001a3f54		eb0700bf		CMP R7, R5
  boundary.go:156	0x1001a3f58		54000081		BNE 4(PC)
  boundary.go:174	0x1001a3f5c		aa0603e5		MOVD R6, R5
  boundary.go:174	0x1001a3f60		aa1f03e6		MOVD ZR, R6
  boundary.go:174	0x1001a3f64		14000003		JMP 3(PC)
  boundary.go:174	0x1001a3f68		aa1f03e5		MOVD ZR, R5
  boundary.go:174	0x1001a3f6c		aa1f03e6		MOVD ZR, R6
  boundary.go:175	0x1001a3f70		b40002c5		CBZ R5, 22(PC)
  boundary.go:178	0x1001a3f74		b4000063		CBZ R3, 3(PC)
  boundary.go:179	0x1001a3f78		f9400c65		MOVD 24(R3), R5
  boundary.go:179	0x1001a3f7c		14000002		JMP 2(PC)
  boundary.go:181	0x1001a3f80		aa0603e3		MOVD R6, R3
  boundary.go:181	0x1001a3f84		f9000001		MOVD R1, (R0)
  boundary.go:181	0x1001a3f88		d00070bb		ADRP 14770176(PC), R27
  boundary.go:181	0x1001a3f8c		b94b8361		MOVWU 2944(R27), R1
  boundary.go:181	0x1001a3f90		340000e1		CBZW R1, 7(PC)
  boundary.go:181	0x1001a3f94		a9409801		LDP 8(R0), (R1, R6)
  boundary.go:181	0x1001a3f98		f9400c07		MOVD 24(R0), R7
  boundary.go:181	0x1001a3f9c		97fb931d		CALL runtime.gcWriteBarrier6(SB)
  boundary.go:181	0x1001a3fa0		a9000722		STP (R2, R1), (R25)
  boundary.go:181	0x1001a3fa4		a9011b23		STP (R3, R6), 16(R25)
  boundary.go:181	0x1001a3fa8		a9021f25		STP (R5, R7), 32(R25)
  boundary.go:181	0x1001a3fac		a9008c02		STP (R2, R3), 8(R0)
  boundary.go:181	0x1001a3fb0		f9000c05		MOVD R5, 24(R0)
  boundary.go:181	0x1001a3fb4		3900b004		MOVB R4, 44(R0)
  boundary.go:182	0x1001a3fb8		b24003e0		ORR $1, ZR, R0
  boundary.go:182	0x1001a3fbc		f85f83fd		MOVD -8(RSP), R29
  boundary.go:182	0x1001a3fc0		f84307fe		MOVD.P 48(RSP), R30
  boundary.go:182	0x1001a3fc4		d65f03c0		RET
  boundary.go:176	0x1001a3fc8		aa1f03e0		MOVD ZR, R0
  boundary.go:176	0x1001a3fcc		f85f83fd		MOVD -8(RSP), R29
  boundary.go:176	0x1001a3fd0		f84307fe		MOVD.P 48(RSP), R30
  boundary.go:176	0x1001a3fd4		d65f03c0		RET
  boundary.go:173	0x1001a3fd8		a90087e0		STP (R0, R1), 8(RSP)
  boundary.go:173	0x1001a3fdc		a9018fe2		STP (R2, R3), 24(RSP)
  boundary.go:173	0x1001a3fe0		3900a3e4		MOVB R4, 40(RSP)
  boundary.go:173	0x1001a3fe4		aa1e03e3		MOVD R30, R3
  boundary.go:173	0x1001a3fe8		97fb8b6a		CALL runtime.morestack_noctxt.abi0(SB)
  boundary.go:173	0x1001a3fec		a94087e0		LDP 8(RSP), (R0, R1)
  boundary.go:173	0x1001a3ff0		a9418fe2		LDP 24(RSP), (R2, R3)
  boundary.go:173	0x1001a3ff4		3940a3e4		MOVBU 40(RSP), R4
  boundary.go:173	0x1001a3ff8		17ffffa6		JMP github.com/MontFerret/ferret/v2/pkg/internal/lifetime.(*Boundary).Enter(SB)
  boundary.go:173	0x1001a3ffc		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/runtime.ForEach(SB) $scratch/w/H/pkg/runtime/iterator.go
  iterator.go:26	0x1001c5510		f9400b90		MOVD 16(R28), R16
  iterator.go:26	0x1001c5514		eb3063ff		CMP R16, RSP
  iterator.go:26	0x1001c5518		54000bc9		BLS 94(PC)
  iterator.go:26	0x1001c551c		f8180ffe		MOVD.W R30, -128(RSP)
  iterator.go:26	0x1001c5520		f81f83fd		MOVD R29, -8(RSP)
  iterator.go:26	0x1001c5524		d10023fd		SUB $8, RSP, R29
  iterator.go:26	0x1001c5528		f90047e0		MOVD R0, 136(RSP)
  iterator.go:26	0x1001c552c		f9004be1		MOVD R1, 144(RSP)
  iterator.go:26	0x1001c5530		f9003bff		MOVD ZR, 112(RSP)
  iterator.go:29	0x1001c5534		f90057e4		MOVD R4, 168(RSP)
  iterator.go:29	0x1001c5538		f9004fe2		MOVD R2, 152(RSP)
  iterator.go:29	0x1001c553c		f90053e3		MOVD R3, 160(RSP)
  iterator.go:26	0x1001c5540		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:26	0x1001c5544		a9047fff		STP (ZR, ZR), 64(RSP)
  iterator.go:29	0x1001c5548		b40003c2		CBZ R2, 30(PC)
  iterator.go:29	0x1001c554c		b9401045		MOVWU 16(R2), R5
  iterator.go:29	0x1001c5550		d28c0ae6		MOVD $24663, R6
  iterator.go:29	0x1001c5554		f2a2d866		MOVK $(5827<<16), R6
  iterator.go:29	0x1001c5558		6b0600bf		CMPW R6, R5
  iterator.go:29	0x1001c555c		540000c1		BNE 6(PC)
  iterator.go:30	0x1001c5560		f0006905		ADRP 13774848(PC), R5
  iterator.go:30	0x1001c5564		911200a5		ADD $1152, R5, R5
  iterator.go:30	0x1001c5568		eb05005f		CMP R5, R2
  iterator.go:30	0x1001c556c		54000260		BEQ 19(PC)
  iterator.go:30	0x1001c5570		14000014		JMP 20(PC)
  iterator.go:29	0x1001c5574		d28bd8e6		MOVD $24263, R6
  iterator.go:29	0x1001c5578		f2a6d806		MOVK $(14016<<16), R6
  iterator.go:29	0x1001c557c		6b0600bf		CMPW R6, R5
  iterator.go:29	0x1001c5580		540000c1		BNE 6(PC)
  iterator.go:30	0x1001c5584		f0006905		ADRP 13774848(PC), R5
  iterator.go:30	0x1001c5588		911180a5		ADD $1120, R5, R5
  iterator.go:30	0x1001c558c		eb05005f		CMP R5, R2
  iterator.go:30	0x1001c5590		54000140		BEQ 10(PC)
  iterator.go:30	0x1001c5594		1400000b		JMP 11(PC)
  iterator.go:29	0x1001c5598		d28b2f06		MOVD $22904, R6
  iterator.go:29	0x1001c559c		f2a8cd26		MOVK $(18025<<16), R6
  iterator.go:29	0x1001c55a0		2b0600bf		CMNW R6, R5
  iterator.go:29	0x1001c55a4		540000e1		BNE 7(PC)
  iterator.go:30	0x1001c55a8		f0006905		ADRP 13774848(PC), R5
  iterator.go:30	0x1001c55ac		911100a5		ADD $1088, R5, R5
  iterator.go:30	0x1001c55b0		eb05005f		CMP R5, R2
  iterator.go:30	0x1001c55b4		54000061		BNE 3(PC)
  iterator.go:35	0x1001c55b8		aa1f03e5		MOVD ZR, R5
  iterator.go:29	0x1001c55bc		14000006		JMP 6(PC)
  iterator.go:32	0x1001c55c0		aa1f03e2		MOVD ZR, R2
  iterator.go:32	0x1001c55c4		97ff79d3		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB)
  iterator.go:36	0x1001c55c8		f94053e3		MOVD 160(RSP), R3
  iterator.go:35	0x1001c55cc		aa0203e5		MOVD R2, R5
  iterator.go:36	0x1001c55d0		f9404fe2		MOVD 152(RSP), R2
  iterator.go:35	0x1001c55d4		f9002be1		MOVD R1, 80(RSP)
  iterator.go:35	0x1001c55d8		f9001fe0		MOVD R0, 56(RSP)
  iterator.go:35	0x1001c55dc		b0000064		ADRP 53248(PC), R4
  iterator.go:35	0x1001c55e0		913c8084		ADD $3872, R4, R4
  iterator.go:35	0x1001c55e4		a90597e4		STP (R4, R5), 88(RSP)
  iterator.go:35	0x1001c55e8		910103e4		ADD $64, RSP, R4
  iterator.go:35	0x1001c55ec		f90037e4		MOVD R4, 104(RSP)
  iterator.go:35	0x1001c55f0		910163e4		ADD $88, RSP, R4
  iterator.go:35	0x1001c55f4		f9003be4		MOVD R4, 112(RSP)
  iterator.go:35	0x1001c55f8		b24003e4		ORR $1, ZR, R4
  iterator.go:35	0x1001c55fc		3900dfe4		MOVB R4, 55(RSP)
  iterator.go:36	0x1001c5600		f9400c44		MOVD 24(R2), R4
  iterator.go:36	0x1001c5604		aa0103e2		MOVD R1, R2
  iterator.go:36	0x1001c5608		aa0003e1		MOVD R0, R1
  iterator.go:36	0x1001c560c		aa0303e0		MOVD R3, R0
  iterator.go:36	0x1001c5610		d63f0080		CALL (R4)
  iterator.go:36	0x1001c5614		a9040fe2		STP (R2, R3), 64(RSP)
  iterator.go:37	0x1001c5618		b4000122		CBZ R2, 9(PC)
  iterator.go:38	0x1001c561c		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:38	0x1001c5620		f9403bfa		MOVD 112(RSP), R26
  iterator.go:38	0x1001c5624		f9400340		MOVD (R26), R0
  iterator.go:38	0x1001c5628		d63f0000		CALL (R0)
  iterator.go:38	0x1001c562c		a94407e0		LDP 64(RSP), (R0, R1)
  iterator.go:38	0x1001c5630		f85f83fd		MOVD -8(RSP), R29
  iterator.go:38	0x1001c5634		f84807fe		MOVD.P 128(RSP), R30
  iterator.go:38	0x1001c5638		d65f03c0		RET
  iterator.go:40	0x1001c563c		aa0003e2		MOVD R0, R2
  iterator.go:40	0x1001c5640		aa0103e3		MOVD R1, R3
  iterator.go:40	0x1001c5644		f94057e4		MOVD 168(RSP), R4
  iterator.go:40	0x1001c5648		f9401fe0		MOVD 56(RSP), R0
  iterator.go:40	0x1001c564c		f9402be1		MOVD 80(RSP), R1
  iterator.go:40	0x1001c5650		9400001c		CALL github.com/MontFerret/ferret/v2/pkg/runtime.ForEachIter(SB)
  iterator.go:40	0x1001c5654		a90407e0		STP (R0, R1), 64(RSP)
  iterator.go:40	0x1001c5658		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:40	0x1001c565c		f9403bfa		MOVD 112(RSP), R26
  iterator.go:40	0x1001c5660		f9400345		MOVD (R26), R5
  iterator.go:40	0x1001c5664		d63f00a0		CALL (R5)
  iterator.go:40	0x1001c5668		a94407e0		LDP 64(RSP), (R0, R1)
  iterator.go:40	0x1001c566c		f85f83fd		MOVD -8(RSP), R29
  iterator.go:40	0x1001c5670		f84807fe		MOVD.P 128(RSP), R30
  iterator.go:40	0x1001c5674		d65f03c0		RET
  iterator.go:40	0x1001c5678		97fa01d2		CALL runtime.deferreturn(SB)
  iterator.go:40	0x1001c567c		f94023e0		MOVD 64(RSP), R0
  iterator.go:40	0x1001c5680		f94027e1		MOVD 72(RSP), R1
  iterator.go:40	0x1001c5684		f85f83fd		MOVD -8(RSP), R29
  iterator.go:40	0x1001c5688		f84807fe		MOVD.P 128(RSP), R30
  iterator.go:40	0x1001c568c		d65f03c0		RET
  iterator.go:26	0x1001c5690		a90087e0		STP (R0, R1), 8(RSP)
  iterator.go:26	0x1001c5694		a9018fe2		STP (R2, R3), 24(RSP)
  iterator.go:26	0x1001c5698		f90017e4		MOVD R4, 40(RSP)
  iterator.go:26	0x1001c569c		aa1e03e3		MOVD R30, R3
  iterator.go:26	0x1001c56a0		97fb05bc		CALL runtime.morestack_noctxt.abi0(SB)
  iterator.go:26	0x1001c56a4		a94087e0		LDP 8(RSP), (R0, R1)
  iterator.go:26	0x1001c56a8		a9418fe2		LDP 24(RSP), (R2, R3)
  iterator.go:26	0x1001c56ac		f94017e4		MOVD 40(RSP), R4
  iterator.go:26	0x1001c56b0		17ffff98		JMP github.com/MontFerret/ferret/v2/pkg/runtime.ForEach(SB)
  iterator.go:26	0x1001c56b4		00000000		?
  iterator.go:26	0x1001c56b8		00000000		?
  iterator.go:26	0x1001c56bc		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/vm.(*execState).iterate(SB) $scratch/w/H/pkg/vm/guard.go
  guard.go:66		0x1005d64d0		f9400b90		MOVD 16(R28), R16
  guard.go:66		0x1005d64d4		d104c3f1		SUB $304, RSP, R17
  guard.go:66		0x1005d64d8		eb10023f		CMP R16, R17
  guard.go:66		0x1005d64dc		540031a9		BLS 397(PC)
  guard.go:66		0x1005d64e0		d106c3f4		SUB $432, RSP, R20
  guard.go:66		0x1005d64e4		a93ffa9d		STP (R29, R30), -8(R20)
  guard.go:66		0x1005d64e8		9100029f		MOVD R20, RSP
  guard.go:66		0x1005d64ec		d10023fd		SUB $8, RSP, R29
  guard.go:68		0x1005d64f0		f900dfe0		MOVD R0, 440(RSP)
  guard.go:68		0x1005d64f4		f900f3e5		MOVD R5, 480(RSP)
  guard.go:68		0x1005d64f8		f900f7e6		MOVD R6, 488(RSP)
  guard.go:68		0x1005d64fc		f900efe4		MOVD R4, 472(RSP)
  guard.go:68		0x1005d6500		f900e7e2		MOVD R2, 456(RSP)
  guard.go:68		0x1005d6504		f900e3e1		MOVD R1, 448(RSP)
  guard.go:68		0x1005d6508		f900ebe3		MOVD R3, 464(RSP)
  guard.go:67		0x1005d650c		f9401401		MOVD 40(R0), R1
  guard.go:67		0x1005d6510		90004040		ADRP 8421376(PC), R0
  guard.go:67		0x1005d6514		91192000		ADD $1608, R0, R0
  guard.go:67		0x1005d6518		aa0503e2		MOVD R5, R2
  guard.go:67		0x1005d651c		97e8c79d		CALL runtime.mapaccess2_fast64(SB)
  guard.go:67		0x1005d6520		f9400003		MOVD (R0), R3
  guard.go:68		0x1005d6524		36002081		TBZ $0, R1, 260(PC)
  guard.go:67		0x1005d6528		f90037e3		MOVD R3, 104(RSP)
  guard.go:71		0x1005d652c		f940ebe0		MOVD 464(RSP), R0
  guard.go:71		0x1005d6530		b4000bc0		CBZ R0, 94(PC)
  guard.go:71		0x1005d6534		b9401004		MOVWU 16(R0), R4
  guard.go:71		0x1005d6538		d28c0ae5		MOVD $24663, R5
  guard.go:71		0x1005d653c		f2a2d865		MOVK $(5827<<16), R5
  guard.go:71		0x1005d6540		6b05009f		CMPW R5, R4
  guard.go:71		0x1005d6544		540000c1		BNE 6(PC)
  guard.go:72		0x1005d6548		d0004884		ADRP 9510912(PC), R4
  guard.go:72		0x1005d654c		91120084		ADD $1152, R4, R4
  guard.go:72		0x1005d6550		eb04001f		CMP R4, R0
  guard.go:72		0x1005d6554		54000260		BEQ 19(PC)
  guard.go:72		0x1005d6558		14000054		JMP 84(PC)
  guard.go:71		0x1005d655c		d28bd8e5		MOVD $24263, R5
  guard.go:71		0x1005d6560		f2a6d805		MOVK $(14016<<16), R5
  guard.go:71		0x1005d6564		6b05009f		CMPW R5, R4
  guard.go:71		0x1005d6568		540000c1		BNE 6(PC)
  guard.go:72		0x1005d656c		d0004884		ADRP 9510912(PC), R4
  guard.go:72		0x1005d6570		91118084		ADD $1120, R4, R4
  guard.go:72		0x1005d6574		eb04001f		CMP R4, R0
  guard.go:72		0x1005d6578		54000140		BEQ 10(PC)
  guard.go:72		0x1005d657c		1400004b		JMP 75(PC)
  guard.go:71		0x1005d6580		d28b2f05		MOVD $22904, R5
  guard.go:71		0x1005d6584		f2a8cd25		MOVK $(18025<<16), R5
  guard.go:71		0x1005d6588		2b05009f		CMNW R5, R4
  guard.go:71		0x1005d658c		540008e1		BNE 71(PC)
  guard.go:72		0x1005d6590		d0004884		ADRP 9510912(PC), R4
  guard.go:72		0x1005d6594		91110084		ADD $1088, R4, R4
  guard.go:72		0x1005d6598		eb04001f		CMP R4, R0
  guard.go:72		0x1005d659c		54000861		BNE 67(PC)
  guard.go:73		0x1005d65a0		f9400c03		MOVD 24(R0), R3
  guard.go:73		0x1005d65a4		f940efe0		MOVD 472(RSP), R0
  guard.go:73		0x1005d65a8		f940e3e1		MOVD 448(RSP), R1
  guard.go:73		0x1005d65ac		f940e7e2		MOVD 456(RSP), R2
  guard.go:73		0x1005d65b0		d63f0060		CALL (R3)
  guard.go:74		0x1005d65b4		b5000702		CBNZ R2, 56(PC)
  guard.go:73		0x1005d65b8		f90083e3		MOVD R3, 256(RSP)
  guard.go:73		0x1005d65bc		f9003be2		MOVD R2, 112(RSP)
  guard.go:75		0x1005d65c0		d503201f		NOOP
  iterator.go:39	0x1005d65c4		9102e3e3		ADD $184, RSP, R3
  iterator.go:39	0x1005d65c8		a9007c7f		STP (ZR, ZR), (R3)
  iterator.go:39	0x1005d65cc		a9017c7f		STP (ZR, ZR), 16(R3)
  iterator.go:39	0x1005d65d0		a9027c7f		STP (ZR, ZR), 32(R3)
  iterator.go:62	0x1005d65d4		a90b87e0		STP (R0, R1), 184(RSP)
  iterator.go:63	0x1005d65d8		b0004c1b		ADRP 9965568(PC), R27
  iterator.go:63	0x1005d65dc		f9450363		MOVD 2560(R27), R3
  iterator.go:63	0x1005d65e0		b00048a4		ADRP 9523200(PC), R4
  iterator.go:63	0x1005d65e4		912d0084		ADD $2880, R4, R4
  iterator.go:63	0x1005d65e8		a90c8fe4		STP (R4, R3), 200(RSP)
  iterator.go:64	0x1005d65ec		a90d8fe4		STP (R4, R3), 216(RSP)
  iterator.go:38	0x1005d65f0		b27c07e0		ORR $48, ZR, R0
  iterator.go:38	0x1005d65f4		b00043c1		ADRP 8884224(PC), R1
  iterator.go:38	0x1005d65f8		91176021		ADD $1496, R1, R1
  iterator.go:38	0x1005d65fc		b24003e2		ORR $1, ZR, R2
  iterator.go:38	0x1005d6600		97e915b0		CALL runtime.mallocgcSmallScanNoHeaderSC5(SB)
  iterator.go:39	0x1005d6604		f0004f1b		ADRP 10366976(PC), R27
  iterator.go:39	0x1005d6608		b94b8363		MOVWU 2944(R27), R3
  iterator.go:39	0x1005d660c		34000103		CBZW R3, 8(PC)
  iterator.go:38	0x1005d6610		f90077e0		MOVD R0, 232(RSP)
  iterator.go:39	0x1005d6614		aa0003e1		MOVD R0, R1
  iterator.go:39	0x1005d6618		9102e3e2		ADD $184, RSP, R2
  iterator.go:39	0x1005d661c		900045a0		ADRP 9125888(PC), R0
  iterator.go:39	0x1005d6620		912cc000		ADD $2864, R0, R0
  iterator.go:39	0x1005d6624		97e92053		CALL runtime.wbMove(SB)
  iterator.go:39	0x1005d6628		f94077e0		MOVD 232(RSP), R0
  iterator.go:39	0x1005d662c		9102e3fb		ADD $184, RSP, R27
  iterator.go:39	0x1005d6630		ad400760		FLDPQ (R27), (F0, F1)
  iterator.go:39	0x1005d6634		3ccd83e2		FMOVQ 216(RSP), F2
  iterator.go:39	0x1005d6638		ad000400		FSTPQ (F0, F1), (R0)
  iterator.go:39	0x1005d663c		3d800802		FMOVQ F2, 32(R0)
  guard.go:75		0x1005d6640		d503201f		NOOP
  state.go:555		0x1005d6644		d503201f		NOOP
  state.go:549		0x1005d6648		f940f7e1		MOVD 488(RSP), R1
  state.go:549		0x1005d664c		b7f80201		TBNZ $63, R1, 16(PC)
  state.go:550		0x1005d6650		f940dfe2		MOVD 440(RSP), R2
  state.go:550		0x1005d6654		a94d0c42		LDP 208(R2), (R2, R3)
  state.go:550		0x1005d6658		eb03003f		CMP R3, R1
  state.go:550		0x1005d665c		54002562		BCS 299(PC)
  state.go:550		0x1005d6660		8b011042		ADD R1<<4, R2, R2
  state.go:550		0x1005d6664		d00048a3		ADRP 9527296(PC), R3
  state.go:550		0x1005d6668		9102c063		ADD $176, R3, R3
  state.go:550		0x1005d666c		f9000043		MOVD R3, (R2)
  state.go:550		0x1005d6670		f0004f1b		ADRP 10366976(PC), R27
  state.go:550		0x1005d6674		b94b8363		MOVWU 2944(R27), R3
  state.go:550		0x1005d6678		34000083		CBZW R3, 4(PC)
  state.go:550		0x1005d667c		f9400443		MOVD 8(R2), R3
  state.go:550		0x1005d6680		97eac954		CALL runtime.gcWriteBarrier2(SB)
  state.go:550		0x1005d6684		a9000f20		STP (R0, R3), (R25)
  state.go:550		0x1005d6688		f9000440		MOVD R0, 8(R2)
  guard.go:77		0x1005d668c		f9403be2		MOVD 112(RSP), R2
  guard.go:77		0x1005d6690		f94083e3		MOVD 256(RSP), R3
  guard.go:77		0x1005d6694		aa0203e0		MOVD R2, R0
  guard.go:77		0x1005d6698		aa0303e1		MOVD R3, R1
  guard.go:77		0x1005d669c		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:77		0x1005d66a0		9106c3ff		ADD $432, RSP, RSP
  guard.go:77		0x1005d66a4		d65f03c0		RET
  guard.go:79		0x1005d66a8		900044c0		ADRP 9011200(PC), R0
  guard.go:79		0x1005d66ac		91162000		ADD $1416, R0, R0
  guard.go:79		0x1005d66b0		97e910a4		CALL runtime.newobject(SB)
  guard.go:82		0x1005d66b4		f940dfe1		MOVD 440(RSP), R1
  guard.go:82		0x1005d66b8		a9400c22		LDP (R1), (R2, R3)
  guard.go:82		0x1005d66bc		b4000163		CBZ R3, 11(PC)
  guard.go:83		0x1005d66c0		d37df065		LSL $3, R3, R5
  guard.go:83		0x1005d66c4		8b0508a5		ADD R5<<2, R5, R5
  guard.go:83		0x1005d66c8		d100a0a5		SUB $40, R5, R5
  guard.go:83		0x1005d66cc		8b0200a5		ADD R2, R5, R5
  guard.go:83		0x1005d66d0		f94010a5		MOVD 32(R5), R5
  guard.go:28		0x1005d66d4		9100c0a6		ADD $48, R5, R6
  guard.go:28		0x1005d66d8		f94024a5		MOVD 72(R5), R5
  boundary.go:186	0x1005d66dc		f10000bf		CMP $0, R5
  guard.go:83		0x1005d66e0		9a9f10c3		CSEL NE, R6, ZR, R3
  guard.go:28		0x1005d66e4		14000002		JMP 2(PC)
  guard.go:85		0x1005d66e8		aa1f03e3		MOVD ZR, R3
  guard.go:79		0x1005d66ec		f9007be0		MOVD R0, 240(RSP)
  guard.go:85		0x1005d66f0		9100c000		ADD $48, R0, R0
  guard.go:85		0x1005d66f4		f900d3e0		MOVD R0, 416(RSP)
  guard.go:85		0x1005d66f8		f940e3e1		MOVD 448(RSP), R1
  guard.go:85		0x1005d66fc		f940e7e2		MOVD 456(RSP), R2
  guard.go:85		0x1005d6700		aa1f03e4		MOVD ZR, R4
  guard.go:85		0x1005d6704		97ef35e3		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.(*Boundary).Enter(SB)
  guard.go:85		0x1005d6708		36001020		TBZ $0, R0, 129(PC)
  stack.go:33		0x1005d670c		f940dfe5		MOVD 440(RSP), R5
  stack.go:33		0x1005d6710		f94048a6		MOVD 144(R5), R6
  guard.go:90		0x1005d6714		f940f3e7		MOVD 480(RSP), R7
  guard.go:90		0x1005d6718		a9161fe6		STP (R6, R7), 352(RSP)
  guard.go:90		0x1005d671c		f94037e6		MOVD 104(RSP), R6
  guard.go:90		0x1005d6720		f940f7e7		MOVD 488(RSP), R7
  guard.go:90		0x1005d6724		a9171fe6		STP (R6, R7), 368(RSP)
  guard.go:90		0x1005d6728		f9407be6		MOVD 240(RSP), R6
  guard.go:90		0x1005d672c		f900c3e6		MOVD R6, 384(RSP)
  guard.go:90		0x1005d6730		f94008a2		MOVD 16(R5), R2
  guard.go:90		0x1005d6734		a94020a0		LDP (R5), (R0, R8)
  guard.go:90		0x1005d6738		91000501		ADD $1, R8, R1
  guard.go:90		0x1005d673c		eb01005f		CMP R1, R2
  guard.go:90		0x1005d6740		54000202		BCS 16(PC)
  guard.go:90		0x1005d6744		b24003e3		ORR $1, ZR, R3
  guard.go:90		0x1005d6748		90004664		ADRP 9224192(PC), R4
  guard.go:90		0x1005d674c		91202084		ADD $2056, R4, R4
  guard.go:90		0x1005d6750		97eab574		CALL runtime.growslice(SB)
  guard.go:90		0x1005d6754		f940dfe5		MOVD 440(RSP), R5
  guard.go:90		0x1005d6758		f90008a2		MOVD R2, 16(R5)
  guard.go:90		0x1005d675c		f0004f1b		ADRP 10366976(PC), R27
  guard.go:90		0x1005d6760		b94b8366		MOVWU 2944(R27), R6
  guard.go:90		0x1005d6764		34000086		CBZW R6, 4(PC)
  guard.go:90		0x1005d6768		f94000a3		MOVD (R5), R3
  guard.go:90		0x1005d676c		97eac919		CALL runtime.gcWriteBarrier2(SB)
  guard.go:90		0x1005d6770		a9000f20		STP (R0, R3), (R25)
  guard.go:90		0x1005d6774		f90000a0		MOVD R0, (R5)
  guard.go:96		0x1005d6778		f9407be6		MOVD 240(RSP), R6
  state.go:549		0x1005d677c		f940f7e7		MOVD 488(RSP), R7
  guard.go:90		0x1005d6780		f90004a1		MOVD R1, 8(R5)
  guard.go:90		0x1005d6784		d37df023		LSL $3, R1, R3
  guard.go:90		0x1005d6788		8b030863		ADD R3<<2, R3, R3
  guard.go:90		0x1005d678c		d100a063		SUB $40, R3, R3
  guard.go:90		0x1005d6790		8b030001		ADD R3, R0, R1
  guard.go:90		0x1005d6794		f0004f1b		ADRP 10366976(PC), R27
  guard.go:90		0x1005d6798		b94b8363		MOVWU 2944(R27), R3
  guard.go:90		0x1005d679c		340000e3		CBZW R3, 7(PC)
  guard.go:90		0x1005d67a0		f900cfe1		MOVD R1, 408(RSP)
  guard.go:90		0x1005d67a4		90004660		ADRP 9224192(PC), R0
  guard.go:90		0x1005d67a8		91202000		ADD $2056, R0, R0
  guard.go:90		0x1005d67ac		910583e2		ADD $352, RSP, R2
  guard.go:90		0x1005d67b0		97e91ff0		CALL runtime.wbMove(SB)
  guard.go:90		0x1005d67b4		f940cfe1		MOVD 408(RSP), R1
  guard.go:90		0x1005d67b8		ad4b07e0		FLDPQ 352(RSP), (F0, F1)
  guard.go:90		0x1005d67bc		f940c3e3		MOVD 384(RSP), R3
  guard.go:90		0x1005d67c0		ad000420		FSTPQ (F0, F1), (R1)
  guard.go:90		0x1005d67c4		f9001023		MOVD R3, 32(R1)
  guard.go:91		0x1005d67c8		f940ebe3		MOVD 464(RSP), R3
  guard.go:91		0x1005d67cc		f9400c63		MOVD 24(R3), R3
  guard.go:91		0x1005d67d0		f940efe0		MOVD 472(RSP), R0
  guard.go:91		0x1005d67d4		d00048a1		ADRP 9527296(PC), R1
  guard.go:91		0x1005d67d8		913ae021		ADD $3768, R1, R1
  guard.go:91		0x1005d67dc		f940d3e2		MOVD 416(RSP), R2
  guard.go:91		0x1005d67e0		d63f0060		CALL (R3)
  guard.go:92		0x1005d67e4		b4000242		CBZ R2, 18(PC)
  guard.go:91		0x1005d67e8		f90043e2		MOVD R2, 128(RSP)
  guard.go:91		0x1005d67ec		f900cbe3		MOVD R3, 400(RSP)
  guard.go:93		0x1005d67f0		f940dfe0		MOVD 440(RSP), R0
  guard.go:93		0x1005d67f4		940000d3		CALL github.com/MontFerret/ferret/v2/pkg/vm.(*execState).popGuard(SB)
  guard.go:93		0x1005d67f8		f940dfe2		MOVD 440(RSP), R2
  guard.go:93		0x1005d67fc		a9419043		LDP 24(R2), (R3, R4)
  boundary.go:450	0x1005d6800		b4000103		CBZ R3, 8(PC)
  boundary.go:453	0x1005d6804		b4000ae0		CBZ R0, 87(PC)
  boundary.go:456	0x1005d6808		a91413e3		STP (R3, R4), 320(RSP)
  boundary.go:456	0x1005d680c		a91507e0		STP (R0, R1), 336(RSP)
  join.go:22		0x1005d6810		910503e3		ADD $320, RSP, R3
  join.go:22		0x1005d6814		aa1f03e4		MOVD ZR, R4
  join.go:22		0x1005d6818		aa1f03e0		MOVD ZR, R0
  join.go:22		0x1005d681c		14000064		JMP 100(PC)
  guard.go:93		0x1005d6820		aa0003e3		MOVD R0, R3
  guard.go:93		0x1005d6824		aa0103e4		MOVD R1, R4
  guard.go:93		0x1005d6828		1400004e		JMP 78(PC)
  iterator.go:39	0x1005d682c		910223e3		ADD $136, RSP, R3
  iterator.go:39	0x1005d6830		a9007c7f		STP (ZR, ZR), (R3)
  iterator.go:39	0x1005d6834		a9017c7f		STP (ZR, ZR), 16(R3)
  iterator.go:39	0x1005d6838		a9027c7f		STP (ZR, ZR), 32(R3)
  iterator.go:62	0x1005d683c		a90887e0		STP (R0, R1), 136(RSP)
  iterator.go:63	0x1005d6840		b0004c1b		ADRP 9965568(PC), R27
  iterator.go:63	0x1005d6844		f9450363		MOVD 2560(R27), R3
  iterator.go:63	0x1005d6848		b00048a4		ADRP 9523200(PC), R4
  iterator.go:63	0x1005d684c		912d0084		ADD $2880, R4, R4
  iterator.go:63	0x1005d6850		a9098fe4		STP (R4, R3), 152(RSP)
  iterator.go:64	0x1005d6854		a90a8fe4		STP (R4, R3), 168(RSP)
  iterator.go:38	0x1005d6858		910443e2		ADD $272, RSP, R2
  iterator.go:38	0x1005d685c		a9007c5f		STP (ZR, ZR), (R2)
  iterator.go:38	0x1005d6860		a9017c5f		STP (ZR, ZR), 16(R2)
  iterator.go:38	0x1005d6864		a9027c5f		STP (ZR, ZR), 32(R2)
  iterator.go:39	0x1005d6868		910223fb		ADD $136, RSP, R27
  iterator.go:39	0x1005d686c		ad400760		FLDPQ (R27), (F0, F1)
  iterator.go:39	0x1005d6870		3cca83e2		FMOVQ 168(RSP), F2
  iterator.go:39	0x1005d6874		ad0887e0		FSTPQ (F0, F1), 272(RSP)
  iterator.go:39	0x1005d6878		3d804fe2		FMOVQ F2, 304(RSP)
  guard.go:96		0x1005d687c		f0004f1b		ADRP 10366976(PC), R27
  guard.go:96		0x1005d6880		b94b8363		MOVWU 2944(R27), R3
  guard.go:96		0x1005d6884		340000a3		CBZW R3, 5(PC)
  guard.go:96		0x1005d6888		b00043c0		ADRP 8884224(PC), R0
  guard.go:96		0x1005d688c		91176000		ADD $1496, R0, R0
  guard.go:96		0x1005d6890		f9407be1		MOVD 240(RSP), R1
  guard.go:96		0x1005d6894		97e91fb7		CALL runtime.wbMove(SB)
  guard.go:96		0x1005d6898		ad4887e0		FLDPQ 272(RSP), (F0, F1)
  guard.go:96		0x1005d689c		3dc04fe2		FMOVQ 304(RSP), F2
  guard.go:96		0x1005d68a0		f9407be2		MOVD 240(RSP), R2
  guard.go:96		0x1005d68a4		ad000440		FSTPQ (F0, F1), (R2)
  guard.go:96		0x1005d68a8		3d800842		FMOVQ F2, 32(R2)
  guard.go:97		0x1005d68ac		d503201f		NOOP
  state.go:555		0x1005d68b0		d503201f		NOOP
  state.go:549		0x1005d68b4		f940f7e0		MOVD 488(RSP), R0
  state.go:549		0x1005d68b8		b7f80200		TBNZ $63, R0, 16(PC)
  state.go:550		0x1005d68bc		f940dfe3		MOVD 440(RSP), R3
  state.go:550		0x1005d68c0		a94d1063		LDP 208(R3), (R3, R4)
  state.go:550		0x1005d68c4		eb04001f		CMP R4, R0
  state.go:550		0x1005d68c8		540004a2		BCS 37(PC)
  state.go:550		0x1005d68cc		8b001063		ADD R0<<4, R3, R3
  state.go:550		0x1005d68d0		d00048a4		ADRP 9527296(PC), R4
  state.go:550		0x1005d68d4		91080084		ADD $512, R4, R4
  state.go:550		0x1005d68d8		f9000064		MOVD R4, (R3)
  state.go:550		0x1005d68dc		f0004f1b		ADRP 10366976(PC), R27
  state.go:550		0x1005d68e0		b94b8364		MOVWU 2944(R27), R4
  state.go:550		0x1005d68e4		34000084		CBZW R4, 4(PC)
  state.go:550		0x1005d68e8		f9400464		MOVD 8(R3), R4
  state.go:550		0x1005d68ec		97eac8b9		CALL runtime.gcWriteBarrier2(SB)
  state.go:550		0x1005d68f0		a9001322		STP (R2, R4), (R25)
  state.go:550		0x1005d68f4		f9000462		MOVD R2, 8(R3)
  guard.go:98		0x1005d68f8		aa1f03e0		MOVD ZR, R0
  guard.go:98		0x1005d68fc		aa1f03e1		MOVD ZR, R1
  guard.go:98		0x1005d6900		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:98		0x1005d6904		9106c3ff		ADD $432, RSP, RSP
  guard.go:98		0x1005d6908		d65f03c0		RET
  guard.go:86		0x1005d690c		d0004c1b		ADRP 9969664(PC), R27
  guard.go:86		0x1005d6910		9116c37b		ADD $1456, R27, R27
  guard.go:86		0x1005d6914		a9400760		LDP (R27), (R0, R1)
  guard.go:86		0x1005d6918		d00005e2		ADRP 778240(PC), R2
  guard.go:86		0x1005d691c		91028842		ADD $162, R2, R2
  guard.go:86		0x1005d6920		d2800263		MOVD $19, R3
  guard.go:86		0x1005d6924		97efa82b		CALL github.com/MontFerret/ferret/v2/pkg/runtime.Error(SB)
  guard.go:86		0x1005d6928		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:86		0x1005d692c		9106c3ff		ADD $432, RSP, RSP
  guard.go:86		0x1005d6930		d65f03c0		RET
  guard.go:69		0x1005d6934		d0004c1b		ADRP 9969664(PC), R27
  guard.go:69		0x1005d6938		9116c37b		ADD $1456, R27, R27
  guard.go:69		0x1005d693c		a9400760		LDP (R27), (R0, R1)
  guard.go:69		0x1005d6940		d0000602		ADRP 794624(PC), R2
  guard.go:69		0x1005d6944		9138f442		ADD $3645, R2, R2
  guard.go:69		0x1005d6948		d2800323		MOVD $25, R3
  guard.go:69		0x1005d694c		97efa821		CALL github.com/MontFerret/ferret/v2/pkg/runtime.Error(SB)
  guard.go:69		0x1005d6950		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:69		0x1005d6954		9106c3ff		ADD $432, RSP, RSP
  guard.go:69		0x1005d6958		d65f03c0		RET
  state.go:550		0x1005d695c		97eac951		CALL runtime.panicBounds(SB)
  guard.go:93		0x1005d6960		f9000c43		MOVD R3, 24(R2)
  guard.go:93		0x1005d6964		f0004f1b		ADRP 10366976(PC), R27
  guard.go:93		0x1005d6968		b94b8363		MOVWU 2944(R27), R3
  guard.go:93		0x1005d696c		34000083		CBZW R3, 4(PC)
  guard.go:93		0x1005d6970		f9401043		MOVD 32(R2), R3
  guard.go:93		0x1005d6974		97eac897		CALL runtime.gcWriteBarrier2(SB)
  guard.go:93		0x1005d6978		a9000f24		STP (R4, R3), (R25)
  guard.go:93		0x1005d697c		f9001044		MOVD R4, 32(R2)
  guard.go:94		0x1005d6980		f94043e0		MOVD 128(RSP), R0
  guard.go:94		0x1005d6984		f940cbe1		MOVD 400(RSP), R1
  guard.go:94		0x1005d6988		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:94		0x1005d698c		9106c3ff		ADD $432, RSP, RSP
  guard.go:94		0x1005d6990		d65f03c0		RET
  join.go:22		0x1005d6994		aa0303e5		MOVD R3, R5
  join.go:22		0x1005d6998		f9400066		MOVD (R3), R6
  join.go:23		0x1005d699c		f10000df		CMP $0, R6
  join.go:23		0x1005d69a0		9a800400		CINC NE, R0, R0
  join.go:22		0x1005d69a4		910040a3		ADD $16, R5, R3
  join.go:22		0x1005d69a8		91000484		ADD $1, R4, R4
  join.go:22		0x1005d69ac		f100089f		CMP $2, R4
  join.go:22		0x1005d69b0		54ffff2b		BLT -7(PC)
  join.go:27		0x1005d69b4		b4000380		CBZ R0, 28(PC)
  join.go:22		0x1005d69b8		f9002fe0		MOVD R0, 88(RSP)
  join.go:31		0x1005d69bc		aa1f03e1		MOVD ZR, R1
  join.go:31		0x1005d69c0		aa0003e2		MOVD R0, R2
  join.go:31		0x1005d69c4		f0004360		ADRP 8843264(PC), R0
  join.go:31		0x1005d69c8		910f0000		ADD $960, R0, R0
  join.go:31		0x1005d69cc		97eab4a1		CALL runtime.makeslice(SB)
  join.go:31		0x1005d69d0		f900c7e0		MOVD R0, 392(RSP)
  join.go:30		0x1005d69d4		b27d07e0		ORR $24, ZR, R0
  join.go:30		0x1005d69d8		d00043a1		ADRP 8871936(PC), R1
  join.go:30		0x1005d69dc		9110a021		ADD $1064, R1, R1
  join.go:30		0x1005d69e0		b24003e2		ORR $1, ZR, R2
  join.go:30		0x1005d69e4		97e912eb		CALL runtime.mallocgcSmallScanNoHeaderSC3(SB)
  join.go:31		0x1005d69e8		f9402fe3		MOVD 88(RSP), R3
  join.go:31		0x1005d69ec		f9000803		MOVD R3, 16(R0)
  join.go:31		0x1005d69f0		f0004f1b		ADRP 10366976(PC), R27
  join.go:31		0x1005d69f4		b94b8363		MOVWU 2944(R27), R3
  join.go:31		0x1005d69f8		35000063		CBNZW R3, 3(PC)
  join.go:31		0x1005d69fc		f940c7e5		MOVD 392(RSP), R5
  join.go:31		0x1005d6a00		14000004		JMP 4(PC)
  join.go:31		0x1005d6a04		97eac86f		CALL runtime.gcWriteBarrier1(SB)
  join.go:31		0x1005d6a08		f940c7e5		MOVD 392(RSP), R5
  join.go:31		0x1005d6a0c		f9000325		MOVD R5, (R25)
  join.go:30		0x1005d6a10		f90087e0		MOVD R0, 264(RSP)
  join.go:31		0x1005d6a14		f9000005		MOVD R5, (R0)
  join.go:33		0x1005d6a18		910503e5		ADD $320, RSP, R5
  join.go:33		0x1005d6a1c		aa1f03e6		MOVD ZR, R6
  join.go:33		0x1005d6a20		14000008		JMP 8(PC)
  guard.go:93		0x1005d6a24		aa1f03e0		MOVD ZR, R0
  guard.go:93		0x1005d6a28		aa1f03e1		MOVD ZR, R1
  guard.go:93		0x1005d6a2c		aa0003e3		MOVD R0, R3
  guard.go:93		0x1005d6a30		aa0103e4		MOVD R1, R4
  guard.go:93		0x1005d6a34		17ffffcb		JMP -53(PC)
  join.go:33		0x1005d6a38		910040a5		ADD $16, R5, R5
  join.go:33		0x1005d6a3c		910004c6		ADD $1, R6, R6
  join.go:33		0x1005d6a40		f10008df		CMP $2, R6
  join.go:33		0x1005d6a44		5400058a		BGE 44(PC)
  join.go:33		0x1005d6a48		a94020a7		LDP (R5), (R7, R8)
  join.go:34		0x1005d6a4c		b4ffff67		CBZ R7, -5(PC)
  join.go:35		0x1005d6a50		a9402809		LDP (R0), (R9, R10)
  join.go:35		0x1005d6a54		91000541		ADD $1, R10, R1
  join.go:35		0x1005d6a58		f9400802		MOVD 16(R0), R2
  join.go:35		0x1005d6a5c		eb01005f		CMP R1, R2
  join.go:35		0x1005d6a60		54000322		BCS 25(PC)
  join.go:33		0x1005d6a64		f9003fe6		MOVD R6, 120(RSP)
  join.go:33		0x1005d6a68		f900c7e5		MOVD R5, 392(RSP)
  join.go:33		0x1005d6a6c		f9007fe8		MOVD R8, 248(RSP)
  join.go:33		0x1005d6a70		f90033e7		MOVD R7, 96(RSP)
  join.go:35		0x1005d6a74		aa0903e0		MOVD R9, R0
  join.go:35		0x1005d6a78		b24003e3		ORR $1, ZR, R3
  join.go:35		0x1005d6a7c		f0004364		ADRP 8843264(PC), R4
  join.go:35		0x1005d6a80		910f0084		ADD $960, R4, R4
  join.go:35		0x1005d6a84		97eab4a7		CALL runtime.growslice(SB)
  join.go:35		0x1005d6a88		f94087e5		MOVD 264(RSP), R5
  join.go:35		0x1005d6a8c		f90008a2		MOVD R2, 16(R5)
  join.go:35		0x1005d6a90		f0004f1b		ADRP 10366976(PC), R27
  join.go:35		0x1005d6a94		b94b8366		MOVWU 2944(R27), R6
  join.go:35		0x1005d6a98		34000086		CBZW R6, 4(PC)
  join.go:35		0x1005d6a9c		f94000a6		MOVD (R5), R6
  join.go:35		0x1005d6aa0		97eac84c		CALL runtime.gcWriteBarrier2(SB)
  join.go:35		0x1005d6aa4		a9001b20		STP (R0, R6), (R25)
  join.go:35		0x1005d6aa8		f90000a0		MOVD R0, (R5)
  join.go:33		0x1005d6aac		f940c7e5		MOVD 392(RSP), R5
  join.go:33		0x1005d6ab0		f9403fe6		MOVD 120(RSP), R6
  join.go:35		0x1005d6ab4		f94033e7		MOVD 96(RSP), R7
  join.go:35		0x1005d6ab8		f9407fe8		MOVD 248(RSP), R8
  join.go:35		0x1005d6abc		aa0003e9		MOVD R0, R9
  join.go:35		0x1005d6ac0		f94087e0		MOVD 264(RSP), R0
  join.go:35		0x1005d6ac4		f9000401		MOVD R1, 8(R0)
  join.go:35		0x1005d6ac8		d100042a		SUB $1, R1, R10
  join.go:35		0x1005d6acc		8b0a1129		ADD R10<<4, R9, R9
  join.go:35		0x1005d6ad0		f9000127		MOVD R7, (R9)
  join.go:35		0x1005d6ad4		f0004f1b		ADRP 10366976(PC), R27
  join.go:35		0x1005d6ad8		b94b8367		MOVWU 2944(R27), R7
  join.go:35		0x1005d6adc		34000087		CBZW R7, 4(PC)
  join.go:35		0x1005d6ae0		f9400527		MOVD 8(R9), R7
  join.go:35		0x1005d6ae4		97eac83b		CALL runtime.gcWriteBarrier2(SB)
  join.go:35		0x1005d6ae8		a9001f28		STP (R8, R7), (R25)
  join.go:35		0x1005d6aec		f9000528		MOVD R8, 8(R9)
  join.go:35		0x1005d6af0		17ffffd2		JMP -46(PC)
  guard.go:93		0x1005d6af4		f940dfe2		MOVD 440(RSP), R2
  guard.go:93		0x1005d6af8		d0004880		ADRP 9510912(PC), R0
  guard.go:93		0x1005d6afc		91000000		ADD $0, R0, R0
  guard.go:93		0x1005d6b00		f94087e1		MOVD 264(RSP), R1
  boundary.go:456	0x1005d6b04		17ffffca		JMP -54(PC)
  state.go:550		0x1005d6b08		97eac8e6		CALL runtime.panicBounds(SB)
  state.go:550		0x1005d6b0c		d503201f		NOOP
  guard.go:66		0x1005d6b10		a90087e0		STP (R0, R1), 8(RSP)
  guard.go:66		0x1005d6b14		a9018fe2		STP (R2, R3), 24(RSP)
  guard.go:66		0x1005d6b18		a90297e4		STP (R4, R5), 40(RSP)
  guard.go:66		0x1005d6b1c		f9001fe6		MOVD R6, 56(RSP)
  guard.go:66		0x1005d6b20		aa1e03e3		MOVD R30, R3
  guard.go:66		0x1005d6b24		97eac09b		CALL runtime.morestack_noctxt.abi0(SB)
  guard.go:66		0x1005d6b28		a94087e0		LDP 8(RSP), (R0, R1)
  guard.go:66		0x1005d6b2c		a9418fe2		LDP 24(RSP), (R2, R3)
  guard.go:66		0x1005d6b30		a94297e4		LDP 40(RSP), (R4, R5)
  guard.go:66		0x1005d6b34		f9401fe6		MOVD 56(RSP), R6
  guard.go:66		0x1005d6b38		17fffe66		JMP github.com/MontFerret/ferret/v2/pkg/vm.(*execState).iterate(SB)
  guard.go:66		0x1005d6b3c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/stdlib/collections.reverseList(SB) $scratch/w/H/pkg/stdlib/collections/reverse.go
  reverse.go:38		0x100603450		f9400b90		MOVD 16(R28), R16
  reverse.go:38		0x100603454		d10103f1		SUB $64, RSP, R17
  reverse.go:38		0x100603458		eb10023f		CMP R16, R17
  reverse.go:38		0x10060345c		54001b49		BLS 218(PC)
  reverse.go:38		0x100603460		f8140ffe		MOVD.W R30, -192(RSP)
  reverse.go:38		0x100603464		f81f83fd		MOVD R29, -8(RSP)
  reverse.go:38		0x100603468		d10023fd		SUB $8, RSP, R29
  reverse.go:38		0x10060346c		f9005bff		MOVD ZR, 176(RSP)
  reverse.go:40		0x100603470		f90067e0		MOVD R0, 200(RSP)
  reverse.go:40		0x100603474		f90073e3		MOVD R3, 224(RSP)
  reverse.go:40		0x100603478		f9006fe2		MOVD R2, 216(RSP)
  reverse.go:40		0x10060347c		f9006be1		MOVD R1, 208(RSP)
  reverse.go:38		0x100603480		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:38		0x100603484		a9067fff		STP (ZR, ZR), 96(RSP)
  reverse.go:38		0x100603488		a9087fff		STP (ZR, ZR), 128(RSP)
  reverse.go:39		0x10060348c		f9405444		MOVD 168(R2), R4
  reverse.go:39		0x100603490		aa0103e2		MOVD R1, R2
  reverse.go:39		0x100603494		aa0003e1		MOVD R0, R1
  reverse.go:39		0x100603498		aa0303e0		MOVD R3, R0
  reverse.go:39		0x10060349c		d63f0080		CALL (R4)
  reverse.go:39		0x1006034a0		a9080be1		STP (R1, R2), 128(RSP)
  reverse.go:40		0x1006034a4		b5000981		CBNZ R1, 76(PC)
  reverse.go:44		0x1006034a8		b7f806c0		TBNZ $63, R0, 54(PC)
  reverse.go:39		0x1006034ac		f90027e0		MOVD R0, 72(RSP)
  reverse.go:49		0x1006034b0		f9406fe3		MOVD 216(RSP), R3
  reverse.go:49		0x1006034b4		d0004764		ADRP 9363456(PC), R4
  reverse.go:49		0x1006034b8		912f8084		ADD $3040, R4, R4
  reverse.go:49		0x1006034bc		eb04007f		CMP R4, R3
  reverse.go:49		0x1006034c0		540000a1		BNE 5(PC)
  reverse.go:52		0x1006034c4		aa1f03e2		MOVD ZR, R2
  reverse.go:52		0x1006034c8		f94067e1		MOVD 200(RSP), R1
  reverse.go:52		0x1006034cc		f9406be4		MOVD 208(RSP), R4
  reverse.go:49		0x1006034d0		14000008		JMP 8(PC)
  reverse.go:50		0x1006034d4		f94067e0		MOVD 200(RSP), R0
  reverse.go:50		0x1006034d8		f9406be1		MOVD 208(RSP), R1
  reverse.go:50		0x1006034dc		b24003e2		ORR $1, ZR, R2
  reverse.go:50		0x1006034e0		97ee820c		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB)
  reverse.go:53		0x1006034e4		f9406fe3		MOVD 216(RSP), R3
  reverse.go:52		0x1006034e8		aa0103e4		MOVD R1, R4
  reverse.go:52		0x1006034ec		aa0003e1		MOVD R0, R1
  reverse.go:52		0x1006034f0		f9003fe2		MOVD R2, 120(RSP)
  reverse.go:52		0x1006034f4		f9004be4		MOVD R4, 144(RSP)
  reverse.go:52		0x1006034f8		f9002fe1		MOVD R1, 88(RSP)
  reverse.go:52		0x1006034fc		90000005		ADRP 0(PC), R5
  reverse.go:52		0x100603500		912780a5		ADD $2528, R5, R5
  reverse.go:52		0x100603504		a9098be5		STP (R5, R2), 152(RSP)
  reverse.go:52		0x100603508		910203e5		ADD $128, RSP, R5
  reverse.go:52		0x10060350c		f90057e5		MOVD R5, 168(RSP)
  reverse.go:52		0x100603510		910263e5		ADD $152, RSP, R5
  reverse.go:52		0x100603514		f9005be5		MOVD R5, 176(RSP)
  reverse.go:52		0x100603518		b24003e5		ORR $1, ZR, R5
  reverse.go:52		0x10060351c		3900ffe5		MOVB R5, 63(RSP)
  reverse.go:53		0x100603520		f9405c63		MOVD 184(R3), R3
  reverse.go:53		0x100603524		f94073e0		MOVD 224(RSP), R0
  reverse.go:53		0x100603528		aa0403e2		MOVD R4, R2
  reverse.go:53		0x10060352c		d63f0060		CALL (R3)
  reverse.go:53		0x100603530		a9080fe2		STP (R2, R3), 128(RSP)
  reverse.go:54		0x100603534		b50000a2		CBNZ R2, 5(PC)
  reverse.go:53		0x100603538		f9003be1		MOVD R1, 112(RSP)
  reverse.go:53		0x10060353c		f90023e0		MOVD R0, 64(RSP)
  reverse.go:58		0x100603540		f94027e2		MOVD 72(RSP), R2
  reverse.go:58		0x100603544		14000031		JMP 49(PC)
  reverse.go:55		0x100603548		90004abb		ADRP 9781248(PC), R27
  reverse.go:55		0x10060354c		f9450360		MOVD 2560(R27), R0
  reverse.go:55		0x100603550		90004741		ADRP 9338880(PC), R1
  reverse.go:55		0x100603554		912d0021		ADD $2880, R1, R1
  reverse.go:55		0x100603558		a90603e1		STP (R1, R0), 96(RSP)
  reverse.go:55		0x10060355c		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:55		0x100603560		f9405bfa		MOVD 176(RSP), R26
  reverse.go:55		0x100603564		f9400340		MOVD (R26), R0
  reverse.go:55		0x100603568		d63f0000		CALL (R0)
  reverse.go:55		0x10060356c		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:55		0x100603570		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:55		0x100603574		f85f83fd		MOVD -8(RSP), R29
  reverse.go:55		0x100603578		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:55		0x10060357c		d65f03c0		RET
  reverse.go:45		0x100603580		b0004abb		ADRP 9785344(PC), R27
  reverse.go:45		0x100603584		9116c37b		ADD $1456, R27, R27
  reverse.go:45		0x100603588		a9400760		LDP (R27), (R0, R1)
  reverse.go:45		0x10060358c		b0000482		ADRP 593920(PC), R2
  reverse.go:45		0x100603590		9135e442		ADD $3449, R2, R2
  reverse.go:45		0x100603594		d2800283		MOVD $20, R3
  reverse.go:45		0x100603598		97eef50e		CALL github.com/MontFerret/ferret/v2/pkg/runtime.Error(SB)
  reverse.go:45		0x10060359c		90004abb		ADRP 9781248(PC), R27
  reverse.go:45		0x1006035a0		f9450364		MOVD 2560(R27), R4
  reverse.go:45		0x1006035a4		90004745		ADRP 9338880(PC), R5
  reverse.go:45		0x1006035a8		912d00a5		ADD $2880, R5, R5
  reverse.go:45		0x1006035ac		a90613e5		STP (R5, R4), 96(RSP)
  reverse.go:45		0x1006035b0		a90807e0		STP (R0, R1), 128(RSP)
  reverse.go:45		0x1006035b4		a94617e4		LDP 96(RSP), (R4, R5)
  reverse.go:45		0x1006035b8		aa0003e2		MOVD R0, R2
  reverse.go:45		0x1006035bc		aa0103e3		MOVD R1, R3
  reverse.go:45		0x1006035c0		aa0403e0		MOVD R4, R0
  reverse.go:45		0x1006035c4		aa0503e1		MOVD R5, R1
  reverse.go:45		0x1006035c8		f85f83fd		MOVD -8(RSP), R29
  reverse.go:45		0x1006035cc		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:45		0x1006035d0		d65f03c0		RET
  reverse.go:41		0x1006035d4		90004abb		ADRP 9781248(PC), R27
  reverse.go:41		0x1006035d8		f9450361		MOVD 2560(R27), R1
  reverse.go:41		0x1006035dc		90004744		ADRP 9338880(PC), R4
  reverse.go:41		0x1006035e0		912d0084		ADD $2880, R4, R4
  reverse.go:41		0x1006035e4		a90607e4		STP (R4, R1), 96(RSP)
  reverse.go:41		0x1006035e8		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:41		0x1006035ec		f94033e0		MOVD 96(RSP), R0
  reverse.go:41		0x1006035f0		f85f83fd		MOVD -8(RSP), R29
  reverse.go:41		0x1006035f4		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:41		0x1006035f8		d65f03c0		RET
  reverse.go:64		0x1006035fc		f94023e0		MOVD 64(RSP), R0
  reverse.go:64		0x100603600		f9403be1		MOVD 112(RSP), R1
  reverse.go:58		0x100603604		f9402be2		MOVD 80(RSP), R2
  reverse.go:58		0x100603608		f100005f		CMP $0, R2
  reverse.go:58		0x10060360c		5400062d		BLE 49(PC)
  reverse.go:59		0x100603610		f9406fe4		MOVD 216(RSP), R4
  reverse.go:59		0x100603614		f9401084		MOVD 32(R4), R4
  reverse.go:59		0x100603618		d1000443		SUB $1, R2, R3
  reverse.go:59		0x10060361c		f9002be3		MOVD R3, 80(RSP)
  reverse.go:59		0x100603620		f94073e0		MOVD 224(RSP), R0
  reverse.go:59		0x100603624		f9402fe1		MOVD 88(RSP), R1
  reverse.go:59		0x100603628		f9404be2		MOVD 144(RSP), R2
  reverse.go:59		0x10060362c		d63f0080		CALL (R4)
  reverse.go:60		0x100603630		b5000322		CBNZ R2, 25(PC)
  reverse.go:64		0x100603634		f94023e5		MOVD 64(RSP), R5
  reverse.go:64		0x100603638		f9400ca5		MOVD 24(R5), R5
  reverse.go:64		0x10060363c		f9404be2		MOVD 144(RSP), R2
  reverse.go:64		0x100603640		aa0003e3		MOVD R0, R3
  reverse.go:64		0x100603644		aa0103e4		MOVD R1, R4
  reverse.go:64		0x100603648		f9403be0		MOVD 112(RSP), R0
  reverse.go:64		0x10060364c		f9402fe1		MOVD 88(RSP), R1
  reverse.go:64		0x100603650		d63f00a0		CALL (R5)
  reverse.go:64		0x100603654		b4fffd40		CBZ R0, -22(PC)
  reverse.go:65		0x100603658		90004abb		ADRP 9781248(PC), R27
  reverse.go:65		0x10060365c		f9450362		MOVD 2560(R27), R2
  reverse.go:65		0x100603660		90004743		ADRP 9338880(PC), R3
  reverse.go:65		0x100603664		912d0063		ADD $2880, R3, R3
  reverse.go:65		0x100603668		a9060be3		STP (R3, R2), 96(RSP)
  reverse.go:65		0x10060366c		a90807e0		STP (R0, R1), 128(RSP)
  reverse.go:65		0x100603670		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:65		0x100603674		f9405bfa		MOVD 176(RSP), R26
  reverse.go:65		0x100603678		f9400340		MOVD (R26), R0
  reverse.go:65		0x10060367c		d63f0000		CALL (R0)
  reverse.go:65		0x100603680		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:65		0x100603684		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:65		0x100603688		f85f83fd		MOVD -8(RSP), R29
  reverse.go:65		0x10060368c		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:65		0x100603690		d65f03c0		RET
  reverse.go:61		0x100603694		90004abb		ADRP 9781248(PC), R27
  reverse.go:61		0x100603698		f9450360		MOVD 2560(R27), R0
  reverse.go:61		0x10060369c		90004741		ADRP 9338880(PC), R1
  reverse.go:61		0x1006036a0		912d0021		ADD $2880, R1, R1
  reverse.go:61		0x1006036a4		a90603e1		STP (R1, R0), 96(RSP)
  reverse.go:61		0x1006036a8		a9080fe2		STP (R2, R3), 128(RSP)
  reverse.go:61		0x1006036ac		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:61		0x1006036b0		f9405bfa		MOVD 176(RSP), R26
  reverse.go:61		0x1006036b4		f9400340		MOVD (R26), R0
  reverse.go:61		0x1006036b8		d63f0000		CALL (R0)
  reverse.go:61		0x1006036bc		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:61		0x1006036c0		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:61		0x1006036c4		f85f83fd		MOVD -8(RSP), R29
  reverse.go:61		0x1006036c8		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:61		0x1006036cc		d65f03c0		RET
  reverse.go:69		0x1006036d0		f9403fe0		MOVD 120(RSP), R0
  reverse.go:69		0x1006036d4		97ee8013		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.(*Boundary).Complete(SB)
  reverse.go:69		0x1006036d8		b5000140		CBNZ R0, 10(PC)
  reverse.go:72		0x1006036dc		f94023e0		MOVD 64(RSP), R0
  reverse.go:72		0x1006036e0		b40002e0		CBZ R0, 23(PC)
  reverse.go:72		0x1006036e4		f9400401		MOVD 8(R0), R1
  reverse.go:72		0x1006036e8		b0004ac2		ADRP 9801728(PC), R2
  reverse.go:72		0x1006036ec		91140042		ADD $1280, R2, R2
  reverse.go:72		0x1006036f0		c8dffc43		LDAR (R2), R3
  reverse.go:72		0x1006036f4		b9401004		MOVWU 16(R0), R4
  reverse.go:72		0x1006036f8		f9400065		MOVD (R3), R5
  reverse.go:72		0x1006036fc		1400001c		JMP 28(PC)
  reverse.go:70		0x100603700		90004abb		ADRP 9781248(PC), R27
  reverse.go:70		0x100603704		f9450362		MOVD 2560(R27), R2
  reverse.go:70		0x100603708		90004743		ADRP 9338880(PC), R3
  reverse.go:70		0x10060370c		912d0063		ADD $2880, R3, R3
  reverse.go:70		0x100603710		a9060be3		STP (R3, R2), 96(RSP)
  reverse.go:70		0x100603714		a90807e0		STP (R0, R1), 128(RSP)
  reverse.go:70		0x100603718		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:70		0x10060371c		f9405bfa		MOVD 176(RSP), R26
  reverse.go:70		0x100603720		f9400340		MOVD (R26), R0
  reverse.go:70		0x100603724		d63f0000		CALL (R0)
  reverse.go:70		0x100603728		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:70		0x10060372c		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:70		0x100603730		f85f83fd		MOVD -8(RSP), R29
  reverse.go:70		0x100603734		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:70		0x100603738		d65f03c0		RET
  reverse.go:72		0x10060373c		f9403be1		MOVD 112(RSP), R1
  reverse.go:72		0x100603740		a90607e0		STP (R0, R1), 96(RSP)
  reverse.go:72		0x100603744		a9087fff		STP (ZR, ZR), 128(RSP)
  reverse.go:72		0x100603748		3900ffff		MOVB ZR, 63(RSP)
  reverse.go:72		0x10060374c		f9405bfa		MOVD 176(RSP), R26
  reverse.go:72		0x100603750		f9400340		MOVD (R26), R0
  reverse.go:72		0x100603754		d63f0000		CALL (R0)
  reverse.go:72		0x100603758		a94607e0		LDP 96(RSP), (R0, R1)
  reverse.go:72		0x10060375c		a9480fe2		LDP 128(RSP), (R2, R3)
  reverse.go:72		0x100603760		f85f83fd		MOVD -8(RSP), R29
  reverse.go:72		0x100603764		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:72		0x100603768		d65f03c0		RET
  reverse.go:72		0x10060376c		8a050086		AND R5, R4, R6
  reverse.go:72		0x100603770		d37cecc6		LSL $4, R6, R6
  reverse.go:72		0x100603774		910020c6		ADD $8, R6, R6
  reverse.go:72		0x100603778		f8666867		MOVD (R3)(R6), R7
  reverse.go:72		0x10060377c		8b060066		ADD R6, R3, R6
  reverse.go:72		0x100603780		eb0100ff		CMP R1, R7
  reverse.go:72		0x100603784		540000c0		BEQ 6(PC)
  reverse.go:72		0x100603788		91000484		ADD $1, R4, R4
  reverse.go:72		0x10060378c		b5ffff07		CBNZ R7, -8(PC)
  reverse.go:72		0x100603790		aa0203e0		MOVD R2, R0
  reverse.go:72		0x100603794		97e84e27		CALL runtime.typeAssert(SB)
  reverse.go:72		0x100603798		17ffffe9		JMP -23(PC)
  reverse.go:72		0x10060379c		f94004c0		MOVD 8(R6), R0
  reverse.go:72		0x1006037a0		17ffffe7		JMP -25(PC)
  reverse.go:72		0x1006037a4		97e90987		CALL runtime.deferreturn(SB)
  reverse.go:72		0x1006037a8		f94033e0		MOVD 96(RSP), R0
  reverse.go:72		0x1006037ac		f94037e1		MOVD 104(RSP), R1
  reverse.go:72		0x1006037b0		f94043e2		MOVD 128(RSP), R2
  reverse.go:72		0x1006037b4		f94047e3		MOVD 136(RSP), R3
  reverse.go:72		0x1006037b8		f85f83fd		MOVD -8(RSP), R29
  reverse.go:72		0x1006037bc		f84c07fe		MOVD.P 192(RSP), R30
  reverse.go:72		0x1006037c0		d65f03c0		RET
  reverse.go:38		0x1006037c4		a90087e0		STP (R0, R1), 8(RSP)
  reverse.go:38		0x1006037c8		a9018fe2		STP (R2, R3), 24(RSP)
  reverse.go:38		0x1006037cc		aa1e03e3		MOVD R30, R3
  reverse.go:38		0x1006037d0		97ea0d70		CALL runtime.morestack_noctxt.abi0(SB)
  reverse.go:38		0x1006037d4		a94087e0		LDP 8(RSP), (R0, R1)
  reverse.go:38		0x1006037d8		a9418fe2		LDP 24(RSP), (R2, R3)
  reverse.go:38		0x1006037dc		17ffff1d		JMP github.com/MontFerret/ferret/v2/pkg/stdlib/collections.reverseList(SB)
