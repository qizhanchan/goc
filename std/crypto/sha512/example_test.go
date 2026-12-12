package sha512_test

import (
	"crypto/sha512"
	"fmt"
	"hash"
	"testing"
)

func bigData() []byte {
	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	return big
}

func show(h hash.Hash) {
	fmt.Println(h.Size(), h.BlockSize())
}

func ExampleSum512() {
	fmt.Printf("%x\n", sha512.Sum512([]byte("These pretzels are making me thirsty.")))
	fmt.Printf("%x\n", sha512.Sum512([]byte{}))
	fmt.Printf("%x\n", sha512.Sum512([]byte("The quick brown fox jumps over the lazy dog")))
	var long [1000]byte
	for i := 0; i < len(long); i++ {
		long[i] = 'a' + byte(i%26)
	}
	for _, n := range []int{0, 1, 119, 120, 127, 128, 129, 247, 248, 1000} {
		fmt.Printf("%d %x\n", n, sha512.Sum512(long[:n]))
	}
	big := bigData()
	fmt.Printf("big %x\n", sha512.Sum512(big[:]))
	// Output:
	// c2db05e41d963524d2af33a5fe5402b0f629ea6e39f785e8efc8de653270f2668ce6b02dbf2a658f72a1ebe8099de8e2fb00e330972f0eb550ee7484a11433fa
	// cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e
	// 07e547d9586f6a73f73fbac0435ed76951218fb7d0c8d788a309d785436bbb642e93a252a954f23912547d1e8a3b5ed6e1bfd7097821233fa0538f3db854fee6
	// 0 cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e
	// 1 1f40fc92da241694750979ee6cf582f2d5d7d28e18335de05abc54d0560e0f5302860c652bf08d560252aa5e74210546f369fbbbce8c12cfc7957b2652fe9a75
	// 119 c410b6871650695997a0ec625682bf57d02ffde3cff7908f7f63f96d251cb999921bc2e383613917106cb2ecc79d558e8e28c00e0b033b8f8ffb07cf93ae05d4
	// 120 483c0e06c4477e4b8abeb357a53037a545640fb9b489141731a7bd1d7380c27bf4a26536ee36f518c670cef4d0447dd9073fc5a45ab1a827e5b4de5831c6f91f
	// 127 c6ce82cb15c8d7040ef3704b1cb161ae3a7f0ac430433e6d52e3f37bf561271bfd014328660d29ee733a9f7f178671390eb0f80231603c8360246753e6406b8d
	// 128 217d3d9c0952c3e4907f06d4fbf34460ee852c6af591b07c2fa1c5e16455836374c95ae33e184227913f8a2e227e3bbd5187ce57aa1bad11a80f622412eb0884
	// 129 18d5a20f40cd7903e625ac1e4fc10971fb3bd6cecb12a684f7600975340649eebccd11cc97fe9e36bbcb3ae75d6d7a0dc2e60e0022c579e87c3ee2e3ffaf65cc
	// 247 26a5f050d6b66749e369b663406b81e4fd19dfe01c7c88baf2c16607ade997c69f607c93e0d08bc7a4e51e1460688175cf44f5497357532fed25b86e335f839d
	// 248 ea10ff2e9926acad2232b2924c746cbcebc3fc20358dae58a759f248e0238076fdc9e0d1943eec4010c0863c0ce7dd7091871a0b5676217de4bca1e25d28b7a6
	// 1000 c6017363f579f50a015ce5e21b966a94ecd72a32f624b648263b891df07a2780533400778bd6a71a3507733ddfc4a81454a17859cf4f68571fbaeb73bd70b09d
	// big 1709eef4e816bbd77bf99953c0abbff3b4a93e5205dee71694dbe0176027e951319194b285eba4e27d7d9959300f47d23ecd0dfbfeddf6efdfe01bbf69f28665
}

