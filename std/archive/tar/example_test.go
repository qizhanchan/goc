package tar_test

import (
	"archive/tar"
	"bytes"
	"compress/flate"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"
)

var _ = flate.NewReader
var _ = hex.DecodeString
var _ = crc32.ChecksumIEEE
var _ = fs.ModeDir
var _ = strings.Repeat
var _ = time.UTC

func closeVia(tw *tar.Writer) error { return tw.Close() }

func nextVia(tr *tar.Reader) error {
	_, err := tr.Next()
	return err
}

func Example_minimal() {
	// Create and add some files to the archive.
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	var files = []struct {
		Name, Body string
	}{
		{"readme.txt", "This archive contains some text files."},
		{"gopher.txt", "Gopher names:\nGeorge\nGeoffrey\nGonzo"},
		{"todo.txt", "Get animal handling license."},
	}
	for _, file := range files {
		hdr := &tar.Header{
			Name: file.Name,
			Mode: 0600,
			Size: int64(len(file.Body)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			fmt.Println(err)
		}
		if _, err := tw.Write([]byte(file.Body)); err != nil {
			fmt.Println(err)
		}
	}
	if err := closeVia(tw); err != nil {
		fmt.Println(err)
	}
	fmt.Println(buf.Len(), crc32.ChecksumIEEE(buf.Bytes()))

	// Open and iterate through the files in the archive.
	tr := tar.NewReader(&buf)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break // End of archive
		}
		if err != nil {
			fmt.Println(err)
			break
		}
		fmt.Printf("Contents of %s:\n", hdr.Name)
		out, err := io.ReadAll(tr)
		if err != nil {
			fmt.Println(err)
		}
		fmt.Println(string(out))
	}
	fmt.Println(nextVia(tr))
	// Output:
	// 4096 998783635
	// Contents of readme.txt:
	// This archive contains some text files.
	// Contents of gopher.txt:
	// Gopher names:
	// George
	// Geoffrey
	// Gonzo
	// Contents of todo.txt:
	// Get animal handling license.
	// EOF
}

