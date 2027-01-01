TEXT github.com/MontFerret/ferret/v2/pkg/internal/lifetime.lookup(SB) $scratch/w/NH/pkg/internal/lifetime/boundary.go
  boundary.go:144	0x1003b60f0		f9400b90		MOVD 16(R28), R16
  boundary.go:144	0x1003b60f4		eb3063ff		CMP R16, RSP
  boundary.go:144	0x1003b60f8		540005a9		BLS 45(PC)
  boundary.go:144	0x1003b60fc		f81d0ffe		MOVD.W R30, -48(RSP)
  boundary.go:144	0x1003b6100		f81f83fd		MOVD R29, -8(RSP)
  boundary.go:144	0x1003b6104		d10023fd		SUB $8, RSP, R29
  boundary.go:144	0x1003b6108		f9001fe0		MOVD R0, 56(RSP)
  boundary.go:144	0x1003b610c		f90023e1		MOVD R1, 64(RSP)
  boundary.go:150	0x1003b6110		b5000080		CBNZ R0, 4(PC)
  boundary.go:145	0x1003b6114		aa1f03e0		MOVD ZR, R0
  boundary.go:145	0x1003b6118		aa1f03e1		MOVD ZR, R1
  boundary.go:145	0x1003b611c		14000008		JMP 8(PC)
  boundary.go:154	0x1003b6120		f9401803		MOVD 48(R0), R3
  boundary.go:154	0x1003b6124		aa0103e0		MOVD R1, R0
  boundary.go:154	0x1003b6128		90005421		ADRP 11026432(PC), R1
  boundary.go:154	0x1003b612c		9124a021		ADD $2344, R1, R1
  boundary.go:154	0x1003b6130		f0005fc2		ADRP 12562432(PC), R2
  boundary.go:154	0x1003b6134		91178042		ADD $1504, R2, R2
  boundary.go:154	0x1003b6138		d63f0060		CALL (R3)
  boundary.go:158	0x1003b613c		b40002e0		CBZ R0, 23(PC)
  boundary.go:158	0x1003b6140		b9401002		MOVWU 16(R0), R2
  boundary.go:158	0x1003b6144		d2953c83		MOVD $43492, R3
  boundary.go:158	0x1003b6148		f2a2f883		MOVK $(6084<<16), R3
  boundary.go:158	0x1003b614c		6b03005f		CMPW R3, R2
  boundary.go:158	0x1003b6150		540000e1		BNE 7(PC)
  boundary.go:159	0x1003b6154		f0004ea2		ADRP 10317824(PC), R2
  boundary.go:159	0x1003b6158		911d8042		ADD $1888, R2, R2
  boundary.go:159	0x1003b615c		eb02001f		CMP R2, R0
  boundary.go:159	0x1003b6160		540001c1		BNE 14(PC)
  boundary.go:160	0x1003b6164		f9400c20		MOVD 24(R1), R0
  boundary.go:145	0x1003b6168		1400000e		JMP 14(PC)
  boundary.go:158	0x1003b616c		d2874083		MOVD $14852, R3
  boundary.go:158	0x1003b6170		f2a17b63		MOVK $(3035<<16), R3
  boundary.go:158	0x1003b6174		2b03005f		CMNW R3, R2
  boundary.go:158	0x1003b6178		54000101		BNE 8(PC)
  boundary.go:161	0x1003b617c		f0004ea2		ADRP 10317824(PC), R2
  boundary.go:161	0x1003b6180		91238042		ADD $2272, R2, R2
  boundary.go:161	0x1003b6184		eb02001f		CMP R2, R0
  boundary.go:161	0x1003b6188		54000081		BNE 4(PC)
  boundary.go:145	0x1003b618c		aa0103e0		MOVD R1, R0
  boundary.go:145	0x1003b6190		aa1f03e1		MOVD ZR, R1
  boundary.go:145	0x1003b6194		14000003		JMP 3(PC)
  boundary.go:145	0x1003b6198		aa1f03e0		MOVD ZR, R0
  boundary.go:145	0x1003b619c		aa1f03e1		MOVD ZR, R1
  boundary.go:145	0x1003b61a0		f85f83fd		MOVD -8(RSP), R29
  boundary.go:145	0x1003b61a4		f84307fe		MOVD.P 48(RSP), R30
  boundary.go:145	0x1003b61a8		d65f03c0		RET
  boundary.go:144	0x1003b61ac		a90087e0		STP (R0, R1), 8(RSP)
  boundary.go:144	0x1003b61b0		aa1e03e3		MOVD R30, R3
  boundary.go:144	0x1003b61b4		97f342f7		CALL runtime.morestack_noctxt.abi0(SB)
  boundary.go:144	0x1003b61b8		a94087e0		LDP 8(RSP), (R0, R1)
  boundary.go:144	0x1003b61bc		17ffffcd		JMP github.com/MontFerret/ferret/v2/pkg/internal/lifetime.lookup(SB)

