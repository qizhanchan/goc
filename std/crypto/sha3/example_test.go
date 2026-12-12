package sha3_test

import (
	"crypto/sha3"
	"fmt"
	"testing"
)

func bigData() []byte {
	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	return big
}

func ExampleSum256() {
	data := []byte("These pretzels are making me thirsty.")
	fmt.Printf("%x\n", sha3.Sum224(data))
	fmt.Printf("%x\n", sha3.Sum256(data))
	fmt.Printf("%x\n", sha3.Sum384(data))
	fmt.Printf("%x\n", sha3.Sum512(data))
	fmt.Printf("%x\n", sha3.Sum256([]byte{}))
	var long [1000]byte
	for i := 0; i < len(long); i++ {
		long[i] = 'a' + byte(i%26)
	}
	for _, n := range []int{1, 7, 8, 9, 71, 72, 73, 135, 136, 137, 167, 168, 169, 1000} {
		fmt.Printf("%d %x %x\n", n, sha3.Sum256(long[:n]), sha3.Sum512(long[:n]))
	}
	big := bigData()
	fmt.Printf("big %x\n", sha3.Sum256(big[:]))
	fmt.Printf("big %x\n", sha3.Sum384(big[:]))
	// Output:
	// bf0ad2670f9572f54f3a5d6a7782e966debe52d93cfb7870053ac17f
	// 5bf7af6ee49ae647047540b9304785cdf08f58300d3cfcde10503e342c1eb6e3
	// 228f78357d0155cdc490db19fce3e43511c0bc7e6a4669adc903a36ed8785496d4b0e83460fa68a75ed10efcc27642d7
	// cd7359e570f1d360b989a5463815ee298d6747d3f69940e0ae7f637ab065ef598b17b3abcf35bd90e4012f2d7da989431774624eb9428ca9c3721a8f24ef40db
	// a7ffc6f8bf1ed76651c14756a061d662f580ff4de43b49fa82d80a4b80f8434a
	// 1 80084bf2fba02475726feb2cab2d8215eab14bc6bdd8bfb2c8151257032ecd8b 697f2d856172cb8309d6b8b97dac4de344b549d4dee61edfb4962d8698b7fa803f4f93ff24393586e28b5b957ac3d1d369420ce53332712f997bd336d09ab02a
	// 7 7d55114476dfc6a2fbeaa10e221a8d0f32fc8f2efb69a6e878f4633366917a62 9c93345c31ecffe20a95eca8db169f1b3ee312dd75fb3494cc1dc2f9a2b6092b6cbebf1299ec6d5ba46b08f728f3075109582bc71b97b4deac5122433732234c
	// 8 3e2020725a38a48eb3bbf75767f03a22c6b3f41f459c831309b06433ec649779 c9f25eee75ab4cf9a8cfd44f4992b282079b64d94647edbd88e818e44f701edeb450818f7272cba7a20205b3671ce1991ce9a6d2df8dbad6e0bb3e50493d7fa7
	// 9 f74eb337992307c22bc59eb43e59583a683f3b93077e7f2472508e8c464d2657 4dbdf4a9fc84c246217a68d5a8f3d2a761766cf78752057d60b730a4a8226ef99bbf580c85468f5e93d8fb7873bbdb0de44314e3adf4b94a4fc37c64ca949c6e
	// 71 bc9e1dacdefb485257a9f9c1830e9579e3081ab523f963d47956e4908b5fe3f6 f3054d84f917947b3c24e26b4c1cb4a20c439d97436e30b72801709ab05990f24e416923a335790405a5a26a8376f9ca9d0c457a20aa096b75f39eb24c13554c
	// 72 39e9ff63cbdf100b939e73bfdb021b29e59eb3d8335fe4c7dc161fb63d3c146d d819b020982bb31c6a9df7d7dfbbf6db3347d5a3723c69d5478b55a1a3689ddfeb04710a2ea01ee4651136fee41ae84e4784ef4589423c32d3f665eae09fb813
	// 73 1b24c2da9f62a8a3980a40bfddfe6a65be7b606bf8d1f8dba66129e32a6ea69c 0bf92aea6149d91a6eb205b94e8922ba9dda3a1cce75edbbeaeb45d102fb6e02d2c660b1c771af399102d8175dfe2eea1aa127c48918d1e99845311a5d30c0a0
	// 135 c990bf1000e17f0639db1b51c469984b6302c0fea8cb84655c9c6612c00b492e c42ed9c2097fb91350fce2149bf8c3d66bd76958d65014b2bdfdcd9b96da261c972ec75df085e7fbc566ed69b8e3c9bdb5bfcaf90b32f3b19a469dfe7f0d8128
	// 136 1a77599ecb1f87c00a93af8f4d2602c1d5b25d32c541ef6e99db5fcbc40589d6 48d5c723f296044a70768e1908d2abdba84f2630f7a77d4885273d05ea3d85d223be8ed51b80b2e9550a2c00869c666e8ac15151f147f53355c9d5f59bc4e414
	// 137 3788fa6f872eeb728f2c6bb5bb1a48cea268a8c1358050027d074c634c2b787a 312b767918ff12183205dbaf61bb4d06891336511ecc6d7647e2f4a3e4faa184167f2adc6f0ef3d0dc001a240f510086c71bb425bab30d08c8a77b0b87e076a3
	// 167 8e680859135508608d76053ae747d1678e33892e1b7fa54d92948417b698a91e 5f398d38aec502bb07610430e10928dce9367c3570cfd0b70dab729fc4a5acc858502580f014352d7b968b6a9d08f53e150356a1a394a13446e5024554f849a5
	// 168 d5d9fa8ff9217e18d0f600502e5f1698f01a7946c77a70bd5efe6ecd4eb44299 e4d13aeb8cd1f683f6cba5cf326b7c8eea16616e2faa611367646c299de41a0c7823671e6109ea1dafe9ebf402f3d849ce9f6fe9778451c89898c974ae93d4d3
	// 169 1e0741c306a3d867806ca5c15b6c920819795396cfd9a09f9c9b652d30e6558c 013bc3c8a614ed3ae24501fb2639e66ac81982fef2ef13b572b1576fd1baac1962149066c400ab8a7500ca6ad62aa3524f6b2ff82e317a7a9c155c6752428829
	// 1000 05782b6ac64fb46f688af04b4a5ae13aaa1615bb05d5823b3d3d0ba45256c227 8dca9ad5aab8de00e7c18fea38fbaf55969685b15f6c394bae46962a1329d255c5beaf26ab25874d7dacc966c979618968868654b321a971666a79175afb7649
	// big fd440b4bc20ac8d89bb288479f38a33aabfd67813a859e844466eab5733c2e1d
	// big 987d75c58cf6f4b7cd9774cba792daeab271741827b4fda989e369aad683a3c888238ecc8072b50f1f52bd64956c4973
}