func Example_formats() {
	t0 := time.Unix(1700000000, 0)
	hs := []tar.Header{
		{Name: "a.txt", Mode: 0644, Size: 3, ModTime: t0, Uname: "gopher", Gname: "staff", Uid: 501, Gid: 20},
		{Name: strings.Repeat("dir/", 30) + "file.txt", Mode: 0644, Size: 3, ModTime: t0},
		{Name: strings.Repeat("x", 120), Mode: 0644, Size: 3, ModTime: t0},
		{Name: "héllo.txt", Mode: 0644, Size: 3, ModTime: t0, Uname: "ünï"},
		{Name: strings.Repeat("g", 150), Linkname: strings.Repeat("l", 130), Typeflag: tar.TypeSymlink, ModTime: t0, AccessTime: t0, Format: tar.FormatGNU},
		{Name: "nano.txt", Size: 3, ModTime: time.Unix(1700000000, 123456789), Format: tar.FormatPAX},
		{Name: "rec.txt", Size: 3, ModTime: t0, PAXRecords: map[string]string{"GOLANG.pkg": "tar", "comment": "hi"}},
		{Name: "xattr.txt", Size: 3, ModTime: t0, Xattrs: map[string]string{"user.k": "v"}},
		{Name: "big.txt", Size: 3, Uid: 1 << 30, Gid: 077777777 + 1, ModTime: t0},
		{Name: "dir/", Typeflag: tar.TypeDir, Mode: 0755, ModTime: t0},
		{Name: "dev", Typeflag: tar.TypeChar, Devmajor: 1, Devminor: 3, ModTime: t0},
		{Name: "hard", Typeflag: tar.TypeLink, Linkname: "a.txt", ModTime: t0},
		{Name: "neg", Size: 3, ModTime: time.Unix(-100, 0)},
		{Name: "gnubig", Size: 3, Uid: 1 << 40, ModTime: t0, Format: tar.FormatGNU},
		{Name: "global", Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"path": "glob"}},
		{Name: "bad/", Typeflag: tar.TypeReg, Size: 0},
		{Name: "ustar-only", Size: 3, ModTime: time.Unix(1, 5), Format: tar.FormatUSTAR},
		{Name: "fifo", Typeflag: tar.TypeFifo, ModTime: t0, AccessTime: t0, ChangeTime: t0, Format: tar.FormatPAX},
		{Name: "nul\x00name", Size: 3, ModTime: t0},
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for i := range hs {
		err := tw.WriteHeader(&hs[i])
		fmt.Printf("%q %v\n", hs[i].Name, err)
		if err == nil && hs[i].Size > 0 {
			n, err := tw.Write([]byte("abcd"))
			fmt.Println(n, err)
		}
	}
	fmt.Println(tw.Flush(), tw.Close())
	fmt.Println(buf.Len(), crc32.ChecksumIEEE(buf.Bytes()))
	tr := tar.NewReader(&buf)
	for {
		h, err := tr.Next()
		if err != nil {
			fmt.Println(err)
			break
		}
		out, _ := io.ReadAll(tr)
		fmt.Println(len(h.Name), h.Linkname == "", h.Typeflag, h.Mode, h.Uid, h.Gid, h.Uname, h.Gname, h.ModTime.UnixNano(), h.AccessTime.Unix(), h.ChangeTime.Unix(), h.Devmajor, h.Devminor, len(h.PAXRecords), h.Xattrs["user.k"], h.Format.String(), string(out)+"|")
	}
	// Output:
	// "a.txt" <nil>
	// 3 archive/tar: write too long
	// "dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/dir/file.txt" <nil>
	// 3 archive/tar: write too long
	// "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" <nil>
	// 3 archive/tar: write too long
	// "héllo.txt" <nil>
	// 3 archive/tar: write too long
	// "gggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggg" <nil>
	// "nano.txt" <nil>
	// 3 archive/tar: write too long
	// "rec.txt" <nil>
	// 3 archive/tar: write too long
	// "xattr.txt" <nil>
	// 3 archive/tar: write too long
	// "big.txt" <nil>
	// 3 archive/tar: write too long
	// "dir/" <nil>
	// "dev" <nil>
	// "hard" <nil>
	// "neg" <nil>
	// 3 archive/tar: write too long
	// "gnubig" <nil>
	// 3 archive/tar: write too long
	// "global" <nil>
	// "bad/" archive/tar: cannot encode header: filename may not have trailing slash
	// "ustar-only" <nil>
	// 3 archive/tar: write too long
	// "fifo" <nil>
	// "nul\x00name" archive/tar: cannot encode header: invalid PAX record: "path = nul\x00name"
	// <nil> <nil>
	// 26112 2199090065
	// 5 true 48 420 501 20 gopher staff 1700000000000000000 -62135596800 -62135596800 0 0 0  USTAR abc|
	// 128 true 48 420 0 0   1700000000000000000 -62135596800 -62135596800 0 0 0  USTAR abc|
	// 120 true 48 420 0 0   1700000000000000000 -62135596800 -62135596800 0 0 1  PAX abc|
	// 10 true 48 420 0 0 ünï  1700000000000000000 -62135596800 -62135596800 0 0 2  PAX abc|
	// 150 false 50 0 0 0   1700000000000000000 1700000000 -62135596800 0 0 0  GNU |
	// 8 true 48 0 0 0   1700000000123456789 -62135596800 -62135596800 0 0 1  PAX abc|
	// 7 true 48 0 0 0   1700000000000000000 -62135596800 -62135596800 0 0 2  PAX abc|
	// 9 true 48 0 0 0   1700000000000000000 -62135596800 -62135596800 0 0 1 v PAX abc|
	// 7 true 48 0 1073741824 16777216   1700000000000000000 -62135596800 -62135596800 0 0 2  PAX abc|
	// 4 true 53 493 0 0   1700000000000000000 -62135596800 -62135596800 0 0 0  USTAR |
	// 3 true 51 0 0 0   1700000000000000000 -62135596800 -62135596800 1 3 0  USTAR |
	// 4 false 49 0 0 0   1700000000000000000 -62135596800 -62135596800 0 0 0  USTAR |
	// 3 true 48 0 0 0   -100000000000 -62135596800 -62135596800 0 0 1  PAX abc|
	// 6 true 48 0 1099511627776 0   1700000000000000000 -62135596800 -62135596800 0 0 0  GNU abc|
	// 4 true 103 0 0 0   -6795364578871345152 -62135596800 -62135596800 0 0 1  PAX |
	// 10 true 48 0 0 0   1000000000 -62135596800 -62135596800 0 0 0  USTAR abc|
	// 4 true 54 0 0 0   1700000000000000000 1700000000 1700000000 0 0 2  PAX |
	// EOF
}

type info struct {
	name string
	size int64
	mode fs.FileMode
	mod  time.Time
}