TEXT github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB) $scratch/w/NH/pkg/internal/lifetime/boundary.go
  boundary.go:167	0x1003b61c0		f9400b90		MOVD 16(R28), R16
  boundary.go:167	0x1003b61c4		eb3063ff		CMP R16, RSP
  boundary.go:167	0x1003b61c8		54000ac9		BLS 86(PC)
  boundary.go:167	0x1003b61cc		f81b0ffe		MOVD.W R30, -80(RSP)
  boundary.go:167	0x1003b61d0		f81f83fd		MOVD R29, -8(RSP)
  boundary.go:167	0x1003b61d4		d10023fd		SUB $8, RSP, R29
  boundary.go:150	0x1003b61d8		3901a3e2		MOVB R2, 104(RSP)
  boundary.go:150	0x1003b61dc		f9002fe0		MOVD R0, 88(RSP)
  boundary.go:150	0x1003b61e0		f90033e1		MOVD R1, 96(RSP)
  boundary.go:150	0x1003b61e4		b5000080		CBNZ R0, 4(PC)
  boundary.go:168	0x1003b61e8		aa1f03e3		MOVD ZR, R3
  boundary.go:168	0x1003b61ec		aa1f03e4		MOVD ZR, R4
  boundary.go:168	0x1003b61f0		1400000d		JMP 13(PC)
  boundary.go:154	0x1003b61f4		f9401803		MOVD 48(R0), R3
  boundary.go:154	0x1003b61f8		aa0103e0		MOVD R1, R0
  boundary.go:154	0x1003b61fc		90005421		ADRP 11026432(PC), R1
  boundary.go:154	0x1003b6200		9124a021		ADD $2344, R1, R1
  boundary.go:154	0x1003b6204		f0005fc2		ADRP 12562432(PC), R2
  boundary.go:154	0x1003b6208		91178042		ADD $1504, R2, R2
  boundary.go:154	0x1003b620c		d63f0060		CALL (R3)
  boundary.go:169	0x1003b6210		3941a3e2		MOVBU 104(RSP), R2
  boundary.go:168	0x1003b6214		aa0003e3		MOVD R0, R3
  boundary.go:168	0x1003b6218		aa0103e4		MOVD R1, R4
  boundary.go:172	0x1003b621c		f9402fe0		MOVD 88(RSP), R0
  boundary.go:172	0x1003b6220		f94033e1		MOVD 96(RSP), R1
  boundary.go:158	0x1003b6224		b40002e3		CBZ R3, 23(PC)
  boundary.go:158	0x1003b6228		b9401065		MOVWU 16(R3), R5
  boundary.go:158	0x1003b622c		d2953c86		MOVD $43492, R6
  boundary.go:158	0x1003b6230		f2a2f886		MOVK $(6084<<16), R6
  boundary.go:158	0x1003b6234		6b0600bf		CMPW R6, R5
  boundary.go:158	0x1003b6238		540000e1		BNE 7(PC)
  boundary.go:159	0x1003b623c		f0004ea5		ADRP 10317824(PC), R5
  boundary.go:159	0x1003b6240		911d80a5		ADD $1888, R5, R5
  boundary.go:159	0x1003b6244		eb05007f		CMP R5, R3
  boundary.go:159	0x1003b6248		540001c1		BNE 14(PC)
  boundary.go:160	0x1003b624c		f9400c83		MOVD 24(R4), R3
  boundary.go:168	0x1003b6250		1400000e		JMP 14(PC)
  boundary.go:158	0x1003b6254		d2874086		MOVD $14852, R6
  boundary.go:158	0x1003b6258		f2a17b66		MOVK $(3035<<16), R6
  boundary.go:158	0x1003b625c		2b0600bf		CMNW R6, R5
  boundary.go:158	0x1003b6260		54000101		BNE 8(PC)
  boundary.go:161	0x1003b6264		f0004ea5		ADRP 10317824(PC), R5
  boundary.go:161	0x1003b6268		912380a5		ADD $2272, R5, R5
  boundary.go:161	0x1003b626c		eb05007f		CMP R5, R3
  boundary.go:161	0x1003b6270		54000081		BNE 4(PC)
  boundary.go:168	0x1003b6274		aa0403e3		MOVD R4, R3
  boundary.go:168	0x1003b6278		aa1f03e4		MOVD ZR, R4
  boundary.go:168	0x1003b627c		14000003		JMP 3(PC)
  boundary.go:168	0x1003b6280		aa1f03e3		MOVD ZR, R3
  boundary.go:168	0x1003b6284		aa1f03e4		MOVD ZR, R4
  boundary.go:168	0x1003b6288		b4000443		CBZ R3, 34(PC)
  boundary.go:168	0x1003b628c		f9001fe4		MOVD R4, 56(RSP)
  boundary.go:168	0x1003b6290		f90023e3		MOVD R3, 64(RSP)
  boundary.go:169	0x1003b6294		b27c07e0		ORR $48, ZR, R0
  boundary.go:169	0x1003b6298		b0005761		ADRP 11456512(PC), R1
  boundary.go:169	0x1003b629c		910dc021		ADD $880, R1, R1
  boundary.go:169	0x1003b62a0		b24003e2		ORR $1, ZR, R2
  boundary.go:169	0x1003b62a4		97f19687		CALL runtime.mallocgcSmallScanNoHeaderSC5(SB)
  boundary.go:169	0x1003b62a8		f9402fe3		MOVD 88(RSP), R3
  boundary.go:169	0x1003b62ac		f9000003		MOVD R3, (R0)
  boundary.go:169	0x1003b62b0		f0005fdb		ADRP 12562432(PC), R27
  boundary.go:169	0x1003b62b4		b94b6363		MOVWU 2912(R27), R3
  boundary.go:169	0x1003b62b8		350000a3		CBNZW R3, 5(PC)
  boundary.go:169	0x1003b62bc		f94033e3		MOVD 96(RSP), R3
  boundary.go:169	0x1003b62c0		f9401fe4		MOVD 56(RSP), R4
  boundary.go:169	0x1003b62c4		f94023e5		MOVD 64(RSP), R5
  boundary.go:169	0x1003b62c8		14000007		JMP 7(PC)
  boundary.go:169	0x1003b62cc		97f34a45		CALL runtime.gcWriteBarrier3(SB)
  boundary.go:169	0x1003b62d0		f94033e3		MOVD 96(RSP), R3
  boundary.go:169	0x1003b62d4		f9401fe4		MOVD 56(RSP), R4
  boundary.go:169	0x1003b62d8		a9001323		STP (R3, R4), (R25)
  boundary.go:169	0x1003b62dc		f94023e5		MOVD 64(RSP), R5
  boundary.go:169	0x1003b62e0		f9000b25		MOVD R5, 16(R25)
  boundary.go:169	0x1003b62e4		a9009003		STP (R3, R4), 8(R0)
  boundary.go:169	0x1003b62e8		f9000c05		MOVD R5, 24(R0)
  boundary.go:169	0x1003b62ec		3941a3e3		MOVBU 104(RSP), R3
  boundary.go:169	0x1003b62f0		3900b003		MOVB R3, 44(R0)
  boundary.go:170	0x1003b62f4		aa0003e1		MOVD R0, R1
  boundary.go:170	0x1003b62f8		aa0103e2		MOVD R1, R2
  boundary.go:170	0x1003b62fc		b0005960		ADRP 11718656(PC), R0
  boundary.go:170	0x1003b6300		913e0000		ADD $3968, R0, R0
  boundary.go:170	0x1003b6304		f85f83fd		MOVD -8(RSP), R29
  boundary.go:170	0x1003b6308		f84507fe		MOVD.P 80(RSP), R30
  boundary.go:170	0x1003b630c		d65f03c0		RET
  boundary.go:172	0x1003b6310		aa1f03e2		MOVD ZR, R2
  boundary.go:172	0x1003b6314		f85f83fd		MOVD -8(RSP), R29
  boundary.go:172	0x1003b6318		f84507fe		MOVD.P 80(RSP), R30
  boundary.go:172	0x1003b631c		d65f03c0		RET
  boundary.go:167	0x1003b6320		a90087e0		STP (R0, R1), 8(RSP)
  boundary.go:167	0x1003b6324		390063e2		MOVB R2, 24(RSP)
  boundary.go:167	0x1003b6328		aa1e03e3		MOVD R30, R3
  boundary.go:167	0x1003b632c		97f34299		CALL runtime.morestack_noctxt.abi0(SB)
  boundary.go:167	0x1003b6330		a94087e0		LDP 8(RSP), (R0, R1)
  boundary.go:167	0x1003b6334		394063e2		MOVBU 24(RSP), R2
  boundary.go:167	0x1003b6338		17ffffa2		JMP github.com/MontFerret/ferret/v2/pkg/internal/lifetime.Open(SB)
  boundary.go:167	0x1003b633c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/runtime.ForEach(SB) $scratch/w/NH/pkg/runtime/iterator.go
  iterator.go:26	0x1003c8420		f9400b90		MOVD 16(R28), R16
  iterator.go:26	0x1003c8424		eb3063ff		CMP R16, RSP
  iterator.go:26	0x1003c8428		54000729		BLS 57(PC)
  iterator.go:26	0x1003c842c		f8190ffe		MOVD.W R30, -112(RSP)
  iterator.go:26	0x1003c8430		f81f83fd		MOVD R29, -8(RSP)
  iterator.go:26	0x1003c8434		d10023fd		SUB $8, RSP, R29
  iterator.go:26	0x1003c8438		f90047e2		MOVD R2, 136(RSP)
  iterator.go:26	0x1003c843c		f9004be3		MOVD R3, 144(RSP)
  iterator.go:26	0x1003c8440		f90033ff		MOVD ZR, 96(RSP)
  iterator.go:37	0x1003c8444		f9004fe4		MOVD R4, 152(RSP)
  iterator.go:37	0x1003c8448		f90043e1		MOVD R1, 128(RSP)
  iterator.go:37	0x1003c844c		f9003fe0		MOVD R0, 120(RSP)
  iterator.go:26	0x1003c8450		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:26	0x1003c8454		a903ffff		STP (ZR, ZR), 56(RSP)
  iterator.go:35	0x1003c8458		b0000064		ADRP 53248(PC), R4
  iterator.go:35	0x1003c845c		91364084		ADD $3472, R4, R4
  iterator.go:35	0x1003c8460		a904ffe4		STP (R4, ZR), 72(RSP)
  iterator.go:35	0x1003c8464		9100e3e4		ADD $56, RSP, R4
  iterator.go:35	0x1003c8468		f9002fe4		MOVD R4, 88(RSP)
  iterator.go:35	0x1003c846c		910123e4		ADD $72, RSP, R4
  iterator.go:35	0x1003c8470		f90033e4		MOVD R4, 96(RSP)
  iterator.go:35	0x1003c8474		b24003e4		ORR $1, ZR, R4
  iterator.go:35	0x1003c8478		3900dfe4		MOVB R4, 55(RSP)
  iterator.go:36	0x1003c847c		f9400c44		MOVD 24(R2), R4
  iterator.go:36	0x1003c8480		aa0103e2		MOVD R1, R2
  iterator.go:36	0x1003c8484		aa0003e1		MOVD R0, R1
  iterator.go:36	0x1003c8488		aa0303e0		MOVD R3, R0
  iterator.go:36	0x1003c848c		d63f0080		CALL (R4)
  iterator.go:36	0x1003c8490		a9038fe2		STP (R2, R3), 56(RSP)
  iterator.go:37	0x1003c8494		b4000122		CBZ R2, 9(PC)
  iterator.go:38	0x1003c8498		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:38	0x1003c849c		f94033fa		MOVD 96(RSP), R26
  iterator.go:38	0x1003c84a0		f9400340		MOVD (R26), R0
  iterator.go:38	0x1003c84a4		d63f0000		CALL (R0)
  iterator.go:38	0x1003c84a8		a94387e0		LDP 56(RSP), (R0, R1)
  iterator.go:38	0x1003c84ac		f85f83fd		MOVD -8(RSP), R29
  iterator.go:38	0x1003c84b0		f84707fe		MOVD.P 112(RSP), R30
  iterator.go:38	0x1003c84b4		d65f03c0		RET
  iterator.go:40	0x1003c84b8		aa0003e2		MOVD R0, R2
  iterator.go:40	0x1003c84bc		aa0103e3		MOVD R1, R3
  iterator.go:40	0x1003c84c0		f9404fe4		MOVD 152(RSP), R4
  iterator.go:40	0x1003c84c4		f9403fe0		MOVD 120(RSP), R0
  iterator.go:40	0x1003c84c8		f94043e1		MOVD 128(RSP), R1
  iterator.go:40	0x1003c84cc		94000019		CALL github.com/MontFerret/ferret/v2/pkg/runtime.ForEachIter(SB)
  iterator.go:40	0x1003c84d0		a90387e0		STP (R0, R1), 56(RSP)
  iterator.go:40	0x1003c84d4		3900dfff		MOVB ZR, 55(RSP)
  iterator.go:40	0x1003c84d8		f94033fa		MOVD 96(RSP), R26
  iterator.go:40	0x1003c84dc		f9400345		MOVD (R26), R5
  iterator.go:40	0x1003c84e0		d63f00a0		CALL (R5)
  iterator.go:40	0x1003c84e4		a94387e0		LDP 56(RSP), (R0, R1)
  iterator.go:40	0x1003c84e8		f85f83fd		MOVD -8(RSP), R29
  iterator.go:40	0x1003c84ec		f84707fe		MOVD.P 112(RSP), R30
  iterator.go:40	0x1003c84f0		d65f03c0		RET
  iterator.go:40	0x1003c84f4		97f1f633		CALL runtime.deferreturn(SB)
  iterator.go:40	0x1003c84f8		f9401fe0		MOVD 56(RSP), R0
  iterator.go:40	0x1003c84fc		f94023e1		MOVD 64(RSP), R1
  iterator.go:40	0x1003c8500		f85f83fd		MOVD -8(RSP), R29
  iterator.go:40	0x1003c8504		f84707fe		MOVD.P 112(RSP), R30
  iterator.go:40	0x1003c8508		d65f03c0		RET
  iterator.go:26	0x1003c850c		a90087e0		STP (R0, R1), 8(RSP)
  iterator.go:26	0x1003c8510		a9018fe2		STP (R2, R3), 24(RSP)
  iterator.go:26	0x1003c8514		f90017e4		MOVD R4, 40(RSP)
  iterator.go:26	0x1003c8518		aa1e03e3		MOVD R30, R3
  iterator.go:26	0x1003c851c		97f2fa1d		CALL runtime.morestack_noctxt.abi0(SB)
  iterator.go:26	0x1003c8520		a94087e0		LDP 8(RSP), (R0, R1)
  iterator.go:26	0x1003c8524		a9418fe2		LDP 24(RSP), (R2, R3)
  iterator.go:26	0x1003c8528		f94017e4		MOVD 40(RSP), R4
  iterator.go:26	0x1003c852c		17ffffbd		JMP github.com/MontFerret/ferret/v2/pkg/runtime.ForEach(SB)