func ExampleSumSHAKE256() {
	data := []byte("These pretzels are making me thirsty.")
	fmt.Printf("%x\n", sha3.SumSHAKE128(data, 16))
	fmt.Printf("%x\n", sha3.SumSHAKE128(data, 200))
	fmt.Printf("%x\n", sha3.SumSHAKE256(data, 32))
	fmt.Printf("%x\n", sha3.SumSHAKE256([]byte{}, 64))
	fmt.Println(len(sha3.SumSHAKE256(data, 1000)))
	// Output:
	// f528ca1b3fc9df979b75effadf377e45
	// f528ca1b3fc9df979b75effadf377e458e83aadf74ece310bd5c10c76b08d479c48f398a5bc3785487e8d5832955f6ffed1a5bb9530fa31ccab1124ee0871c74e683ba2bac92ecd16f3b99db81f5edd837a19e873e066f444b31be6d81579258243f4c9d5c32c2d122330c802308a42ea3a2abe89e1a8c4b7054e519675dfb381ca73f1e2bbd052888377e7096551947c55f465098028971efafbac545c7d21f3cea7077f3792abb2274af209308b96b81c67a6d7d6589e4badfc0ab97e13aced5dcb6730d440e4a
	// 13ae50dcbcee000c537e4ba705e195aee65f2aaee4176cd07b0acf999c3ed4bc
	// 46b9dd2b0ba88d13233b3feb743eeb243fcd52ea62b81b82b50c27646ed5762fd75dc4ddd8c0f200cb05019d67b592f6fc821c49479ab48640292eacb3b7c4be
	// 1000
}

