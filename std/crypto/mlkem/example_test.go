package mlkem_test

import (
	"crypto"
	"crypto/mlkem"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
)

var _ crypto.Hash
var _ = sha256.Sum256

// Ciphertexts made by Go's mlkemtest.Encapsulate768/1024 for the keys of
// seed 00 01 ... 3f, with randomness a0 a1 ... bf.
const (
	ct768  = "de8df69f8b171cf4f73b67350bd6aa88161a924c52e502119f637c1e2d6186addfcb326f135e60995450a4583ba4ed8fd88d936bca4794610d9e1a4777fa8686f7a8185e99394ad3d804f9200b09c899405b6ed2c913ead319b8a0125bbc28c7f6a2332fba6287197a2a594d76f95e0575b6f2800c0ae71e55954318994896f3e65f03bfda5e05616d2785c0bc51dca5a5107ee2e6bd534fc9cd61825bbab03aa7364270fe2f2d76502977d86505d038d69c04a31e0427fce1f35c0d3ea7029e64043d4d9c285d0c17a7de9b7811c9fcb7ae5c60096c837a530d156e653fe85cd52b976406e0a47876b7bc1d168b5cc6a78b8125d2a3f1870ae29f6e1c7aa1e3b87fc4147b5feb5c09bb52098db3cf62c5a2131dbab63a5593df6d7fc06f628eedc6fba9d47abaad74f0a44d18fd2f677566eee2792fa4e864cbef906985a72ffbdc0fb52cd57d37c5fb7ae822472264ad9022d1c4ab60e45f6781d126211069bb4211314f4a0f96ca5fd4b5f410730c81abd1e94ddd5f0ae35b7a186dcb9d7ef54d7919b1e020067fc090d26b84f771c702787684e2840c3b987f44084477466368528f81cb4fae33d859b7eacf4cb535bac262ff6997a43ca9f65ce8d113ebbbd07fb351622341249591fed826e3e2b24759d73c4a5519a668710e3884f333a0f61819e5e3421f1b16933155cc8c97126c00587884a4127eaf96cfeca419d7ac349adfb2ecbea3acb9891173053353dca653ef5d1c6c4fbaaf59465994320955fe6b86595fb403d002b411f8d0ec716f1a8e304b2b0dd3957aaafdc677b68af63b62a81aa87e68c19d50ecfff54fd645e664a28575187b010622b5dd2df19683ab7b46c90db15eaf6be38135bc17c08f6cc4a4dfddd1cc8b06b01099e44995caea4f2581655a550801665067fd46fa0f54055b5818a19cc9137cb3cc46297a30e0df511180430ae934c23caa1bd71b0e7339a17b88884ec3e03d4eded1c63246d0c754961ff2eaa5deecbeff8cf871fb496e355ad0b240a7b97e3e04996f0fb7dc4b45bf1789190530b4845b212ab20117cd2c5c141990d4212c07778c09b3c336ed05adb2f32f48cfdfb6a3181a917c2d278f4da58ba9465d4ae24e91faf37ca85409a502f997e0f14833967c78b6eb9412a4f9ae8a04b9453aad899f4e783ee5f06e7b22cf40e998ddabf49739678393e3d1138b9c30ff3d61bcb118ff16fc291219f3b011750e3dad8fe651b90d02b857bb46382e86b3d3239fbb1a9214b975807d688867e9011dc016640f63184cc39a5ac18728c429323121b57d18132f5cafd25bb4976ddaec033357d35a88d613f4653b2621db5aabfe70121dac232d980dc38acb93e7abb5d4fae0cd054a6229efa11700bd9f5750874cdec31e35bcc665dc0ef15eb893435a512165feb08b6b45d187406165532d3ca2dac022015c994eee652fe348469e0e3929e79ffca8c280de63e51a1e7f380f4bfa513608a1e2ec0084570bc8df620d8c5d665a355632d8f79b7b1e951ed2755626ac1151"
	ct1024 = "a92479dfaaab620558131ace92d73306737fe461286e40c4cd9fb9e3bd096cc44a8c95dd56a2533f658032d7e0194e7215f7c8e0a8348899623b00016cd92c4c9dc3a6b58a54b2b39791d5a34cb07a0f59c2b6de8dcbfe5db995be8f94a64218ed315e3f6f97812a951c606127bd3f2d9fa5f69f95511cbbd464104e33fa2c194cad30c4592c0c2b4685475b999530eb605f1632ac8bd585a10d1077e5e4c9251b4743ebeca6773fa6bcc0374d9ea4554a720b3804733ec9ce038885eea337bfe2ffaa4038bb0477b3483ada87d2a28134140bf24b0c2ffe5b41e1bd4c025dbb38e8abfb59f526dd88ac48167c7d531b91c4e5c2bab43728b6a5974e43e989a30dc430b78834f67fe181e8a58379054ba367eed1058f72464cdf3ac5738c725f5ad84102c4eb7bcfb8381df0d6dfc1eb4f0bc2b61b3fdd8e185f173746e63bc03cd1921d5ed8377284d0d1864eb22114e8afad0c7bd112cd2d6e3dc163c13fb53f40d239b254334faae954c92c061d4e421d5fbbffdf4d33b71d743ff3781bafc6578a8a1e0200f77057e5ed45f5baf48188d16de63e9bbf3cfbbe432d27e25faa4ccaf9434f281b993958aeb9fd109d8d57604318655f64e8a91682a0ba231ccaefd6d500c3e78657f9dc46e74ef6705f33340e589ceb679da6be3a8312222c4f38153337138c7c0f64c112a1e54c1446253f4faa956ab0a88ee230af7e680835fcf67e0c6f6a35b44a265ec2619351a356034f000e56061ebb5361a9cdb6817735b8f24013b56b0239f4bfe10fc05e3f27cd27c55f1e947c0d99be27cf716fcb2638add8fa410b905318cc094bf3def64f2a2970e9b8dcba29793c0bb50c6c9b3a549a2e5184c3a90b7938f0739d351befa57ed3cef00afe87db6a9026792a6ac512c0a2807b10d25aac97eb233cb1cf8d1a0b446ed9c43c30b7853e34fb41969b71af552cd100dff366902a2cc1503106b4606faa67ceb5367da9063abbeb91c7a895cfc0e4f6828037e5127dda9553400da294a0a2c9af9eaf9d6cb3fcc697e6b0ec683446d45f3b76c9b6512752b9fd8c3034250bbf06af613345e4a73d63f51702dcadc9a30b81557eb53f61440d89c1aafbd428e961a98ac43f342cc0e79a97f5749d841d58c060b480534c9b5ad8f93200c35bf957b868fc1440d98d678bac2bc9f46e29db8e1757c63cc4a1b0a2f9679b599fc27d8fdff1287f5d4be37a7ad6186d88f7a9bd0455f3dc873cf189aaaac45d3631ea7ed69fd8d5aef799c8b32581182a52cac768344117039dd8cce0b7e0c43a47f4011513e28ac9346678b06fb5c9eb7e14bd426e6ab8a6733cf8ab232dd89a5394c49502597d9331c7f9e871412867069036c2f8b5151704e7531b38ac88bb4d5eedb1b5f1b027f3a07a908ff05b247381d9253fd0a2006e35ef6b49fdf0595d0280ed100336e6fce9049440231eacb8a880bf59bb875b51a4480763824dbd7830df0374ba477163339588c333fc2ac79a51d25779bd6eca317a9ef6a3eeb96dd123ec4940e35cd7fa973dca0b50f3978c58813d736c842a892c03f4dcfc6920cab37d5b00b10e8e5b112af7ee1588abdd06caed5f237bb5215b1744d3e67252b2b81385e5a53b3bb48a72eb726255bac9e6f5dc9dfd591188a882e13832a5a01460052a73f55175760cdcafb5815a1f04e54581ebae9466a8f2c2939d9e38c0bcda4acb494f0f6388a8ee4b3f81f47a9b0ec71a036806d05e0968e2cd8d5e9ebb2fd6377d46d670cbb52609b4034054b1bca21c0f115e4e0ccdb642749c29b81b7d284352bf74e0d86e8f8bbb21f8e6ccbca5d6ad91417eb633ab26317da20e9ae187e11d4a2b523755f4789a7fc4083ad4ed2241a62bb04d21fcbba199e699130103c2210ab89228a82fe368b66f9712b6f2d32420873bbf4eb2a17eeab7d48cf27fdad0ae5b0c1c7d59342bc4f9f2292a9afccf87d04b671227f8fe7c9faf01e3580c94e6f7694d143e63525f8abeee6c5f2f34ba640e07a558516fc7625632e63b5e509a227223fb7e3aec5ad0e3bfdce71c92ece177edfec9607a10960d49acbaee139891c23384070bb9a894b202cb8b1b2a4b9f52eba0420e867a6fdb8f0a5688c3834f9f07e1c5acc59f5c2c6bc2213a82eac059b7dc297ca975bb46d86176e25d1604df56156ed11ba25b864ddbd627039eb14c0d087c7ea6f3e72cfa0c8472f2e4dff0"
)