func (fi info) Name() string       { return fi.name }
func (fi info) Size() int64        { return fi.size }
func (fi info) Mode() fs.FileMode  { return fi.mode }
func (fi info) ModTime() time.Time { return fi.mod }
func (fi info) IsDir() bool        { return fi.mode.IsDir() }
func (fi info) Sys() any           { return nil }

func namesOf(fi tar.FileInfoNames) string {
	u, _ := fi.Uname()
	g, _ := fi.Gname()
	return u + ":" + g
}

func Example_header() {
	fmt.Println(tar.FormatUnknown.String(), tar.FormatUSTAR.String(), tar.FormatPAX.String(), tar.FormatGNU.String(), (tar.FormatUSTAR | tar.FormatPAX).String())
	fmt.Printf("%q\n", []byte{tar.TypeReg, tar.TypeRegA, tar.TypeLink, tar.TypeSymlink, tar.TypeChar, tar.TypeBlock, tar.TypeDir, tar.TypeFifo, tar.TypeCont, tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNUSparse, tar.TypeGNULongName, tar.TypeGNULongLink})
	t0 := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, fi := range []info{
		{"file.go", 1234, 0644, t0},
		{"dir", 0, fs.ModeDir | 0755, t0},
		{"link", 0, fs.ModeSymlink | 0777, t0},
		{"tty", 0, fs.ModeDevice | fs.ModeCharDevice | 0620, t0},
		{"disk", 0, fs.ModeDevice | 0660, t0},
		{"pipe", 0, fs.ModeNamedPipe | 0600, t0},
		{"suid", 10, fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky | 0755, t0},
		{"sock", 0, fs.ModeSocket | 0600, t0},
		{"irregular", 0, fs.ModeIrregular | 0600, t0},
	} {
		h, err := tar.FileInfoHeader(fi, "target")
		if err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Printf("%q %c %o %d %q %s\n", h.Name, h.Typeflag, h.Mode, h.Size, h.Linkname, h.ModTime.String())
		hfi := h.FileInfo()
		fmt.Println(hfi.Name(), hfi.Size(), hfi.Mode().String(), hfi.ModTime().String(), hfi.IsDir())
		_ = hfi.Sys()
	}
	h := tar.Header{Name: "a/b/", Mode: 040755}
	fi := h.FileInfo()
	fmt.Println(fi.Name(), fi.Mode().String())
	h = tar.Header{Name: "x", Mode: 0100644 | 01000}
	fmt.Println(h.FileInfo().Mode().String())
	for _, m := range []int64{010644, 0120777, 060600, 020600, 0140600} {
		h = tar.Header{Name: "m", Mode: m}
		fmt.Println(h.FileInfo().Mode().String())
	}
	_ = namesOf
	// Output:
	// <unknown> USTAR PAX GNU (USTAR | PAX)
	// "0\x001234567xgSLK"
	// "file.go" 0 644 1234 "" 2020-01-02 03:04:05 +0000 UTC
	// file.go 1234 -rw-r--r-- 2020-01-02 03:04:05 +0000 UTC false
	// "dir/" 5 755 0 "" 2020-01-02 03:04:05 +0000 UTC
	// dir 0 drwxr-xr-x 2020-01-02 03:04:05 +0000 UTC true
	// "link" 2 777 0 "target" 2020-01-02 03:04:05 +0000 UTC
	// link 0 Lrwxrwxrwx 2020-01-02 03:04:05 +0000 UTC false
	// "tty" 3 620 0 "" 2020-01-02 03:04:05 +0000 UTC
	// tty 0 Dcrw--w---- 2020-01-02 03:04:05 +0000 UTC false
	// "disk" 4 660 0 "" 2020-01-02 03:04:05 +0000 UTC
	// disk 0 Drw-rw---- 2020-01-02 03:04:05 +0000 UTC false
	// "pipe" 6 600 0 "" 2020-01-02 03:04:05 +0000 UTC
	// pipe 0 prw------- 2020-01-02 03:04:05 +0000 UTC false
	// "suid" 0 7755 10 "" 2020-01-02 03:04:05 +0000 UTC
	// suid 10 ugtrwxr-xr-x 2020-01-02 03:04:05 +0000 UTC false
	// archive/tar: sockets not supported
	// archive/tar: unknown file mode ?rw-------
	// b drwxr-xr-x
	// trw-r--r--
	// prw-r--r--
	// Lrwxrwxrwx
	// Drw-------
	// Dcrw-------
	// Srw-------
}