func try(h *sha3.SHA3) {
	h.Write([]byte("The fog is getting thicker!"))
	h.Write([]byte("And Leon's getting laaarger!"))
	fmt.Printf("%d %d %x\n", h.Size(), h.BlockSize(), h.Sum(nil))
	fmt.Printf("%x\n", h.Sum([]byte{1, 2, 3}))
	h.Reset()
	fmt.Printf("%x\n", h.Sum(nil))
}

func ExampleNew256() {
	h224 := sha3.New224()
	try(&*h224)
	h256 := sha3.New256()
	try(&*h256)
	h384 := sha3.New384()
	try(&*h384)
	h512 := sha3.New512()
	try(&*h512)
	// The zero value is SHA3-256.
	var z sha3.SHA3
	z.Write([]byte("abc"))
	fmt.Printf("%d %d %x\n", z.Size(), z.BlockSize(), z.Sum(nil))
	// Writes of every size give the same digest as one Write.
	big := bigData()
	h := sha3.New512()
	for _, step := range []int{1, 7, 8, 72, 100, 4096} {
		h.Reset()
		for i := 0; i < 10000; i += step {
			end := i + step
			if end > 10000 {
				end = 10000
			}
			h.Write(big[i:end])
		}
		fmt.Printf("%d %x\n", step, h.Sum(nil))
	}
	// Output:
	// 28 144 97c08788dc614fd8166fcb6f681dbbd84f8148661c33cf2c3b27176a
	// 01020397c08788dc614fd8166fcb6f681dbbd84f8148661c33cf2c3b27176a
	// 6b4e03423667dbb73b6e15454f0eb1abd4597f9a1b078e3f5b5a6bc7
	// 32 136 3ae389436485371e9db501a87243c431617c3af2e20a1aa1ae73b9e058ac283a
	// 0102033ae389436485371e9db501a87243c431617c3af2e20a1aa1ae73b9e058ac283a
	// a7ffc6f8bf1ed76651c14756a061d662f580ff4de43b49fa82d80a4b80f8434a
	// 48 104 7d82e4203cbb1d759f9187f7d47cec5ffa78d21e14cda7b9f099e6c4589ce4e891617ab04084fe117fd71012bcd89aa4
	// 0102037d82e4203cbb1d759f9187f7d47cec5ffa78d21e14cda7b9f099e6c4589ce4e891617ab04084fe117fd71012bcd89aa4
	// 0c63a75b845e4f7d01107d852e4c2485c51a50aaaa94fc61995e71bbee983a2ac3713831264adb47fb6bd1e058d5f004
	// 64 72 a3f24a9385b72045b9be67f9de9f3c46d770f720c586722fc8a3c440c89afe214b22d8b5b2f76b268dd8b324268ab826f780639822cb191132b75cd4235426c8
	// 010203a3f24a9385b72045b9be67f9de9f3c46d770f720c586722fc8a3c440c89afe214b22d8b5b2f76b268dd8b324268ab826f780639822cb191132b75cd4235426c8
	// a69f73cca23a9ac5c8b567dc185a756e97c982164fe25859e0d1dcc1475c80a615b2123af1f5f94c11e3e9402c3ac558f500199d95b6d3e301758586281dcd26
	// 32 136 3a985da74fe225b2045c172d6bd390bd855f086e3e9d525b46bfe24511431532
	// 1 c4b0975626f4bd77899fb935a4b61cfb43ccb23b42eb75b8cc365386b7bd7ab02af8ecd08887a06266bb80dbdfeff27691ecfea3e1a7b9e9070e9023e32a2671
	// 7 c4b0975626f4bd77899fb935a4b61cfb43ccb23b42eb75b8cc365386b7bd7ab02af8ecd08887a06266bb80dbdfeff27691ecfea3e1a7b9e9070e9023e32a2671
	// 8 c4b0975626f4bd77899fb935a4b61cfb43ccb23b42eb75b8cc365386b7bd7ab02af8ecd08887a06266bb80dbdfeff27691ecfea3e1a7b9e9070e9023e32a2671
	// 72 c4b0975626f4bd77899fb935a4b61cfb43ccb23b42eb75b8cc365386b7bd7ab02af8ecd08887a06266bb80dbdfeff27691ecfea3e1a7b9e9070e9023e32a2671
	// 100 c4b0975626f4bd77899fb935a4b61cfb43ccb23b42eb75b8cc365386b7bd7ab02af8ecd08887a06266bb80dbdfeff27691ecfea3e1a7b9e9070e9023e32a2671
	// 4096 c4b0975626f4bd77899fb935a4b61cfb43ccb23b42eb75b8cc365386b7bd7ab02af8ecd08887a06266bb80dbdfeff27691ecfea3e1a7b9e9070e9023e32a2671
}