TEXT github.com/MontFerret/ferret/v2/pkg/vm.(*execState).iterate(SB) $scratch/w/NH/pkg/vm/guard.go
  guard.go:66		0x1005d5a50		f9400b90		MOVD 16(R28), R16
  guard.go:66		0x1005d5a54		d10483f1		SUB $288, RSP, R17
  guard.go:66		0x1005d5a58		eb10023f		CMP R16, R17
  guard.go:66		0x1005d5a5c		54002ea9		BLS 373(PC)
  guard.go:66		0x1005d5a60		d10683f4		SUB $416, RSP, R20
  guard.go:66		0x1005d5a64		a93ffa9d		STP (R29, R30), -8(R20)
  guard.go:66		0x1005d5a68		9100029f		MOVD R20, RSP
  guard.go:66		0x1005d5a6c		d10023fd		SUB $8, RSP, R29
  guard.go:68		0x1005d5a70		f900d7e0		MOVD R0, 424(RSP)
  guard.go:68		0x1005d5a74		f900ebe5		MOVD R5, 464(RSP)
  guard.go:68		0x1005d5a78		f900efe6		MOVD R6, 472(RSP)
  guard.go:68		0x1005d5a7c		f900e7e4		MOVD R4, 456(RSP)
  guard.go:68		0x1005d5a80		f900dfe2		MOVD R2, 440(RSP)
  guard.go:68		0x1005d5a84		f900dbe1		MOVD R1, 432(RSP)
  guard.go:68		0x1005d5a88		f900e3e3		MOVD R3, 448(RSP)
  guard.go:67		0x1005d5a8c		f9401401		MOVD 40(R0), R1
  guard.go:67		0x1005d5a90		90004000		ADRP 8388608(PC), R0
  guard.go:67		0x1005d5a94		913a8000		ADD $3744, R0, R0
  guard.go:67		0x1005d5a98		aa0503e2		MOVD R5, R2
  guard.go:67		0x1005d5a9c		97e8ca3d		CALL runtime.mapaccess2_fast64(SB)
  guard.go:68		0x1005d5aa0		36001da1		TBZ $0, R1, 237(PC)
  guard.go:71		0x1005d5aa4		f940e3e1		MOVD 448(RSP), R1
  guard.go:71		0x1005d5aa8		b4000ba1		CBZ R1, 93(PC)
  guard.go:71		0x1005d5aac		b9401023		MOVWU 16(R1), R3
  guard.go:71		0x1005d5ab0		d28c0ae4		MOVD $24663, R4
  guard.go:71		0x1005d5ab4		f2a2d864		MOVK $(5827<<16), R4
  guard.go:71		0x1005d5ab8		6b04007f		CMPW R4, R3
  guard.go:71		0x1005d5abc		540000c1		BNE 6(PC)
  guard.go:72		0x1005d5ac0		d0004843		ADRP 9478144(PC), R3
  guard.go:72		0x1005d5ac4		9114c063		ADD $1328, R3, R3
  guard.go:72		0x1005d5ac8		eb03003f		CMP R3, R1
  guard.go:72		0x1005d5acc		54000260		BEQ 19(PC)
  guard.go:72		0x1005d5ad0		14000053		JMP 83(PC)
  guard.go:71		0x1005d5ad4		d28bd8e4		MOVD $24263, R4
  guard.go:71		0x1005d5ad8		f2a6d804		MOVK $(14016<<16), R4
  guard.go:71		0x1005d5adc		6b04007f		CMPW R4, R3
  guard.go:71		0x1005d5ae0		540000c1		BNE 6(PC)
  guard.go:72		0x1005d5ae4		d0004843		ADRP 9478144(PC), R3
  guard.go:72		0x1005d5ae8		91154063		ADD $1360, R3, R3
  guard.go:72		0x1005d5aec		eb03003f		CMP R3, R1
  guard.go:72		0x1005d5af0		54000140		BEQ 10(PC)
  guard.go:72		0x1005d5af4		1400004a		JMP 74(PC)
  guard.go:71		0x1005d5af8		d28b2f04		MOVD $22904, R4
  guard.go:71		0x1005d5afc		f2a8cd24		MOVK $(18025<<16), R4
  guard.go:71		0x1005d5b00		2b04007f		CMNW R4, R3
  guard.go:71		0x1005d5b04		540008c1		BNE 70(PC)
  guard.go:72		0x1005d5b08		d0004843		ADRP 9478144(PC), R3
  guard.go:72		0x1005d5b0c		91144063		ADD $1296, R3, R3
  guard.go:72		0x1005d5b10		eb03003f		CMP R3, R1
  guard.go:72		0x1005d5b14		54000841		BNE 66(PC)
  guard.go:73		0x1005d5b18		f9400c23		MOVD 24(R1), R3
  guard.go:73		0x1005d5b1c		f940e7e0		MOVD 456(RSP), R0
  guard.go:73		0x1005d5b20		f940dbe1		MOVD 432(RSP), R1
  guard.go:73		0x1005d5b24		f940dfe2		MOVD 440(RSP), R2
  guard.go:73		0x1005d5b28		d63f0060		CALL (R3)
  guard.go:74		0x1005d5b2c		b50006e2		CBNZ R2, 55(PC)
  guard.go:73		0x1005d5b30		f9007fe3		MOVD R3, 248(RSP)
  guard.go:73		0x1005d5b34		f90037e2		MOVD R2, 104(RSP)
  guard.go:75		0x1005d5b38		d503201f		NOOP
  iterator.go:39	0x1005d5b3c		9102c3e3		ADD $176, RSP, R3
  iterator.go:39	0x1005d5b40		a9007c7f		STP (ZR, ZR), (R3)
  iterator.go:39	0x1005d5b44		a9017c7f		STP (ZR, ZR), 16(R3)
  iterator.go:39	0x1005d5b48		a9027c7f		STP (ZR, ZR), 32(R3)
  iterator.go:62	0x1005d5b4c		a90b07e0		STP (R0, R1), 176(RSP)
  iterator.go:63	0x1005d5b50		d0004bdb		ADRP 9936896(PC), R27
  iterator.go:63	0x1005d5b54		f9450363		MOVD 2560(R27), R3
  iterator.go:63	0x1005d5b58		b0004864		ADRP 9490432(PC), R4
  iterator.go:63	0x1005d5b5c		912b8084		ADD $2784, R4, R4
  iterator.go:63	0x1005d5b60		a90c0fe4		STP (R4, R3), 192(RSP)
  iterator.go:64	0x1005d5b64		a90d0fe4		STP (R4, R3), 208(RSP)
  iterator.go:38	0x1005d5b68		b27c07e0		ORR $48, ZR, R0
  iterator.go:38	0x1005d5b6c		b0004381		ADRP 8851456(PC), R1
  iterator.go:38	0x1005d5b70		912d4021		ADD $2896, R1, R1
  iterator.go:38	0x1005d5b74		b24003e2		ORR $1, ZR, R2
  iterator.go:38	0x1005d5b78		97e91852		CALL runtime.mallocgcSmallScanNoHeaderSC5(SB)
  iterator.go:39	0x1005d5b7c		90004efb		ADRP 10338304(PC), R27
  iterator.go:39	0x1005d5b80		b94b6363		MOVWU 2912(R27), R3
  iterator.go:39	0x1005d5b84		34000103		CBZW R3, 8(PC)
  iterator.go:38	0x1005d5b88		f90073e0		MOVD R0, 224(RSP)
  iterator.go:39	0x1005d5b8c		aa0003e1		MOVD R0, R1
  iterator.go:39	0x1005d5b90		9102c3e2		ADD $176, RSP, R2
  iterator.go:39	0x1005d5b94		90004560		ADRP 9093120(PC), R0
  iterator.go:39	0x1005d5b98		91372000		ADD $3528, R0, R0
  iterator.go:39	0x1005d5b9c		97e922f5		CALL runtime.wbMove(SB)
  iterator.go:39	0x1005d5ba0		f94073e0		MOVD 224(RSP), R0
  iterator.go:39	0x1005d5ba4		ad4587e0		FLDPQ 176(RSP), (F0, F1)
  iterator.go:39	0x1005d5ba8		3dc037e2		FMOVQ 208(RSP), F2
  iterator.go:39	0x1005d5bac		ad000400		FSTPQ (F0, F1), (R0)
  iterator.go:39	0x1005d5bb0		3d800802		FMOVQ F2, 32(R0)
  guard.go:75		0x1005d5bb4		d503201f		NOOP
  state.go:555		0x1005d5bb8		d503201f		NOOP
  state.go:549		0x1005d5bbc		f940efe1		MOVD 472(RSP), R1
  state.go:549		0x1005d5bc0		b7f80201		TBNZ $63, R1, 16(PC)
  state.go:550		0x1005d5bc4		f940d7e2		MOVD 424(RSP), R2
  state.go:550		0x1005d5bc8		a94d0c42		LDP 208(R2), (R2, R3)
  state.go:550		0x1005d5bcc		eb03003f		CMP R3, R1
  state.go:550		0x1005d5bd0		540022c2		BCS 278(PC)
  state.go:550		0x1005d5bd4		8b011042		ADD R1<<4, R2, R2
  state.go:550		0x1005d5bd8		b0004863		ADRP 9490432(PC), R3
  state.go:550		0x1005d5bdc		913fc063		ADD $4080, R3, R3
  state.go:550		0x1005d5be0		f9000043		MOVD R3, (R2)
  state.go:550		0x1005d5be4		90004efb		ADRP 10338304(PC), R27
  state.go:550		0x1005d5be8		b94b6363		MOVWU 2912(R27), R3
  state.go:550		0x1005d5bec		34000083		CBZW R3, 4(PC)
  state.go:550		0x1005d5bf0		f9400443		MOVD 8(R2), R3
  state.go:550		0x1005d5bf4		97eacbf7		CALL runtime.gcWriteBarrier2(SB)
  state.go:550		0x1005d5bf8		a9000f20		STP (R0, R3), (R25)
  state.go:550		0x1005d5bfc		f9000440		MOVD R0, 8(R2)
  guard.go:77		0x1005d5c00		f94037e2		MOVD 104(RSP), R2
  guard.go:77		0x1005d5c04		f9407fe3		MOVD 248(RSP), R3
  guard.go:77		0x1005d5c08		aa0203e0		MOVD R2, R0
  guard.go:77		0x1005d5c0c		aa0303e1		MOVD R3, R1
  guard.go:77		0x1005d5c10		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:77		0x1005d5c14		910683ff		ADD $416, RSP, RSP
  guard.go:77		0x1005d5c18		d65f03c0		RET
  guard.go:67		0x1005d5c1c		f9400001		MOVD (R0), R1
  guard.go:67		0x1005d5c20		f90033e1		MOVD R1, 96(RSP)
  guard.go:79		0x1005d5c24		90004480		ADRP 8978432(PC), R0
  guard.go:79		0x1005d5c28		91280000		ADD $2560, R0, R0
  guard.go:79		0x1005d5c2c		97e91345		CALL runtime.newobject(SB)
  guard.go:79		0x1005d5c30		f90077e0		MOVD R0, 232(RSP)
  stack.go:33		0x1005d5c34		f940d7e1		MOVD 424(RSP), R1
  stack.go:33		0x1005d5c38		f9404822		MOVD 144(R1), R2
  guard.go:90		0x1005d5c3c		f940ebe3		MOVD 464(RSP), R3
  guard.go:90		0x1005d5c40		a9158fe2		STP (R2, R3), 344(RSP)
  guard.go:90		0x1005d5c44		f94033e2		MOVD 96(RSP), R2
  guard.go:90		0x1005d5c48		f940efe3		MOVD 472(RSP), R3
  guard.go:90		0x1005d5c4c		a9168fe2		STP (R2, R3), 360(RSP)
  guard.go:90		0x1005d5c50		f900bfe0		MOVD R0, 376(RSP)
  guard.go:90		0x1005d5c54		f9400822		MOVD 16(R1), R2
  guard.go:90		0x1005d5c58		a9401424		LDP (R1), (R4, R5)
  guard.go:90		0x1005d5c5c		910004a5		ADD $1, R5, R5
  guard.go:90		0x1005d5c60		eb05005f		CMP R5, R2
  guard.go:90		0x1005d5c64		540002a2		BCS 21(PC)
  guard.go:90		0x1005d5c68		aa0403e0		MOVD R4, R0
  guard.go:90		0x1005d5c6c		aa0503e1		MOVD R5, R1
  guard.go:90		0x1005d5c70		b24003e3		ORR $1, ZR, R3
  guard.go:90		0x1005d5c74		90004624		ADRP 9191424(PC), R4
  guard.go:90		0x1005d5c78		912a8084		ADD $2720, R4, R4
  guard.go:90		0x1005d5c7c		97eab829		CALL runtime.growslice(SB)
  guard.go:90		0x1005d5c80		f940d7e5		MOVD 424(RSP), R5
  guard.go:90		0x1005d5c84		f90008a2		MOVD R2, 16(R5)
  guard.go:90		0x1005d5c88		90004efb		ADRP 10338304(PC), R27
  guard.go:90		0x1005d5c8c		b94b6366		MOVWU 2912(R27), R6
  guard.go:90		0x1005d5c90		34000086		CBZW R6, 4(PC)
  guard.go:90		0x1005d5c94		f94000a3		MOVD (R5), R3
  guard.go:90		0x1005d5c98		97eacbce		CALL runtime.gcWriteBarrier2(SB)
  guard.go:90		0x1005d5c9c		a9000f20		STP (R0, R3), (R25)
  guard.go:90		0x1005d5ca0		f90000a0		MOVD R0, (R5)
  state.go:549		0x1005d5ca4		f940efe3		MOVD 472(RSP), R3
  guard.go:91		0x1005d5ca8		aa0103e5		MOVD R1, R5
  guard.go:91		0x1005d5cac		aa0003e4		MOVD R0, R4
  guard.go:96		0x1005d5cb0		f94077e0		MOVD 232(RSP), R0
  guard.go:90		0x1005d5cb4		f940d7e1		MOVD 424(RSP), R1
  guard.go:90		0x1005d5cb8		f9000425		MOVD R5, 8(R1)
  guard.go:90		0x1005d5cbc		d37df0a5		LSL $3, R5, R5
  guard.go:90		0x1005d5cc0		8b0508a5		ADD R5<<2, R5, R5
  guard.go:90		0x1005d5cc4		d100a0a5		SUB $40, R5, R5
  guard.go:90		0x1005d5cc8		8b050084		ADD R5, R4, R4
  guard.go:90		0x1005d5ccc		90004efb		ADRP 10338304(PC), R27
  guard.go:90		0x1005d5cd0		b94b6365		MOVWU 2912(R27), R5
  guard.go:90		0x1005d5cd4		34000105		CBZW R5, 8(PC)
  guard.go:90		0x1005d5cd8		f900cbe4		MOVD R4, 400(RSP)
  guard.go:90		0x1005d5cdc		90004620		ADRP 9191424(PC), R0
  guard.go:90		0x1005d5ce0		912a8000		ADD $2720, R0, R0
  guard.go:90		0x1005d5ce4		aa0403e1		MOVD R4, R1
  guard.go:90		0x1005d5ce8		910563e2		ADD $344, RSP, R2
  guard.go:90		0x1005d5cec		97e922a1		CALL runtime.wbMove(SB)
  guard.go:90		0x1005d5cf0		f940cbe4		MOVD 400(RSP), R4
  guard.go:90		0x1005d5cf4		910563fb		ADD $344, RSP, R27
  guard.go:90		0x1005d5cf8		ad400760		FLDPQ (R27), (F0, F1)
  guard.go:90		0x1005d5cfc		f940bfe3		MOVD 376(RSP), R3
  guard.go:90		0x1005d5d00		ad000480		FSTPQ (F0, F1), (R4)
  guard.go:90		0x1005d5d04		f9001083		MOVD R3, 32(R4)
  guard.go:91		0x1005d5d08		f940e3e3		MOVD 448(RSP), R3
  guard.go:91		0x1005d5d0c		f9400c63		MOVD 24(R3), R3
  guard.go:91		0x1005d5d10		f940e7e0		MOVD 456(RSP), R0
  guard.go:91		0x1005d5d14		f940dbe1		MOVD 432(RSP), R1
  guard.go:91		0x1005d5d18		f940dfe2		MOVD 440(RSP), R2
  guard.go:91		0x1005d5d1c		d63f0060		CALL (R3)
  guard.go:92		0x1005d5d20		b4000242		CBZ R2, 18(PC)
  guard.go:91		0x1005d5d24		f900c7e3		MOVD R3, 392(RSP)
  guard.go:91		0x1005d5d28		f9003fe2		MOVD R2, 120(RSP)
  guard.go:93		0x1005d5d2c		f940d7e0		MOVD 424(RSP), R0
  guard.go:93		0x1005d5d30		940000cc		CALL github.com/MontFerret/ferret/v2/pkg/vm.(*execState).popGuard(SB)
  guard.go:93		0x1005d5d34		f940d7e2		MOVD 424(RSP), R2
  guard.go:93		0x1005d5d38		a9419043		LDP 24(R2), (R3, R4)
  boundary.go:465	0x1005d5d3c		b4000103		CBZ R3, 8(PC)
  boundary.go:468	0x1005d5d40		b4000a00		CBZ R0, 80(PC)
  boundary.go:471	0x1005d5d44		a91393e3		STP (R3, R4), 312(RSP)
  boundary.go:471	0x1005d5d48		a91487e0		STP (R0, R1), 328(RSP)
  join.go:22		0x1005d5d4c		9104e3e3		ADD $312, RSP, R3
  join.go:22		0x1005d5d50		aa1f03e4		MOVD ZR, R4
  join.go:22		0x1005d5d54		aa1f03e0		MOVD ZR, R0
  join.go:22		0x1005d5d58		1400005d		JMP 93(PC)
  guard.go:93		0x1005d5d5c		aa0003e3		MOVD R0, R3
  guard.go:93		0x1005d5d60		aa0103e4		MOVD R1, R4
  guard.go:93		0x1005d5d64		14000047		JMP 71(PC)
  iterator.go:39	0x1005d5d68		910203e3		ADD $128, RSP, R3
  iterator.go:39	0x1005d5d6c		a9007c7f		STP (ZR, ZR), (R3)
  iterator.go:39	0x1005d5d70		a9017c7f		STP (ZR, ZR), 16(R3)
  iterator.go:39	0x1005d5d74		a9027c7f		STP (ZR, ZR), 32(R3)
  iterator.go:62	0x1005d5d78		a90807e0		STP (R0, R1), 128(RSP)
  iterator.go:63	0x1005d5d7c		d0004bdb		ADRP 9936896(PC), R27
  iterator.go:63	0x1005d5d80		f9450363		MOVD 2560(R27), R3
  iterator.go:63	0x1005d5d84		b0004864		ADRP 9490432(PC), R4
  iterator.go:63	0x1005d5d88		912b8084		ADD $2784, R4, R4
  iterator.go:63	0x1005d5d8c		a9090fe4		STP (R4, R3), 144(RSP)
  iterator.go:64	0x1005d5d90		a90a0fe4		STP (R4, R3), 160(RSP)
  iterator.go:38	0x1005d5d94		910423e2		ADD $264, RSP, R2
  iterator.go:38	0x1005d5d98		a9007c5f		STP (ZR, ZR), (R2)
  iterator.go:38	0x1005d5d9c		a9017c5f		STP (ZR, ZR), 16(R2)
  iterator.go:38	0x1005d5da0		a9027c5f		STP (ZR, ZR), 32(R2)
  iterator.go:39	0x1005d5da4		ad4407e0		FLDPQ 128(RSP), (F0, F1)
  iterator.go:39	0x1005d5da8		3dc02be2		FMOVQ 160(RSP), F2
  iterator.go:39	0x1005d5dac		910423fb		ADD $264, RSP, R27
  iterator.go:39	0x1005d5db0		ad000760		FSTPQ (F0, F1), (R27)
  iterator.go:39	0x1005d5db4		9104a3fb		ADD $296, RSP, R27
  iterator.go:39	0x1005d5db8		3d800362		FMOVQ F2, (R27)
  guard.go:96		0x1005d5dbc		90004efb		ADRP 10338304(PC), R27
  guard.go:96		0x1005d5dc0		b94b6363		MOVWU 2912(R27), R3
  guard.go:96		0x1005d5dc4		340000a3		CBZW R3, 5(PC)
  guard.go:96		0x1005d5dc8		b0004380		ADRP 8851456(PC), R0
  guard.go:96		0x1005d5dcc		912d4000		ADD $2896, R0, R0
  guard.go:96		0x1005d5dd0		f94077e1		MOVD 232(RSP), R1
  guard.go:96		0x1005d5dd4		97e92267		CALL runtime.wbMove(SB)
  guard.go:96		0x1005d5dd8		910423fb		ADD $264, RSP, R27
  guard.go:96		0x1005d5ddc		ad400760		FLDPQ (R27), (F0, F1)
  guard.go:96		0x1005d5de0		9104a3fb		ADD $296, RSP, R27
  guard.go:96		0x1005d5de4		3dc00362		FMOVQ (R27), F2
  guard.go:96		0x1005d5de8		f94077e2		MOVD 232(RSP), R2
  guard.go:96		0x1005d5dec		ad000440		FSTPQ (F0, F1), (R2)
  guard.go:96		0x1005d5df0		3d800842		FMOVQ F2, 32(R2)
  guard.go:97		0x1005d5df4		d503201f		NOOP
  state.go:555		0x1005d5df8		d503201f		NOOP
  state.go:549		0x1005d5dfc		f940efe0		MOVD 472(RSP), R0
  state.go:549		0x1005d5e00		b7f80200		TBNZ $63, R0, 16(PC)
  state.go:550		0x1005d5e04		f940d7e3		MOVD 424(RSP), R3
  state.go:550		0x1005d5e08		a94d1063		LDP 208(R3), (R3, R4)
  state.go:550		0x1005d5e0c		eb04001f		CMP R4, R0
  state.go:550		0x1005d5e10		54000362		BCS 27(PC)
  state.go:550		0x1005d5e14		8b001063		ADD R0<<4, R3, R3
  state.go:550		0x1005d5e18		d0004864		ADRP 9494528(PC), R4
  state.go:550		0x1005d5e1c		91050084		ADD $320, R4, R4
  state.go:550		0x1005d5e20		f9000064		MOVD R4, (R3)
  state.go:550		0x1005d5e24		90004efb		ADRP 10338304(PC), R27
  state.go:550		0x1005d5e28		b94b6364		MOVWU 2912(R27), R4
  state.go:550		0x1005d5e2c		34000084		CBZW R4, 4(PC)
  state.go:550		0x1005d5e30		f9400464		MOVD 8(R3), R4
  state.go:550		0x1005d5e34		97eacb67		CALL runtime.gcWriteBarrier2(SB)
  state.go:550		0x1005d5e38		a9001322		STP (R2, R4), (R25)
  state.go:550		0x1005d5e3c		f9000462		MOVD R2, 8(R3)
  guard.go:98		0x1005d5e40		aa1f03e0		MOVD ZR, R0
  guard.go:98		0x1005d5e44		aa1f03e1		MOVD ZR, R1
  guard.go:98		0x1005d5e48		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:98		0x1005d5e4c		910683ff		ADD $416, RSP, RSP
  guard.go:98		0x1005d5e50		d65f03c0		RET
  guard.go:69		0x1005d5e54		f0004bdb		ADRP 9940992(PC), R27
  guard.go:69		0x1005d5e58		9116037b		ADD $1408, R27, R27
  guard.go:69		0x1005d5e5c		a9400760		LDP (R27), (R0, R1)
  guard.go:69		0x1005d5e60		f00005e2		ADRP 782336(PC), R2
  guard.go:69		0x1005d5e64		913c0442		ADD $3841, R2, R2
  guard.go:69		0x1005d5e68		d2800323		MOVD $25, R3
  guard.go:69		0x1005d5e6c		97f7b69d		CALL github.com/MontFerret/ferret/v2/pkg/runtime.Error(SB)
  guard.go:69		0x1005d5e70		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:69		0x1005d5e74		910683ff		ADD $416, RSP, RSP
  guard.go:69		0x1005d5e78		d65f03c0		RET
  state.go:550		0x1005d5e7c		97eacc09		CALL runtime.panicBounds(SB)
  guard.go:93		0x1005d5e80		f9000c43		MOVD R3, 24(R2)
  guard.go:93		0x1005d5e84		90004efb		ADRP 10338304(PC), R27
  guard.go:93		0x1005d5e88		b94b6363		MOVWU 2912(R27), R3
  guard.go:93		0x1005d5e8c		34000083		CBZW R3, 4(PC)
  guard.go:93		0x1005d5e90		f9401043		MOVD 32(R2), R3
  guard.go:93		0x1005d5e94		97eacb4f		CALL runtime.gcWriteBarrier2(SB)
  guard.go:93		0x1005d5e98		a9000f24		STP (R4, R3), (R25)
  guard.go:93		0x1005d5e9c		f9001044		MOVD R4, 32(R2)
  guard.go:94		0x1005d5ea0		f9403fe0		MOVD 120(RSP), R0
  guard.go:94		0x1005d5ea4		f940c7e1		MOVD 392(RSP), R1
  guard.go:94		0x1005d5ea8		a97ffbfd		LDP -8(RSP), (R29, R30)
  guard.go:94		0x1005d5eac		910683ff		ADD $416, RSP, RSP
  guard.go:94		0x1005d5eb0		d65f03c0		RET
  join.go:22		0x1005d5eb4		aa0303e5		MOVD R3, R5
  join.go:22		0x1005d5eb8		f9400066		MOVD (R3), R6
  join.go:23		0x1005d5ebc		f10000df		CMP $0, R6
  join.go:23		0x1005d5ec0		9a800400		CINC NE, R0, R0
  join.go:22		0x1005d5ec4		910040a3		ADD $16, R5, R3
  join.go:22		0x1005d5ec8		91000484		ADD $1, R4, R4
  join.go:22		0x1005d5ecc		f100089f		CMP $2, R4
  join.go:22		0x1005d5ed0		54ffff2b		BLT -7(PC)
  join.go:27		0x1005d5ed4		b4000380		CBZ R0, 28(PC)
  join.go:22		0x1005d5ed8		f9002be0		MOVD R0, 80(RSP)
  join.go:31		0x1005d5edc		aa1f03e1		MOVD ZR, R1
  join.go:31		0x1005d5ee0		aa0003e2		MOVD R0, R2
  join.go:31		0x1005d5ee4		f0004320		ADRP 8810496(PC), R0
  join.go:31		0x1005d5ee8		9126c000		ADD $2480, R0, R0
  join.go:31		0x1005d5eec		97eab759		CALL runtime.makeslice(SB)
  join.go:31		0x1005d5ef0		f900c3e0		MOVD R0, 384(RSP)
  join.go:30		0x1005d5ef4		b27d07e0		ORR $24, ZR, R0
  join.go:30		0x1005d5ef8		d0004361		ADRP 8839168(PC), R1
  join.go:30		0x1005d5efc		91268021		ADD $2464, R1, R1
  join.go:30		0x1005d5f00		b24003e2		ORR $1, ZR, R2
  join.go:30		0x1005d5f04		97e915a3		CALL runtime.mallocgcSmallScanNoHeaderSC3(SB)
  join.go:31		0x1005d5f08		f9402be3		MOVD 80(RSP), R3
  join.go:31		0x1005d5f0c		f9000803		MOVD R3, 16(R0)
  join.go:31		0x1005d5f10		90004efb		ADRP 10338304(PC), R27
  join.go:31		0x1005d5f14		b94b6363		MOVWU 2912(R27), R3
  join.go:31		0x1005d5f18		35000063		CBNZW R3, 3(PC)
  join.go:31		0x1005d5f1c		f940c3e5		MOVD 384(RSP), R5
  join.go:31		0x1005d5f20		14000004		JMP 4(PC)
  join.go:31		0x1005d5f24		97eacb27		CALL runtime.gcWriteBarrier1(SB)
  join.go:31		0x1005d5f28		f940c3e5		MOVD 384(RSP), R5
  join.go:31		0x1005d5f2c		f9000325		MOVD R5, (R25)
  join.go:30		0x1005d5f30		f90083e0		MOVD R0, 256(RSP)
  join.go:31		0x1005d5f34		f9000005		MOVD R5, (R0)
  join.go:33		0x1005d5f38		9104e3e5		ADD $312, RSP, R5
  join.go:33		0x1005d5f3c		aa1f03e6		MOVD ZR, R6
  join.go:33		0x1005d5f40		14000008		JMP 8(PC)
  guard.go:93		0x1005d5f44		aa1f03e0		MOVD ZR, R0
  guard.go:93		0x1005d5f48		aa1f03e1		MOVD ZR, R1
  guard.go:93		0x1005d5f4c		aa0003e3		MOVD R0, R3
  guard.go:93		0x1005d5f50		aa0103e4		MOVD R1, R4
  guard.go:93		0x1005d5f54		17ffffcb		JMP -53(PC)
  join.go:33		0x1005d5f58		910040a5		ADD $16, R5, R5
  join.go:33		0x1005d5f5c		910004c6		ADD $1, R6, R6
  join.go:33		0x1005d5f60		f10008df		CMP $2, R6
  join.go:33		0x1005d5f64		5400058a		BGE 44(PC)
  join.go:33		0x1005d5f68		a94020a7		LDP (R5), (R7, R8)
  join.go:34		0x1005d5f6c		b4ffff67		CBZ R7, -5(PC)
  join.go:35		0x1005d5f70		a9402809		LDP (R0), (R9, R10)
  join.go:35		0x1005d5f74		91000541		ADD $1, R10, R1
  join.go:35		0x1005d5f78		f9400802		MOVD 16(R0), R2
  join.go:35		0x1005d5f7c		eb01005f		CMP R1, R2
  join.go:35		0x1005d5f80		54000322		BCS 25(PC)
  join.go:33		0x1005d5f84		f9007be8		MOVD R8, 240(RSP)
  join.go:33		0x1005d5f88		f9002fe7		MOVD R7, 88(RSP)
  join.go:33		0x1005d5f8c		f9003be6		MOVD R6, 112(RSP)
  join.go:33		0x1005d5f90		f900c3e5		MOVD R5, 384(RSP)
  join.go:35		0x1005d5f94		aa0903e0		MOVD R9, R0
  join.go:35		0x1005d5f98		b24003e3		ORR $1, ZR, R3
  join.go:35		0x1005d5f9c		f0004324		ADRP 8810496(PC), R4
  join.go:35		0x1005d5fa0		9126c084		ADD $2480, R4, R4
  join.go:35		0x1005d5fa4		97eab75f		CALL runtime.growslice(SB)
  join.go:35		0x1005d5fa8		f94083e5		MOVD 256(RSP), R5
  join.go:35		0x1005d5fac		f90008a2		MOVD R2, 16(R5)
  join.go:35		0x1005d5fb0		90004efb		ADRP 10338304(PC), R27
  join.go:35		0x1005d5fb4		b94b6366		MOVWU 2912(R27), R6
  join.go:35		0x1005d5fb8		34000086		CBZW R6, 4(PC)
  join.go:35		0x1005d5fbc		f94000a6		MOVD (R5), R6
  join.go:35		0x1005d5fc0		97eacb04		CALL runtime.gcWriteBarrier2(SB)
  join.go:35		0x1005d5fc4		a9001b20		STP (R0, R6), (R25)
  join.go:35		0x1005d5fc8		f90000a0		MOVD R0, (R5)
  join.go:33		0x1005d5fcc		f940c3e5		MOVD 384(RSP), R5
  join.go:33		0x1005d5fd0		f9403be6		MOVD 112(RSP), R6
  join.go:35		0x1005d5fd4		f9402fe7		MOVD 88(RSP), R7
  join.go:35		0x1005d5fd8		f9407be8		MOVD 240(RSP), R8
  join.go:35		0x1005d5fdc		aa0003e9		MOVD R0, R9
  join.go:35		0x1005d5fe0		f94083e0		MOVD 256(RSP), R0
  join.go:35		0x1005d5fe4		f9000401		MOVD R1, 8(R0)
  join.go:35		0x1005d5fe8		d100042a		SUB $1, R1, R10
  join.go:35		0x1005d5fec		8b0a1129		ADD R10<<4, R9, R9
  join.go:35		0x1005d5ff0		f9000127		MOVD R7, (R9)
  join.go:35		0x1005d5ff4		90004efb		ADRP 10338304(PC), R27
  join.go:35		0x1005d5ff8		b94b6367		MOVWU 2912(R27), R7
  join.go:35		0x1005d5ffc		34000087		CBZW R7, 4(PC)
  join.go:35		0x1005d6000		f9400527		MOVD 8(R9), R7
  join.go:35		0x1005d6004		97eacaf3		CALL runtime.gcWriteBarrier2(SB)
  join.go:35		0x1005d6008		a9001f28		STP (R8, R7), (R25)
  join.go:35		0x1005d600c		f9000528		MOVD R8, 8(R9)
  join.go:35		0x1005d6010		17ffffd2		JMP -46(PC)
  guard.go:93		0x1005d6014		f940d7e2		MOVD 424(RSP), R2
  guard.go:93		0x1005d6018		b0004840		ADRP 9474048(PC), R0
  guard.go:93		0x1005d601c		91004000		ADD $16, R0, R0
  guard.go:93		0x1005d6020		f94083e1		MOVD 256(RSP), R1
  boundary.go:471	0x1005d6024		17ffffca		JMP -54(PC)
  state.go:550		0x1005d6028		97eacb9e		CALL runtime.panicBounds(SB)
  state.go:550		0x1005d602c		d503201f		NOOP
  guard.go:66		0x1005d6030		a90087e0		STP (R0, R1), 8(RSP)
  guard.go:66		0x1005d6034		a9018fe2		STP (R2, R3), 24(RSP)
  guard.go:66		0x1005d6038		a90297e4		STP (R4, R5), 40(RSP)
  guard.go:66		0x1005d603c		f9001fe6		MOVD R6, 56(RSP)
  guard.go:66		0x1005d6040		aa1e03e3		MOVD R30, R3
  guard.go:66		0x1005d6044		97eac353		CALL runtime.morestack_noctxt.abi0(SB)
  guard.go:66		0x1005d6048		a94087e0		LDP 8(RSP), (R0, R1)
  guard.go:66		0x1005d604c		a9418fe2		LDP 24(RSP), (R2, R3)
  guard.go:66		0x1005d6050		a94297e4		LDP 40(RSP), (R4, R5)
  guard.go:66		0x1005d6054		f9401fe6		MOVD 56(RSP), R6
  guard.go:66		0x1005d6058		17fffe7e		JMP github.com/MontFerret/ferret/v2/pkg/vm.(*execState).iterate(SB)
  guard.go:66		0x1005d605c		00000000		?