func Example_errors() {
	fmt.Println(tar.ErrHeader, tar.ErrWriteTooLong, tar.ErrFieldTooLong, tar.ErrWriteAfterClose, tar.ErrInsecurePath)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	tw.WriteHeader(&tar.Header{Name: "short", Size: 2})
	n, err := tw.Write([]byte("abc"))
	fmt.Println(n, err == tar.ErrWriteTooLong, err)
	tw.WriteHeader(&tar.Header{Name: "missing", Size: 5})
	tw.Write([]byte("ab"))
	fmt.Println(tw.Flush())
	fmt.Println(tw.WriteHeader(&tar.Header{Name: "next"}))
	fmt.Println(tw.Close())

	var buf2 bytes.Buffer
	tw2 := tar.NewWriter(&buf2)
	fmt.Println(tw2.WriteHeader(&tar.Header{Name: "x", Typeflag: tar.TypeXHeader}))
	fmt.Println(tw2.WriteHeader(&tar.Header{Name: strings.Repeat("y", 200), Format: tar.FormatUSTAR}))
	fmt.Println(tw2.WriteHeader(&tar.Header{Name: "global", Typeflag: tar.TypeXGlobalHeader, Size: 5}))
	fmt.Println(tw2.WriteHeader(&tar.Header{Name: "neg", Size: -1}))
	fmt.Println(tw2.Close(), tw2.Close())
	_, err = tw2.Write([]byte("z"))
	fmt.Println(err == tar.ErrWriteAfterClose)
	fmt.Println(tw2.WriteHeader(&tar.Header{Name: "late"}))

	bad := make([]byte, 512)
	copy(bad, "garbage header")
	tr := tar.NewReader(bytes.NewReader(bad))
	_, err = tr.Next()
	fmt.Println(err == tar.ErrHeader, err)
	_, err = tr.Next()
	fmt.Println(err)
	tr = tar.NewReader(bytes.NewReader(nil))
	_, err = tr.Next()
	fmt.Println(err)
	tr = tar.NewReader(bytes.NewReader(buf2.Bytes()[:600]))
	_, err = tr.Next()
	fmt.Println(err)
	// Output:
	// archive/tar: invalid tar header archive/tar: write too long archive/tar: header field too long archive/tar: write after close archive/tar: insecure file path
	// 2 true archive/tar: write too long
	// archive/tar: missed writing 3 bytes
	// archive/tar: missed writing 3 bytes
	// archive/tar: missed writing 3 bytes
	// archive/tar: cannot encode header: cannot manually encode TypeXHeader, TypeGNULongName, or TypeGNULongLink headers
	// archive/tar: cannot encode header: Format specifies USTAR; and USTAR cannot encode Name="yyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyy"
	// archive/tar: cannot encode header: only PAXRecords should be set for TypeXGlobalHeader
	// archive/tar: cannot encode header: negative size on header-only type
	// <nil> <nil>
	// true
	// archive/tar: write after close
	// true archive/tar: invalid tar header
	// archive/tar: invalid tar header
	// EOF
	// unexpected EOF
}

func readArchive(compressedHex string) {
	c, _ := hex.DecodeString(compressedHex)
	data, err := io.ReadAll(flate.NewReader(bytes.NewReader(c)))
	if err != nil {
		fmt.Println(err)
	}
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := tr.Next()
		if err != nil {
			fmt.Println(err)
			break
		}
		buf := make([]byte, 100)
		n, err := tr.Read(buf)
		rest, err2 := io.ReadAll(tr)
		fmt.Printf("%c %q %q %d %o %d %d %q %q %d %d %d %s\n", h.Typeflag, h.Name, h.Linkname, h.Size, h.Mode, h.Uid, h.Gid, h.Uname, h.Gname, h.ModTime.Unix(), h.AccessTime.Unix(), h.ChangeTime.Unix(), h.Format.String())
		out := append(buf[:n], rest...)
		fmt.Println(n, err, len(out), crc32.ChecksumIEEE(out), err2)
	}
}