func ExampleSum384() {
	fmt.Printf("%x\n", sha512.Sum384([]byte("These pretzels are making me thirsty.")))
	fmt.Printf("%x\n", sha512.Sum384([]byte{}))
	fmt.Printf("%x\n", sha512.Sum384([]byte("The quick brown fox jumps over the lazy dog")))
	var long [1000]byte
	for i := 0; i < len(long); i++ {
		long[i] = 'a' + byte(i%26)
	}
	for _, n := range []int{0, 1, 119, 120, 127, 128, 129, 247, 248, 1000} {
		fmt.Printf("%d %x\n", n, sha512.Sum384(long[:n]))
	}
	big := bigData()
	fmt.Printf("big %x\n", sha512.Sum384(big[:]))
	// Output:
	// da13ae04a4ac17f168be581db27c45d8259fa0d269b295f5bb060fc4d5472366534b3434394633e6b00f1b12954572d2
	// 38b060a751ac96384cd9327eb1b1e36a21fdb71114be07434c0cc7bf63f6e1da274edebfe76f65fbd51ad2f14898b95b
	// ca737f1014a48f4c0b6dd43cb177b0afd9e5169367544c494011e3317dbf9a509cb1e5dc1e85a941bbee3d7f2afbc9b1
	// 0 38b060a751ac96384cd9327eb1b1e36a21fdb71114be07434c0cc7bf63f6e1da274edebfe76f65fbd51ad2f14898b95b
	// 1 54a59b9f22b0b80880d8427e548b7c23abd873486e1f035dce9cd697e85175033caa88e6d57bc35efae0b5afd3145f31
	// 119 8f5dac30b1d7e1ada1ee7e7b8566eb9106ebc45889109ba740ce13fb37edcdb27f69e1c487f6c4f991d971fe8f36771d
	// 120 5fb54ffefee23abc81bd160fceed81582d54cdf0b47377c4a215cb1f5a87258d1d7b2dc0c09c77d7c01808f6bbb3fc9a
	// 127 fb908cfc02679017ab44a8e1008dec239ea36a381a5c7a75bc6d64f70df306f7df0fcf94cd62a45a15685b5bb93c70d7
	// 128 674b2e80ff8d94008de7409c7b1f878f9fae3a0a6dae2f982cca7e3aaef91bf325d3eb568263a2e1e6856ac75070062a
	// 129 797d56268a2849f4c8fba0f620f1d3dcc94d16b14243d5aae0015c39aa51c13fc455653ec13926cd91393ca42b44709c
	// 247 017900da3019269a5d706088e759006dd19ae847428a236b79cd056e5ae79c7484b741df75d2c4d799bc5ad1264fe476
	// 248 6239bd12b2f9625bcb985baebe430f87a8265d7b0c03bb83aea34355e6e7fc42d65e42707b6784e62fb1e26f89bc4cbc
	// 1000 8c7a911d5555a45b1a1ffac92be72815d6b681645ce5d511e77ab119940a9d9c1876d5fc6dd38f7c2b44813fd0203276
	// big fea5129121e51105485c1d4d5d34faf4e14d9ee8952697c323272391b31ae6e5b7d9ef811baa31915dfb06deb8c39b87
}