func ExampleSHA3_MarshalBinary() {
	h := sha3.New256()
	h.Write([]byte("hello, "))
	state, err := h.MarshalBinary()
	fmt.Println(len(state), err, state[:5])
	app, _ := h.AppendBinary([]byte{7})
	//goc: app, _ := h.AppendBinary(Vec[byte]{7})
	fmt.Println(len(app), app[0], app[1:5])

	g := sha3.New256()
	fmt.Println(g.UnmarshalBinary(state[:]))
	g.Write([]byte("world"))
	h.Write([]byte("world"))
	fmt.Printf("%x\n%x\n", g.Sum(nil), h.Sum(nil))
	fmt.Println(sha3.New512().UnmarshalBinary(state[:]))
	fmt.Println(g.UnmarshalBinary(state[:10]))

	c, err := h.Clone()
	fmt.Println(err)
	c.Write([]byte("!"))
	fmt.Printf("%x\n%x\n", c.Sum(nil), h.Sum(nil))
	// Output:
	// 207 <nil> [115 104 97 8 136]
	// 208 7 [115 104 97 8]
	// <nil>
	// bfb3959527d7a3f2f09def2f6915452d55a8f122df9e164d6f31c7fcf6093e14
	// bfb3959527d7a3f2f09def2f6915452d55a8f122df9e164d6f31c7fcf6093e14
	// sha3: invalid hash state function
	// sha3: invalid hash state
	// <nil>
	// 4749564490fe0448deeddf7a0dfcab6cdd6f01385a47475debcaddfce09fe98e
	// bfb3959527d7a3f2f09def2f6915452d55a8f122df9e164d6f31c7fcf6093e14
}

func ExampleSHAKE() {
	s := sha3.NewSHAKE128()
	s.Write([]byte("The fog is getting thicker!"))
	out := make([]byte, 20)
	s.Read(out[:])
	fmt.Printf("%x\n", out)
	s.Read(out[:])
	fmt.Printf("%x\n", out)
	big := make([]byte, 500)
	s.Read(big[:])
	fmt.Printf("%x\n", big[480:])
	fmt.Println(s.BlockSize())
	s.Reset()
	s.Write([]byte("The fog is getting thicker!"))
	s.Read(out[:])
	fmt.Printf("%x\n", out)

	t := sha3.NewSHAKE256()
	t.Write([]byte("abc"))
	t.Read(out[:])
	fmt.Printf("%d %x\n", t.BlockSize(), out)

	var z sha3.SHAKE
	z.Write([]byte("abc"))
	z.Read(out[:])
	fmt.Printf("%d %x\n", z.BlockSize(), out)
	// Output:
	// d6a4ef4915cf027faa632d0c32d8ae0414b6f61c
	// 6a21b6194f10b37fa22b27083e78b62249cfde5c
	// 53fd59739e7d08e7c62cdb1ea665c4e570573208
	// 168
	// d6a4ef4915cf027faa632d0c32d8ae0414b6f61c
	// 136 483366601360a8771c6863080cc4114d8db44530
	// 136 483366601360a8771c6863080cc4114d8db44530
}