func unhex(s string) []byte {
	b, _ := hex.DecodeString(s)
	return b
}

func testSeed() []byte {
	seed := make([]byte, mlkem.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	return seed
}

func digest(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:8])
}

func Example() {
	// Alice generates a new key pair and sends the encapsulation key to Bob.
	dk, err := mlkem.GenerateKey768()
	fmt.Println(err)
	encapsulationKey := dk.EncapsulationKey().Bytes()

	// Bob uses the encapsulation key to encapsulate a shared secret, and sends
	// back the ciphertext to Alice.
	ek, err := mlkem.NewEncapsulationKey768(encapsulationKey)
	fmt.Println(err)
	sharedSecret, ciphertext := ek.Encapsulate()

	// Alice decapsulates the shared secret from the ciphertext.
	sharedSecret2, err := dk.Decapsulate(ciphertext)
	fmt.Println(err, len(sharedSecret), len(ciphertext), len(encapsulationKey), len(dk.Bytes()))
	fmt.Println(hex.EncodeToString(sharedSecret) == hex.EncodeToString(sharedSecret2))
	// Output:
	// <nil>
	// <nil>
	// <nil> 32 1088 1184 64
	// true
}

func ExampleNewDecapsulationKey768() {
	dk, err := mlkem.NewDecapsulationKey768(testSeed())
	fmt.Println(err, hex.EncodeToString(dk.Bytes()) == hex.EncodeToString(testSeed()))
	ek := dk.EncapsulationKey()
	fmt.Println(len(ek.Bytes()), digest(ek.Bytes()))
	fmt.Println(hex.EncodeToString(ek.Bytes()[:32]))

	k, err := dk.Decapsulate(unhex(ct768))
	fmt.Println(hex.EncodeToString(k), err)
	// A corrupted ciphertext gives the implicit-rejection key.
	bad := unhex(ct768)
	bad[5] ^= 1
	k, err = dk.Decapsulate(bad)
	fmt.Println(hex.EncodeToString(k), err)
	_, err = dk.Decapsulate(bad[:100])
	fmt.Println(err)

	_, err = mlkem.NewDecapsulationKey768(testSeed()[:32])
	fmt.Println(err)
	fmt.Println(mlkem.SharedKeySize, mlkem.SeedSize, mlkem.CiphertextSize768, mlkem.EncapsulationKeySize768)
	// Output:
	// <nil> true
	// 1184 0b7934c83125c788
	// 298aa10d423c8dda069d02bc59e6cdf03a096b8b3da4cab9b80ca4a14907672c
	// d4ab9572cd7c68df84854e27a7ddbfc54f89c74cd96d93fa1db660275420153b <nil>
	// b6ddc34cbd9d7a6831dabd9936edb60f5c66abbdc7574968787ee6cea951a8ba <nil>
	// mlkem: invalid ciphertext length
	// mlkem: invalid seed length
	// 32 64 1088 1184
}