TEXT github.com/MontFerret/ferret/v2/pkg/stdlib/collections.reverseList(SB) $scratch/w/NH/pkg/stdlib/collections/reverse.go
  reverse.go:38		0x100602970		f9400b90		MOVD 16(R28), R16
  reverse.go:38		0x100602974		d10083f1		SUB $32, RSP, R17
  reverse.go:38		0x100602978		eb10023f		CMP R16, R17
  reverse.go:38		0x10060297c		54001929		BLS 201(PC)
  reverse.go:38		0x100602980		f8160ffe		MOVD.W R30, -160(RSP)
  reverse.go:38		0x100602984		f81f83fd		MOVD R29, -8(RSP)
  reverse.go:38		0x100602988		d10023fd		SUB $8, RSP, R29
  reverse.go:38		0x10060298c		f9004bff		MOVD ZR, 144(RSP)
  reverse.go:40		0x100602990		f90057e0		MOVD R0, 168(RSP)
  reverse.go:40		0x100602994		f90063e3		MOVD R3, 192(RSP)
  reverse.go:40		0x100602998		f9005fe2		MOVD R2, 184(RSP)
  reverse.go:40		0x10060299c		f9005be1		MOVD R1, 176(RSP)
  reverse.go:38		0x1006029a0		3900dfff		MOVB ZR, 55(RSP)
  reverse.go:38		0x1006029a4		a9057fff		STP (ZR, ZR), 80(RSP)
  reverse.go:38		0x1006029a8		a906ffff		STP (ZR, ZR), 104(RSP)
  reverse.go:39		0x1006029ac		f9405444		MOVD 168(R2), R4
  reverse.go:39		0x1006029b0		aa0103e2		MOVD R1, R2
  reverse.go:39		0x1006029b4		aa0003e1		MOVD R0, R1
  reverse.go:39		0x1006029b8		aa0303e0		MOVD R3, R0
  reverse.go:39		0x1006029bc		d63f0080		CALL (R4)
  reverse.go:39		0x1006029c0		a9068be1		STP (R1, R2), 104(RSP)
  reverse.go:40		0x1006029c4		b5000761		CBNZ R1, 59(PC)
  reverse.go:44		0x1006029c8		b7f804a0		TBNZ $63, R0, 37(PC)
  reverse.go:39		0x1006029cc		f90023e0		MOVD R0, 64(RSP)
  reverse.go:52		0x1006029d0		90000003		ADRP 0(PC), R3
  reverse.go:52		0x1006029d4		913b0063		ADD $3776, R3, R3
  reverse.go:52		0x1006029d8		a907ffe3		STP (R3, ZR), 120(RSP)
  reverse.go:52		0x1006029dc		9101a3e3		ADD $104, RSP, R3
  reverse.go:52		0x1006029e0		f90047e3		MOVD R3, 136(RSP)
  reverse.go:52		0x1006029e4		9101e3e3		ADD $120, RSP, R3
  reverse.go:52		0x1006029e8		f9004be3		MOVD R3, 144(RSP)
  reverse.go:52		0x1006029ec		b24003e3		ORR $1, ZR, R3
  reverse.go:52		0x1006029f0		3900dfe3		MOVB R3, 55(RSP)
  reverse.go:53		0x1006029f4		f9405fe3		MOVD 184(RSP), R3
  reverse.go:53		0x1006029f8		f9405c63		MOVD 184(R3), R3
  reverse.go:53		0x1006029fc		f94063e0		MOVD 192(RSP), R0
  reverse.go:53		0x100602a00		f94057e1		MOVD 168(RSP), R1
  reverse.go:53		0x100602a04		f9405be2		MOVD 176(RSP), R2
  reverse.go:53		0x100602a08		d63f0060		CALL (R3)
  reverse.go:53		0x100602a0c		a9068fe2		STP (R2, R3), 104(RSP)
  reverse.go:54		0x100602a10		b50000a2		CBNZ R2, 5(PC)
  reverse.go:53		0x100602a14		f90033e1		MOVD R1, 96(RSP)
  reverse.go:53		0x100602a18		f9001fe0		MOVD R0, 56(RSP)
  reverse.go:58		0x100602a1c		f94023e2		MOVD 64(RSP), R2
  reverse.go:58		0x100602a20		14000031		JMP 49(PC)
  reverse.go:55		0x100602a24		b0004a7b		ADRP 9752576(PC), R27
  reverse.go:55		0x100602a28		f9450360		MOVD 2560(R27), R0
  reverse.go:55		0x100602a2c		90004701		ADRP 9306112(PC), R1
  reverse.go:55		0x100602a30		912b8021		ADD $2784, R1, R1
  reverse.go:55		0x100602a34		a90503e1		STP (R1, R0), 80(RSP)
  reverse.go:55		0x100602a38		3900dfff		MOVB ZR, 55(RSP)
  reverse.go:55		0x100602a3c		f9404bfa		MOVD 144(RSP), R26
  reverse.go:55		0x100602a40		f9400340		MOVD (R26), R0
  reverse.go:55		0x100602a44		d63f0000		CALL (R0)
  reverse.go:55		0x100602a48		a9468fe2		LDP 104(RSP), (R2, R3)
  reverse.go:55		0x100602a4c		a94507e0		LDP 80(RSP), (R0, R1)
  reverse.go:55		0x100602a50		f85f83fd		MOVD -8(RSP), R29
  reverse.go:55		0x100602a54		f84a07fe		MOVD.P 160(RSP), R30
  reverse.go:55		0x100602a58		d65f03c0		RET
  reverse.go:45		0x100602a5c		d0004a7b		ADRP 9756672(PC), R27
  reverse.go:45		0x100602a60		9116037b		ADD $1408, R27, R27
  reverse.go:45		0x100602a64		a9400760		LDP (R27), (R0, R1)
  reverse.go:45		0x100602a68		d0000462		ADRP 581632(PC), R2
  reverse.go:45		0x100602a6c		91395842		ADD $3670, R2, R2
  reverse.go:45		0x100602a70		d2800283		MOVD $20, R3
  reverse.go:45		0x100602a74		97f7039b		CALL github.com/MontFerret/ferret/v2/pkg/runtime.Error(SB)
  reverse.go:45		0x100602a78		b0004a7b		ADRP 9752576(PC), R27
  reverse.go:45		0x100602a7c		f9450364		MOVD 2560(R27), R4
  reverse.go:45		0x100602a80		90004705		ADRP 9306112(PC), R5
  reverse.go:45		0x100602a84		912b80a5		ADD $2784, R5, R5
  reverse.go:45		0x100602a88		a90513e5		STP (R5, R4), 80(RSP)
  reverse.go:45		0x100602a8c		a90687e0		STP (R0, R1), 104(RSP)
  reverse.go:45		0x100602a90		a94517e4		LDP 80(RSP), (R4, R5)
  reverse.go:45		0x100602a94		aa0003e2		MOVD R0, R2
  reverse.go:45		0x100602a98		aa0103e3		MOVD R1, R3
  reverse.go:45		0x100602a9c		aa0403e0		MOVD R4, R0
  reverse.go:45		0x100602aa0		aa0503e1		MOVD R5, R1
  reverse.go:45		0x100602aa4		f85f83fd		MOVD -8(RSP), R29
  reverse.go:45		0x100602aa8		f84a07fe		MOVD.P 160(RSP), R30
  reverse.go:45		0x100602aac		d65f03c0		RET
  reverse.go:41		0x100602ab0		b0004a7b		ADRP 9752576(PC), R27
  reverse.go:41		0x100602ab4		f9450361		MOVD 2560(R27), R1
  reverse.go:41		0x100602ab8		90004704		ADRP 9306112(PC), R4
  reverse.go:41		0x100602abc		912b8084		ADD $2784, R4, R4
  reverse.go:41		0x100602ac0		a90507e4		STP (R4, R1), 80(RSP)
  reverse.go:41		0x100602ac4		a9468fe2		LDP 104(RSP), (R2, R3)
  reverse.go:41		0x100602ac8		f9402be0		MOVD 80(RSP), R0
  reverse.go:41		0x100602acc		f85f83fd		MOVD -8(RSP), R29
  reverse.go:41		0x100602ad0		f84a07fe		MOVD.P 160(RSP), R30
  reverse.go:41		0x100602ad4		d65f03c0		RET
  reverse.go:64		0x100602ad8		f9401fe0		MOVD 56(RSP), R0
  reverse.go:64		0x100602adc		f94033e1		MOVD 96(RSP), R1
  reverse.go:58		0x100602ae0		f94027e2		MOVD 72(RSP), R2
  reverse.go:58		0x100602ae4		f100005f		CMP $0, R2
  reverse.go:58		0x100602ae8		5400062d		BLE 49(PC)
  reverse.go:59		0x100602aec		f9405fe4		MOVD 184(RSP), R4
  reverse.go:59		0x100602af0		f9401084		MOVD 32(R4), R4
  reverse.go:59		0x100602af4		d1000443		SUB $1, R2, R3
  reverse.go:59		0x100602af8		f90027e3		MOVD R3, 72(RSP)
  reverse.go:59		0x100602afc		f94063e0		MOVD 192(RSP), R0
  reverse.go:59		0x100602b00		f94057e1		MOVD 168(RSP), R1
  reverse.go:59		0x100602b04		f9405be2		MOVD 176(RSP), R2
  reverse.go:59		0x100602b08		d63f0080		CALL (R4)
  reverse.go:60		0x100602b0c		b5000322		CBNZ R2, 25(PC)
  reverse.go:64		0x100602b10		f9401fe5		MOVD 56(RSP), R5
  reverse.go:64		0x100602b14		f9400ca5		MOVD 24(R5), R5
  reverse.go:64		0x100602b18		f9405be2		MOVD 176(RSP), R2
  reverse.go:64		0x100602b1c		aa0003e3		MOVD R0, R3
  reverse.go:64		0x100602b20		aa0103e4		MOVD R1, R4
  reverse.go:64		0x100602b24		f94033e0		MOVD 96(RSP), R0
  reverse.go:64		0x100602b28		f94057e1		MOVD 168(RSP), R1
  reverse.go:64		0x100602b2c		d63f00a0		CALL (R5)
  reverse.go:64		0x100602b30		b4fffd40		CBZ R0, -22(PC)
  reverse.go:65		0x100602b34		b0004a7b		ADRP 9752576(PC), R27
  reverse.go:65		0x100602b38		f9450362		MOVD 2560(R27), R2
  reverse.go:65		0x100602b3c		90004703		ADRP 9306112(PC), R3
  reverse.go:65		0x100602b40		912b8063		ADD $2784, R3, R3
  reverse.go:65		0x100602b44		a9050be3		STP (R3, R2), 80(RSP)
  reverse.go:65		0x100602b48		a90687e0		STP (R0, R1), 104(RSP)
  reverse.go:65		0x100602b4c		3900dfff		MOVB ZR, 55(RSP)
  reverse.go:65		0x100602b50		f9404bfa		MOVD 144(RSP), R26
  reverse.go:65		0x100602b54		f9400340		MOVD (R26), R0
  reverse.go:65		0x100602b58		d63f0000		CALL (R0)
  reverse.go:65		0x100602b5c		a9468fe2		LDP 104(RSP), (R2, R3)
  reverse.go:65		0x100602b60		a94507e0		LDP 80(RSP), (R0, R1)
  reverse.go:65		0x100602b64		f85f83fd		MOVD -8(RSP), R29
  reverse.go:65		0x100602b68		f84a07fe		MOVD.P 160(RSP), R30
  reverse.go:65		0x100602b6c		d65f03c0		RET
  reverse.go:61		0x100602b70		b0004a7b		ADRP 9752576(PC), R27
  reverse.go:61		0x100602b74		f9450360		MOVD 2560(R27), R0
  reverse.go:61		0x100602b78		90004701		ADRP 9306112(PC), R1
  reverse.go:61		0x100602b7c		912b8021		ADD $2784, R1, R1
  reverse.go:61		0x100602b80		a90503e1		STP (R1, R0), 80(RSP)
  reverse.go:61		0x100602b84		a9068fe2		STP (R2, R3), 104(RSP)
  reverse.go:61		0x100602b88		3900dfff		MOVB ZR, 55(RSP)
  reverse.go:61		0x100602b8c		f9404bfa		MOVD 144(RSP), R26
  reverse.go:61		0x100602b90		f9400340		MOVD (R26), R0
  reverse.go:61		0x100602b94		d63f0000		CALL (R0)
  reverse.go:61		0x100602b98		a94507e0		LDP 80(RSP), (R0, R1)
  reverse.go:61		0x100602b9c		a9468fe2		LDP 104(RSP), (R2, R3)
  reverse.go:61		0x100602ba0		f85f83fd		MOVD -8(RSP), R29
  reverse.go:61		0x100602ba4		f84a07fe		MOVD.P 160(RSP), R30
  reverse.go:61		0x100602ba8		d65f03c0		RET
  reverse.go:69		0x100602bac		aa1f03e0		MOVD ZR, R0
  reverse.go:69		0x100602bb0		97f6cc08		CALL github.com/MontFerret/ferret/v2/pkg/internal/lifetime.(*Boundary).Complete(SB)
  reverse.go:69		0x100602bb4		b5000140		CBNZ R0, 10(PC)
  reverse.go:72		0x100602bb8		f9401fe0		MOVD 56(RSP), R0
  reverse.go:72		0x100602bbc		b40002e0		CBZ R0, 23(PC)
  reverse.go:72		0x100602bc0		f9400401		MOVD 8(R0), R1
  reverse.go:72		0x100602bc4		d0004a82		ADRP 9773056(PC), R2
  reverse.go:72		0x100602bc8		91138042		ADD $1248, R2, R2
  reverse.go:72		0x100602bcc		c8dffc43		LDAR (R2), R3
  reverse.go:72		0x100602bd0		b9401004		MOVWU 16(R0), R4
  reverse.go:72		0x100602bd4		f9400065		MOVD (R3), R5
  reverse.go:72		0x100602bd8		1400001c		JMP 28(PC)
  reverse.go:70		0x100602bdc		b0004a7b		ADRP 9752576(PC), R27
  reverse.go:70		0x100602be0		f9450362		MOVD 2560(R27), R2
  reverse.go:70		0x100602be4		90004703		ADRP 9306112(PC), R3
  reverse.go:70		0x100602be8		912b8063		ADD $2784, R3, R3
  reverse.go:70		0x100602bec		a9050be3		STP (R3, R2), 80(RSP)
  reverse.go:70		0x100602bf0		a90687e0		STP (R0, R1), 104(RSP)
  reverse.go:70		0x100602bf4		3900dfff		MOVB ZR, 55(RSP)
  reverse.go:70		0x100602bf8		f9404bfa		MOVD 144(RSP), R26
  reverse.go:70		0x100602bfc		f9400340		MOVD (R26), R0
  reverse.go:70		0x100602c00		d63f0000		CALL (R0)
  reverse.go:70		0x100602c04		a94507e0		LDP 80(RSP), (R0, R1)
  reverse.go:70		0x100602c08		a9468fe2		LDP 104(RSP), (R2, R3)
  reverse.go:70		0x100602c0c		f85f83fd		MOVD -8(RSP), R29
  reverse.go:70		0x100602c10		f84a07fe		MOVD.P 160(RSP), R30
  reverse.go:70		0x100602c14		d65f03c0		RET
  reverse.go:72		0x100602c18		f94033e1		MOVD 96(RSP), R1
  reverse.go:72		0x100602c1c		a90507e0		STP (R0, R1), 80(RSP)
  reverse.go:72		0x100602c20		a906ffff		STP (ZR, ZR), 104(RSP)
  reverse.go:72		0x100602c24		3900dfff		MOVB ZR, 55(RSP)
  reverse.go:72		0x100602c28		f9404bfa		MOVD 144(RSP), R26
  reverse.go:72		0x100602c2c		f9400340		MOVD (R26), R0
  reverse.go:72		0x100602c30		d63f0000		CALL (R0)
  reverse.go:72		0x100602c34		a9468fe2		LDP 104(RSP), (R2, R3)
  reverse.go:72		0x100602c38		a94507e0		LDP 80(RSP), (R0, R1)
  reverse.go:72		0x100602c3c		f85f83fd		MOVD -8(RSP), R29
  reverse.go:72		0x100602c40		f84a07fe		MOVD.P 160(RSP), R30
  reverse.go:72		0x100602c44		d65f03c0		RET
  reverse.go:72		0x100602c48		8a050086		AND R5, R4, R6
  reverse.go:72		0x100602c4c		d37cecc6		LSL $4, R6, R6
  reverse.go:72		0x100602c50		910020c6		ADD $8, R6, R6
  reverse.go:72		0x100602c54		f8666867		MOVD (R3)(R6), R7
  reverse.go:72		0x100602c58		8b060066		ADD R6, R3, R6
  reverse.go:72		0x100602c5c		eb0100ff		CMP R1, R7
  reverse.go:72		0x100602c60		540000c0		BEQ 6(PC)
  reverse.go:72		0x100602c64		91000484		ADD $1, R4, R4
  reverse.go:72		0x100602c68		b5ffff07		CBNZ R7, -8(PC)
  reverse.go:72		0x100602c6c		aa0203e0		MOVD R2, R0
  reverse.go:72		0x100602c70		97e850f0		CALL runtime.typeAssert(SB)
  reverse.go:72		0x100602c74		17ffffe9		JMP -23(PC)
  reverse.go:72		0x100602c78		f94004c0		MOVD 8(R6), R0
  reverse.go:72		0x100602c7c		17ffffe7		JMP -25(PC)
  reverse.go:72		0x100602c80		97e90c50		CALL runtime.deferreturn(SB)
  reverse.go:72		0x100602c84		f9402be0		MOVD 80(RSP), R0
  reverse.go:72		0x100602c88		f9402fe1		MOVD 88(RSP), R1
  reverse.go:72		0x100602c8c		f94037e2		MOVD 104(RSP), R2
  reverse.go:72		0x100602c90		f9403be3		MOVD 112(RSP), R3
  reverse.go:72		0x100602c94		f85f83fd		MOVD -8(RSP), R29
  reverse.go:72		0x100602c98		f84a07fe		MOVD.P 160(RSP), R30
  reverse.go:72		0x100602c9c		d65f03c0		RET
  reverse.go:38		0x100602ca0		a90087e0		STP (R0, R1), 8(RSP)
  reverse.go:38		0x100602ca4		a9018fe2		STP (R2, R3), 24(RSP)
  reverse.go:38		0x100602ca8		aa1e03e3		MOVD R30, R3
  reverse.go:38		0x100602cac		97ea1039		CALL runtime.morestack_noctxt.abi0(SB)
  reverse.go:38		0x100602cb0		a94087e0		LDP 8(RSP), (R0, R1)
  reverse.go:38		0x100602cb4		a9418fe2		LDP 24(RSP), (R2, R3)
  reverse.go:38		0x100602cb8		17ffff2e		JMP github.com/MontFerret/ferret/v2/pkg/stdlib/collections.reverseList(SB)
  reverse.go:38		0x100602cbc		00000000		?