// Go's testdata: sparse-formats.tar (GNU old/0.0/0.1/1.0 and PAX sparse files).
const sparseHex = "ed9bcd6edc461084e5ab9e42b9dbf254cf1f79d035ce290860e40136f13a50624b82560e9c3c7dd845dbf06ed4920bca6a1d98231012a6c8e67ec52dcef0479babd5f566fdecb78b77477b6b696aad14ff8d5ed3e7bfd990fb11cc7a2fc57a9ed6b39c6b3b3a7979f408eddde666757d7272f46af5e7f9ab3bd6bb4f7f903b1f7c08fece417f0dfafb56ff934f6590eed83b82bd23d83b82bda3dfde6f417d0bea5b50df82fa39a89f83fa39a89f83fa25a85f82fa25a85f82fa35a85f83fa35a85f83fa6dbbfe93dde3df82fdb4603f2dd84f0f387a50bf07f5fbedf511a404414a10a40429a81fe400410e10e400410e10e400410e10e400410e10e4003b39d83dfe08f280200f08f280200f08f280200f08f280200f08f280200f6841fd200708728020070872802007087280200716e4c0821cd84e0e768fbf0579b0200f16e4c1823c5890070bf260411e2cc8830579b0200f168c0b16e4c0821c5890030b7260410e2cc8810539b0200716e4c07672f0afe31fe4c1823c5890070bf260411e2cc883ede46169fb692f2ef7f9f3dd62f057de4e9fffb47affc37af56a7dbd399d2621e5f966be22bcbadc9cbf7f964ed3beafff001f6378fd67bdf03c85daa6d3fcc9fb47bbfe9b3ecac1aeff0edb2c9fbcf8f1e7d3f9a09f6eceff5e9f594ac7d63fefbe78f7f6973797bffeb1391bebf1f61697af5f6fd6376738b6babbc55f37eb8d0bb7ad9fc5f5abb87e17d71fef58bfdcc60b7583ac6e50d50dbaba810a6d2ab4a9d0a6429b0a6d2a7456a1b30a9d55e8ac426715baa8d045852e2a7451a18b0a5d55e8aa425715baaad055856e2a7453a19b0add54e8a6427715baabd05d85ee2a7457a107157a50a107157a50a107157a54a147157a54a147157abc0bbade36b027c85b64798b2a6fd1e52d6472c8e490c921934326874c6e32b9c9e426939b4c6e327996c9b34c9e65f22c936799bcc8e445262f327991c98b4c5e65f22a935799bccae455266f327993c99b4cde64f226937799bccbe45d26ef327997c907997c90c907997c90c9ef9abe2db7620fd2fefbbbbd0f78ffc7baf1b9d6346d28f9e8242df77f97e73f4b3becf31fec3dffd30555f9987f586b7cfe93d3f2fce7eb7cfe93db96b47abb3edbfdca1cd7bc7523e3edeaea0c4ff1344f4b9d963e2de3b4c03be1bdf06e783f5c3017cc0573c15c301732cbb8905dc82e64178a0bc585e24271a1b8505da8dcb30bd585ea4273a1b9d05c682e3417ba0bdd85ce0feb42776170617061706170617061746174617461241f011309131113191321d38c4f7536607660b6801e8026802e8036803e804620cfde51a517a019a01ba01da01fa021a023a025a027a8b3f154690be80b680ce80c680de80d680ee80e680ffa7cd4a8d221d022d023d024d025b84dcb14efab3cff4f397dc9987e7ffe66bd9721e0cbe77fadb17ffa0aa6baccff96f9dfd20e3cffc3fedfff99dfe9fd90ff69c8b2f9fd9f65fef738f33fdb9ea8fd7e79edb76fb67bcf2fa6de74efcc6ffab2ec4c1cafd7ab379fe6944bd8fe97e3ffc34f01f7e4df3e1bff53ef651efffb32fe3f469b2ee830fde469f1bffab48cdee39df05e7005ef870be682b9602e980be642661917b20bd985ec4271a1b8505c282e1417aa0b957b76a1ba505d682e34179a0bcd85e64277a1bbd0f9615de82e0c2e0c2e0c2e0c2e0c2e8c2e8c2e1074241f011309131113191321d38c4f7536607660b6801e8026802e8036803e804620cfde51a517a019a01ba01da01fa021a023a025a027a8b3f154690be80b680ce80c680de80d680ee80e680ffa7cd4a8d221d022d023d024d025d0a6e53cf8adb665feff6db7f5c5fe07b5fbe6ff29958fffffdd3bdfff4fd51e75fc3fe4ff7f1ffcf82f67ffa52d6d694bfb06db3f"