func Example_sum512x224() {
	fmt.Printf("%x\n", sha512.Sum512_224([]byte("These pretzels are making me thirsty.")))
	fmt.Printf("%x\n", sha512.Sum512_224([]byte{}))
	fmt.Printf("%x\n", sha512.Sum512_224([]byte("The quick brown fox jumps over the lazy dog")))
	var long [1000]byte
	for i := 0; i < len(long); i++ {
		long[i] = 'a' + byte(i%26)
	}
	for _, n := range []int{0, 1, 119, 120, 127, 128, 129, 247, 248, 1000} {
		fmt.Printf("%d %x\n", n, sha512.Sum512_224(long[:n]))
	}
	big := bigData()
	fmt.Printf("big %x\n", sha512.Sum512_224(big[:]))
	// Output:
	// 8d511d92c740c20be09fd4ffb16bf643502eddad26350919808aae0f
	// 6ed0dd02806fa89e25de060c19d3ac86cabb87d6a0ddd05c333b84f4
	// 944cd2847fb54558d4775db0485a50003111c8e5daa63fe722c6aa37
	// 0 6ed0dd02806fa89e25de060c19d3ac86cabb87d6a0ddd05c333b84f4
	// 1 d5cdb9ccc769a5121d4175f2bfdd13d6310e0d3d361ea75d82108327
	// 119 dd1cb5f63f9dec47e0f73beb879e064df8c2f3a8f0c854d748368ccf
	// 120 f41d5ed4b427d5065f91a7de9a97fad47fb220f68f41f901568cbdb9
	// 127 3ddcb8d008a641b1406e10ee1e9dc856d7be491f866a849f0ed02c61
	// 128 1f98c07fc7bef8ed756a9bfe2c4fd75fd130c69364077d992c58d8e8
	// 129 c866ae3f25f42efb3b9d26746dfc443967b4820759abdedef8eebd80
	// 247 cb1ca08b539790c8aee5f0ee8d81aff61ff2ac517c2c5f0982863add
	// 248 142cf6f66aafae914890eb51269860a618cea982ec7865f1fe23df5d
	// 1000 2f741faa465bba7b84ff0a0f9af3e9315b25083c3fd6fb3e27782ded
	// big e334ebffeb0c59939711934e682dcaef06342ff661f5d9c1af44b9f3
}

func Example_sum512x256() {
	fmt.Printf("%x\n", sha512.Sum512_256([]byte("These pretzels are making me thirsty.")))
	fmt.Printf("%x\n", sha512.Sum512_256([]byte{}))
	fmt.Printf("%x\n", sha512.Sum512_256([]byte("The quick brown fox jumps over the lazy dog")))
	var long [1000]byte
	for i := 0; i < len(long); i++ {
		long[i] = 'a' + byte(i%26)
	}
	for _, n := range []int{0, 1, 119, 120, 127, 128, 129, 247, 248, 1000} {
		fmt.Printf("%d %x\n", n, sha512.Sum512_256(long[:n]))
	}
	big := bigData()
	fmt.Printf("big %x\n", sha512.Sum512_256(big[:]))
	// Output:
	// 00143111fe09dd965f0fd125b35edce386fddd7196d66db334080189808083bc
	// c672b8d1ef56ed28ab87c3622c5114069bdd3ad7b8f9737498d0c01ecef0967a
	// dd9d67b371519c339ed8dbd25af90e976a1eeefd4ad3d889005e532fc5bef04d
	// 0 c672b8d1ef56ed28ab87c3622c5114069bdd3ad7b8f9737498d0c01ecef0967a
	// 1 455e518824bc0601f9fb858ff5c37d417d67c2f8e0df2babe4808858aea830f8
	// 119 bb1008e640f74534158b8ffd6f25df0652a3fd0105e1048309e45a5a6ed00c74
	// 120 860dc33e6ba800fa17ec35e381b6875c5ddbd89c41e9f0e7f6f63fc357a26bab
	// 127 5d92312a28a0b793b3f8f5e43a2e97e8513391538177ad17c9a9069de090db9e
	// 128 8e7b3f63a5dc33e4dd50624c720426ed3d184cda38afa86bf4449a054d09fe24
	// 129 4c35635ae147bd8239e2e9016b59faf18ed55d11e855c2295fce023adb71b397
	// 247 212440ceadac95c0cf52ae003450af33ba852119c423364a8d0eaef8e2f36db3
	// 248 e63533e3706737a9843a017584975b63b0da6441ee4a79ef56f59d7e7ef5ffb7
	// 1000 a95139bc0e40401f633eea005a320a909047611fbfb043707f9d44133eee667b
	// big 2effa4841c53542255caeedbc33593c26c581952cea5495dc4c85b57206b0850
}