func ExampleNewEncapsulationKey768() {
	dk, _ := mlkem.NewDecapsulationKey768(testSeed())
	ek, err := mlkem.NewEncapsulationKey768(dk.EncapsulationKey().Bytes())
	fmt.Println(err, digest(ek.Bytes()))
	k, c := ek.Encapsulate()
	k2, err := dk.Decapsulate(c)
	fmt.Println(len(c), err, hex.EncodeToString(k) == hex.EncodeToString(k2))

	_, err = mlkem.NewEncapsulationKey768(dk.EncapsulationKey().Bytes()[:100])
	fmt.Println(err)
	b := dk.EncapsulationKey().Bytes()
	b[0], b[1] = 0xff, 0xff
	_, err = mlkem.NewEncapsulationKey768(b)
	fmt.Println(err)

	var d crypto.Decapsulator = dk
	e := d.Encapsulator()
	fmt.Println(digest(e.Bytes()))
	k, c = e.Encapsulate()
	k2, _ = d.Decapsulate(c)
	fmt.Println(hex.EncodeToString(k) == hex.EncodeToString(k2))
	// Output:
	// <nil> 0b7934c83125c788
	// 1088 <nil> true
	// mlkem: invalid encapsulation key length
	// mlkem: invalid polynomial encoding
	// 0b7934c83125c788
	// true
}