func ExampleNewCSHAKE256() {
	out := make([]byte, 32)
	c := sha3.NewCSHAKE128([]byte("N"), []byte("Email Signature"))
	c.Write([]byte("abc"))
	c.Read(out[:])
	fmt.Printf("%d %x\n", c.BlockSize(), out)
	c.Reset()
	c.Write([]byte("abc"))
	c.Read(out[:])
	fmt.Printf("%x\n", out)

	d := sha3.NewCSHAKE256([]byte(""), []byte("Email Signature"))
	d.Write([]byte("abc"))
	d.Read(out[:])
	fmt.Printf("%d %x\n", d.BlockSize(), out)

	// Empty N and S: plain SHAKE.
	e := sha3.NewCSHAKE256([]byte{}, []byte{})
	e.Write([]byte("abc"))
	e.Read(out[:])
	fmt.Printf("%x\n", out)
	f := sha3.NewCSHAKE128([]byte{}, []byte{})
	f.Write([]byte("abc"))
	f.Read(out[:])
	fmt.Printf("%x\n", out)
	// Output:
	// 168 c1045feb774729e552b32879216024a243a454f5cf23cbb5a76c592a37b008cd
	// c1045feb774729e552b32879216024a243a454f5cf23cbb5a76c592a37b008cd
	// 136 5582a53550e5a311b65d012336439a011df1185437766283adb2bc7d73ad0d80
	// 483366601360a8771c6863080cc4114d8db44530f8f1e1ee4f94ea37e78b5739
	// 5881092dd818bf5cf8a3ddb793fbcba74097d5c526a6d35f97b83351940f2cc8
}

func ExampleSHAKE_MarshalBinary() {
	c := sha3.NewCSHAKE256([]byte("N"), []byte("S"))
	c.Write([]byte("partial"))
	state, err := c.MarshalBinary()
	fmt.Println(len(state), err, state[:5])
	fmt.Println(state[len(state)-6:])
	app, _ := c.AppendBinary([]byte{7})
	//goc: app, _ := c.AppendBinary(Vec[byte]{7})
	fmt.Println(len(app), app[0])

	d := sha3.NewCSHAKE256([]byte("N"), []byte("S"))
	fmt.Println(d.UnmarshalBinary(state[:]))
	out1 := make([]byte, 16)
	out2 := make([]byte, 16)
	c.Write([]byte(" input"))
	d.Write([]byte(" input"))
	c.Read(out1[:])
	d.Read(out2[:])
	fmt.Printf("%x\n%x\n", out1, out2)
	d.Reset()
	d.Write([]byte("partial input"))
	d.Read(out2[:])
	fmt.Printf("%x\n", out2)
	fmt.Println(sha3.NewSHAKE128().UnmarshalBinary(state[:]))
	fmt.Println(d.UnmarshalBinary(state[:20]))

	// State after squeezing.
	s := sha3.NewSHAKE128()
	s.Write([]byte("x"))
	s.Read(out1[:])
	st2, _ := s.MarshalBinary()
	u := sha3.NewSHAKE128()
	fmt.Println(u.UnmarshalBinary(st2[:]), len(st2), st2[len(st2)-2:])
	s.Read(out1[:])
	u.Read(out2[:])
	fmt.Printf("%x\n%x\n", out1, out2)
	// Output:
	// 213 <nil> [115 104 97 10 136]
	// [1 8 78 1 8 83]
	// 214 7
	// <nil>
	// 30a6886a4e9fe2c566d4e3f84f028f58
	// 30a6886a4e9fe2c566d4e3f84f028f58
	// 30a6886a4e9fe2c566d4e3f84f028f58
	// sha3: invalid hash state identifier
	// sha3: invalid hash state
	// <nil> 207 [16 1]
	// e2f3862d48a41ef841e4d6486af49972
	// e2f3862d48a41ef841e4d6486af49972
}

var sink byte

func BenchmarkSum256_1M(b *testing.B) {
	big := bigData()
	b.SetBytes(1 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := sha3.Sum256(big[:])
		sink += s[0]
	}
}

func BenchmarkSHAKE128_1M(b *testing.B) {
	big := bigData()
	out := make([]byte, 32)
	b.SetBytes(1 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := sha3.NewSHAKE128()
		s.Write(big[:])
		s.Read(out[:])
		sink += out[0]
	}
}