func ExampleNew() {
	h := sha512.New()
	h.Write([]byte("The fog is getting thicker!"))
	h.Write([]byte("And Leon's getting laaarger!"))
	fmt.Printf("%x\n", h.Sum(nil))
	fmt.Printf("%x\n", h.Sum([]byte{1, 2, 3}))
	show(h)
	h.Reset()
	fmt.Printf("%x\n", h.Sum(nil))
	// Writes of every size give the same digest as one Write.
	big := bigData()
	for _, step := range []int{1, 7, 128, 100, 4096} {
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
	// ebb604750569872995bf90da4aca6ebac4ee61818a826f8028ea0551acb7c893258704370b6bca2ee986594f21b90a8e7f8d33357532137ed59bfddab8c93f07
	// 010203ebb604750569872995bf90da4aca6ebac4ee61818a826f8028ea0551acb7c893258704370b6bca2ee986594f21b90a8e7f8d33357532137ed59bfddab8c93f07
	// 64 128
	// cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e
	// 1 d6292bb56cf31bcf325d61be70177dd5007cf436cda5396d2d1e7d219d0c0bc19668d29d30c9b417390a7d643e0ced35e2ef6126cd0d143a98885c6918e4c8ab
	// 7 d6292bb56cf31bcf325d61be70177dd5007cf436cda5396d2d1e7d219d0c0bc19668d29d30c9b417390a7d643e0ced35e2ef6126cd0d143a98885c6918e4c8ab
	// 128 d6292bb56cf31bcf325d61be70177dd5007cf436cda5396d2d1e7d219d0c0bc19668d29d30c9b417390a7d643e0ced35e2ef6126cd0d143a98885c6918e4c8ab
	// 100 d6292bb56cf31bcf325d61be70177dd5007cf436cda5396d2d1e7d219d0c0bc19668d29d30c9b417390a7d643e0ced35e2ef6126cd0d143a98885c6918e4c8ab
	// 4096 d6292bb56cf31bcf325d61be70177dd5007cf436cda5396d2d1e7d219d0c0bc19668d29d30c9b417390a7d643e0ced35e2ef6126cd0d143a98885c6918e4c8ab
}

func ExampleNew384() {
	h := sha512.New384()
	h.Write([]byte("The fog is getting thicker!"))
	h.Write([]byte("And Leon's getting laaarger!"))
	fmt.Printf("%x\n", h.Sum(nil))
	fmt.Printf("%x\n", h.Sum([]byte{1, 2, 3}))
	show(h)
	h.Reset()
	fmt.Printf("%x\n", h.Sum(nil))
	// Writes of every size give the same digest as one Write.
	big := bigData()
	for _, step := range []int{1, 7, 128, 100, 4096} {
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
	// a894c22ccedd1ac8318d6e40501af71c4043ce2f001e8140f98049c0c062a237f0007d9e6fa6944d432724653c09ff9c
	// 010203a894c22ccedd1ac8318d6e40501af71c4043ce2f001e8140f98049c0c062a237f0007d9e6fa6944d432724653c09ff9c
	// 48 128
	// 38b060a751ac96384cd9327eb1b1e36a21fdb71114be07434c0cc7bf63f6e1da274edebfe76f65fbd51ad2f14898b95b
	// 1 be68ee47ae27ff8a7d8d67ccb63df77095d6634c564f80b9aa92cda39ad729c4fd278a3354487f0e331bb6526cb794a0
	// 7 be68ee47ae27ff8a7d8d67ccb63df77095d6634c564f80b9aa92cda39ad729c4fd278a3354487f0e331bb6526cb794a0
	// 128 be68ee47ae27ff8a7d8d67ccb63df77095d6634c564f80b9aa92cda39ad729c4fd278a3354487f0e331bb6526cb794a0
	// 100 be68ee47ae27ff8a7d8d67ccb63df77095d6634c564f80b9aa92cda39ad729c4fd278a3354487f0e331bb6526cb794a0
	// 4096 be68ee47ae27ff8a7d8d67ccb63df77095d6634c564f80b9aa92cda39ad729c4fd278a3354487f0e331bb6526cb794a0
}

func Example_new512x224() {
	h := sha512.New512_224()
	h.Write([]byte("The fog is getting thicker!"))
	h.Write([]byte("And Leon's getting laaarger!"))
	fmt.Printf("%x\n", h.Sum(nil))
	fmt.Printf("%x\n", h.Sum([]byte{1, 2, 3}))
	show(h)
	h.Reset()
	fmt.Printf("%x\n", h.Sum(nil))
	// Writes of every size give the same digest as one Write.
	big := bigData()
	for _, step := range []int{1, 7, 128, 100, 4096} {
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
	// 7f50c4f9e66cdbf23c7a107c5c732f88fa735cb0f771e1b8f8d9bb42
	// 0102037f50c4f9e66cdbf23c7a107c5c732f88fa735cb0f771e1b8f8d9bb42
	// 28 128
	// 6ed0dd02806fa89e25de060c19d3ac86cabb87d6a0ddd05c333b84f4
	// 1 8cc4da923abae58c7cdd0ae29767ebefbdda010b5b6bc20a5bf022bd
	// 7 8cc4da923abae58c7cdd0ae29767ebefbdda010b5b6bc20a5bf022bd
	// 128 8cc4da923abae58c7cdd0ae29767ebefbdda010b5b6bc20a5bf022bd
	// 100 8cc4da923abae58c7cdd0ae29767ebefbdda010b5b6bc20a5bf022bd
	// 4096 8cc4da923abae58c7cdd0ae29767ebefbdda010b5b6bc20a5bf022bd
}

func Example_new512x256() {
	h := sha512.New512_256()
	h.Write([]byte("The fog is getting thicker!"))
	h.Write([]byte("And Leon's getting laaarger!"))
	fmt.Printf("%x\n", h.Sum(nil))
	fmt.Printf("%x\n", h.Sum([]byte{1, 2, 3}))
	show(h)
	h.Reset()
	fmt.Printf("%x\n", h.Sum(nil))
	// Writes of every size give the same digest as one Write.
	big := bigData()
	for _, step := range []int{1, 7, 128, 100, 4096} {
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
	// 231efc72f74e1b5e70432777bed73bd8a1d41a78f83698022545f6fe57d88e84
	// 010203231efc72f74e1b5e70432777bed73bd8a1d41a78f83698022545f6fe57d88e84
	// 32 128
	// c672b8d1ef56ed28ab87c3622c5114069bdd3ad7b8f9737498d0c01ecef0967a
	// 1 7f2c2ca20d24ba417188da80888d1b8cc9ce041457f988fd44d36b37f903388e
	// 7 7f2c2ca20d24ba417188da80888d1b8cc9ce041457f988fd44d36b37f903388e
	// 128 7f2c2ca20d24ba417188da80888d1b8cc9ce041457f988fd44d36b37f903388e
	// 100 7f2c2ca20d24ba417188da80888d1b8cc9ce041457f988fd44d36b37f903388e
	// 4096 7f2c2ca20d24ba417188da80888d1b8cc9ce041457f988fd44d36b37f903388e
}

func Example_constants() {
	fmt.Println(sha512.Size, sha512.Size224, sha512.Size256, sha512.Size384, sha512.BlockSize)
	// Output:
	// 64 28 32 48 128
}

var sink byte

func BenchmarkSum5121M(b *testing.B) {
	big := bigData()
	b.SetBytes(1 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := sha512.Sum512(big[:])
		sink += s[0]
	}
}

func BenchmarkSum3841M(b *testing.B) {
	big := bigData()
	b.SetBytes(1 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := sha512.Sum384(big[:])
		sink += s[0]
	}
}

func BenchmarkSum512_2241M(b *testing.B) {
	big := bigData()
	b.SetBytes(1 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := sha512.Sum512_224(big[:])
		sink += s[0]
	}
}

func BenchmarkSum512_2561M(b *testing.B) {
	big := bigData()
	b.SetBytes(1 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := sha512.Sum512_256(big[:])
		sink += s[0]
	}
}