func ExampleNewDecapsulationKey1024() {
	dk, err := mlkem.NewDecapsulationKey1024(testSeed())
	fmt.Println(err, len(dk.Bytes()))
	ek := dk.EncapsulationKey()
	fmt.Println(len(ek.Bytes()), digest(ek.Bytes()))

	k, err := dk.Decapsulate(unhex(ct1024))
	fmt.Println(hex.EncodeToString(k), err)
	bad := unhex(ct1024)
	bad[1500] ^= 0x80
	k, err = dk.Decapsulate(bad)
	fmt.Println(hex.EncodeToString(k), err)
	_, err = dk.Decapsulate(unhex(ct768))
	fmt.Println(err)

	ek2, err := mlkem.NewEncapsulationKey1024(ek.Bytes())
	fmt.Println(err, digest(ek2.Bytes()))
	k, c := ek2.Encapsulate()
	k2, err := dk.Decapsulate(c)
	fmt.Println(len(c), err, hex.EncodeToString(k) == hex.EncodeToString(k2))
	_, err = mlkem.NewEncapsulationKey1024(ek.Bytes()[1:])
	fmt.Println(err)
	_, err = mlkem.NewDecapsulationKey1024(nil)
	fmt.Println(err)

	var d crypto.Decapsulator = dk
	fmt.Println(digest(d.Encapsulator().Bytes()))
	fmt.Println(mlkem.CiphertextSize1024, mlkem.EncapsulationKeySize1024)
	// Output:
	// <nil> 64
	// 1568 c7b8fa0aa471d5ae
	// eeaeab917518e0187011bc7bd691534c3dbc309c8a0748417cd30caaa579c7cd <nil>
	// c510d5762a1e25f0906fc69f8ac7d438346b2687dfa7645a28b953670a3856fd <nil>
	// mlkem: invalid ciphertext length
	// <nil> c7b8fa0aa471d5ae
	// 1568 <nil> true
	// mlkem: invalid encapsulation key length
	// mlkem: invalid seed length
	// c7b8fa0aa471d5ae
	// 1568 1568
}

func dkSize768(dk *mlkem.DecapsulationKey768) int    { return len(dk.Bytes()) }
func ekSize768(ek *mlkem.EncapsulationKey768) int    { return len(ek.Bytes()) }
func dkSize1024(dk *mlkem.DecapsulationKey1024) int  { return len(dk.Bytes()) }
func ekSize1024(ek *mlkem.EncapsulationKey1024) int  { return len(ek.Bytes()) }

func ExampleGenerateKey1024() {
	dk, err := mlkem.GenerateKey1024()
	fmt.Println(err, len(dk.Bytes()))
	k, c := dk.EncapsulationKey().Encapsulate()
	k2, err := dk.Decapsulate(c)
	fmt.Println(len(c), err, hex.EncodeToString(k) == hex.EncodeToString(k2))
	dk7, _ := mlkem.GenerateKey768()
	ek7 := dk7.EncapsulationKey()
	ek4 := dk.EncapsulationKey()
	fmt.Println(dkSize768(dk7), ekSize768(ek7), dkSize1024(dk), ekSize1024(ek4))
	// Output:
	// <nil> 64
	// 1568 <nil> true
	// 64 1184 64 1568
}

var sink byte

func BenchmarkRoundTrip768(b *testing.B) {
	dk, _ := mlkem.NewDecapsulationKey768(testSeed())
	ek := dk.EncapsulationKey()
	for i := 0; i < b.N; i++ {
		k, c := ek.Encapsulate()
		k2, _ := dk.Decapsulate(c)
		sink += k[0] ^ k2[0]
	}
}