// Go's testdata: star.tar and v7.tar.
const starV7Hex = "ed56cf6b1341149ed45f60a487e8a1d08a63f1a0087567b3d99c446d8506cca537f16283098db049249b4a5b3cd493129461a190ea414925e8ad7f423c7829823721c76ee241c15bc453617d2fdd4da7832158483c643e4866e6bd6fdecc24fb7d3b762e655933a59512191c3480696854d39919d318d534c64c06e32e6294319d4563f198cee29837e351c8932160d92ea58ab0c5b4bd9a2be4d3762f5e26bfd4f79080e05094fc7f88bfa9d80ff278f03b0fad924d14461536ea5f1fac01f4d53f8bcafa8f0345e97f08fa9f2f1496accccc8342eeb41283828282c2a8bdff077cffa7941a864189fffa2774fff58f711f07f7ffb8aec1d8d44c9d50f5ef0c1ed2fd3ff4f1facbcaa55b56e5e411ebdd9e6ef21fdb95ead38b2eff36edf2eff361f89a0d63cc8176639d9004d46f4cb638dd6bf264dbab8bf3b785fef3a916af48f5abf0190b9eabf32deef4d8c767c3e56cd9e51b1138d416215958e7cb6397e3bab887209e98d872b00eee2598db683679a2ed85ce40df7843c8318c45f6b998cfc2beb01ecec33ed63c05f185fc6ea78f9c0f90ffea8f713db17e80e3d2786d16d6f9edd5af260999f8e5d5afbd703b735ec1fc06d4fb79af261dd7f34ad9622695be9fcd588f32451b2387406e3ebb407617c7c6c9fb49b278f6c4380671dd29a8fffaed3b6718f7ffbefa17eeffbefe991955fa1f06a4fbffbfeabfc33f77c3aa848ea8ff0e7f67aed6e52f203f19c698036d19f8583fe03f011d88fadf91fc624ed27f2d22f9450ffd8b7ed10693d914fca2ecf3317ef753adeb175dfd835facfcc52f908bf391b329f90591fca221f845d9f70b59ffb25fec5d39f08b84e0177cbdeb031d5e2b57752e439e431b18877af215141414461b7f00"

func Example_sparse() {
	readArchive(sparseHex)
	// Output:
	// S "sparse-gnu" "" 200 644 1000 1000 "david" "david" 1392395740 -62135596800 -62135596800 GNU
	// 100 <nil> 200 1400234450 <nil>
	// 0 "sparse-posix-0.0" "" 200 644 1000 1000 "david" "david" 1392342187 -62135596800 -62135596800 PAX
	// 100 <nil> 200 1400234450 <nil>
	// 0 "sparse-posix-0.1" "" 200 644 1000 1000 "david" "david" 1392340456 -62135596800 -62135596800 PAX
	// 100 <nil> 200 1400234450 <nil>
	// 0 "sparse-posix-1.0" "" 200 644 1000 1000 "david" "david" 1392337404 -62135596800 -62135596800 PAX
	// 100 <nil> 200 1400234450 <nil>
	// 0 "end" "" 4 644 1000 1000 "david" "david" 1392398319 -62135596800 -62135596800 GNU
	// 4 EOF 4 2393995706 <nil>
	// EOF
}

func Example_starV7() {
	readArchive(starV7Hex)
	// Output:
	// 0 "small.txt" "" 5 640 73025 5000 "dsymonds" "eng" 1244592783 1244592783 1244592783 <unknown>
	// 5 EOF 5 1824360700 <nil>
	// 0 "small2.txt" "" 11 640 73025 5000 "dsymonds" "eng" 1244592783 1244592783 1244592783 <unknown>
	// 11 EOF 11 3719038131 <nil>
	// EOF
}

var sink int

func BenchmarkWrite(b *testing.B) {
	data := bytes.Repeat([]byte("tar data 0123456789\n"), 5000)
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		for j := 0; j < 10; j++ {
			tw.WriteHeader(&tar.Header{Name: "file" + string(rune('a'+j)), Size: int64(len(data)) / 10, Mode: 0644})
			tw.Write(data[:len(data)/10])
		}
		tw.Close()
		sink += buf.Len()
	}
}

func BenchmarkRead(b *testing.B) {
	data := bytes.Repeat([]byte("tar data 0123456789\n"), 5000)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for j := 0; j < 10; j++ {
		tw.WriteHeader(&tar.Header{Name: "file" + string(rune('a'+j)), Size: int64(len(data)) / 10, Mode: 0644})
		tw.Write(data[:len(data)/10])
	}
	tw.Close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tr := tar.NewReader(bytes.NewReader(buf.Bytes()))
		for {
			_, err := tr.Next()
			if err != nil {
				break
			}
			out, _ := io.ReadAll(tr)
			sink += len(out)
		}
	}
}
