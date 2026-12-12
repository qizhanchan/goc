package pkix_test

import (
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"fmt"
	"math/big"
	"time"
)

var _ = asn1.Marshal
var _ = hex.EncodeToString
var _ = big.NewInt
var _ = time.Now

func testName() pkix.Name {
	return pkix.Name{
		Country:            []string{"US"},
		Organization:       []string{"Gopher, Inc.", "Acme"},
		OrganizationalUnit: []string{"Crypto"},
		Locality:           []string{"Mountain View"},
		Province:           []string{"CA"},
		StreetAddress:      []string{"1 Main St"},
		PostalCode:         []string{"94043"},
		SerialNumber:       "1234",
		CommonName:         " gopher.example ",
	}
}

func ExampleName_String() {
	n := testName()
	fmt.Println(n.String())

	n.ExtraNames = []pkix.AttributeTypeAndValue{
		{Type: asn1.ObjectIdentifier{2, 5, 4, 3}, Value: "override"},
		{Type: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 1}, Value: "#admin@example.com"},
	}
	fmt.Println(n.String())
	fmt.Println(pkix.Name{CommonName: "a+b;c<d>\"e\\"}.String())
	// Output:
	// SERIALNUMBER=1234,CN=\ gopher.example\ ,OU=Crypto,O=Gopher\, Inc.+O=Acme,POSTALCODE=94043,STREET=1 Main St,L=Mountain View,ST=CA,C=US
	// 1.2.840.113549.1.9.1=\#admin@example.com,CN=override,SERIALNUMBER=1234,OU=Crypto,O=Gopher\, Inc.+O=Acme,POSTALCODE=94043,STREET=1 Main St,L=Mountain View,ST=CA,C=US
	// CN=a\+b\;c\<d\>\"e\\
}

func ExampleName_ToRDNSequence() {
	n := testName()
	rdns := n.ToRDNSequence()
	fmt.Println(len(rdns))
	for _, rdn := range rdns {
		sep := ""
		for _, atv := range rdn {
			fmt.Print(sep, atv.Type.String(), "=[", atv.Value, "]")
			sep = " | "
		}
		fmt.Println()
	}
	fmt.Println(rdns.String())
	// Output:
	// 9
	// 2.5.4.6=[US]
	// 2.5.4.8=[CA]
	// 2.5.4.7=[Mountain View]
	// 2.5.4.9=[1 Main St]
	// 2.5.4.17=[94043]
	// 2.5.4.10=[Gopher, Inc.] | 2.5.4.10=[Acme]
	// 2.5.4.11=[Crypto]
	// 2.5.4.3=[ gopher.example ]
	// 2.5.4.5=[1234]
	// SERIALNUMBER=1234,CN=\ gopher.example\ ,OU=Crypto,O=Gopher\, Inc.+O=Acme,POSTALCODE=94043,STREET=1 Main St,L=Mountain View,ST=CA,C=US
}

func ExampleName_FillFromRDNSequence() {
	rdns := pkix.RDNSequence{
		pkix.RelativeDistinguishedNameSET{{Type: asn1.ObjectIdentifier{2, 5, 4, 6}, Value: "DE"}},
		pkix.RelativeDistinguishedNameSET{
			{Type: asn1.ObjectIdentifier{2, 5, 4, 10}, Value: "Org A"},
			{Type: asn1.ObjectIdentifier{2, 5, 4, 10}, Value: "Org B"},
		},
		pkix.RelativeDistinguishedNameSET{},
		pkix.RelativeDistinguishedNameSET{{Type: asn1.ObjectIdentifier{2, 5, 4, 3}, Value: "example.com"}},
		pkix.RelativeDistinguishedNameSET{{Type: asn1.ObjectIdentifier{0, 9, 2342, 19200300, 100, 1, 25}, Value: "com"}},
		pkix.RelativeDistinguishedNameSET{{Type: asn1.ObjectIdentifier{2, 5, 4, 5}, Value: "42"}},
	}
	var n pkix.Name
	n.FillFromRDNSequence(&rdns)
	fmt.Println(n.Country, n.Organization, n.CommonName, n.SerialNumber, len(n.Names))
	fmt.Println(n.Locality, n.Province, n.StreetAddress, n.PostalCode, n.OrganizationalUnit)
	fmt.Println(n.String())
	fmt.Println(rdns.String())
	// Output:
	// [DE] [Org A Org B] example.com 42 6
	// [] [] [] [] []
	// SERIALNUMBER=42,CN=example.com,O=Org A+O=Org B,C=DE,0.9.2342.19200300.100.1.25=com
	// SERIALNUMBER=42,0.9.2342.19200300.100.1.25=com,CN=example.com,,O=Org A+O=Org B,C=DE
}

func ExampleCertificateList_HasExpired() {
	t0 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	list := pkix.CertificateList{
		TBSCertList: pkix.TBSCertificateList{
			Version:    1,
			Signature:  pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 11}},
			Issuer:     testName().ToRDNSequence(),
			ThisUpdate: t0,
			NextUpdate: t0.Add(24 * time.Hour),
			RevokedCertificates: []pkix.RevokedCertificate{
				{SerialNumber: big.NewInt(77), RevocationTime: t0, Extensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 21}, Value: []byte{10, 1, 1}}}},
			},
			Extensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 20}, Critical: true, Value: []byte{2, 1, 5}}},
		},
		SignatureAlgorithm: pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 11}},
		SignatureValue:     asn1.BitString{Bytes: []byte{0xab}, BitLength: 8},
	}
	fmt.Println(list.HasExpired(t0), list.HasExpired(t0.Add(24*time.Hour)), list.HasExpired(t0.Add(48*time.Hour)))
	tbs := &list.TBSCertList
	fmt.Println(tbs.Version, tbs.Signature.Algorithm.String(), tbs.Issuer.String())
	fmt.Println(tbs.ThisUpdate.Format(time.RFC3339), tbs.NextUpdate.Format(time.RFC3339), len(tbs.Raw))
	rc := &tbs.RevokedCertificates[0]
	fmt.Println(rc.SerialNumber.String(), rc.RevocationTime.Year(), rc.Extensions[0].Id.String())
	fmt.Println(tbs.Extensions[0].Id.String(), tbs.Extensions[0].Critical, tbs.Extensions[0].Value)
	fmt.Println(list.SignatureAlgorithm.Algorithm.String(), list.SignatureValue.BitLength, list.SignatureValue.Bytes)
	// Output:
	// false true true
	// 1 1.2.840.113549.1.1.11 SERIALNUMBER=1234,CN=\ gopher.example\ ,OU=Crypto,O=Gopher\, Inc.+O=Acme,POSTALCODE=94043,STREET=1 Main St,L=Mountain View,ST=CA,C=US
	// 2024-01-01T00:00:00Z 2024-01-02T00:00:00Z 0
	// 77 2024 2.5.29.21
	// 2.5.29.20 true [2 1 5]
	// 1.2.840.113549.1.1.11 8 [171]
}

func ExampleAlgorithmIdentifier() {
	ai := pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 11}}
	der, err := asn1.Marshal(ai)
	fmt.Println(hex.EncodeToString(der), err)
	ai.Parameters = asn1.RawValue{Tag: asn1.TagNull}
	der, err = asn1.Marshal(ai)
	fmt.Println(hex.EncodeToString(der), err, ai.Parameters.Tag)

	ext := pkix.Extension{Id: asn1.ObjectIdentifier{2, 5, 29, 19}, Critical: true, Value: []byte{0x30, 0x00}}
	der, err = asn1.Marshal(ext)
	fmt.Println(hex.EncodeToString(der), err)
	var back pkix.Extension
	_, err = asn1.Unmarshal(der, &back)
	fmt.Println(back.Id.String(), back.Critical, back.Value, err)

	set := pkix.AttributeTypeAndValueSET{
		Type:  asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 14},
		Value: [][]pkix.AttributeTypeAndValue{{{Type: asn1.ObjectIdentifier{2, 5, 4, 3}, Value: "x"}}},
	}
	fmt.Println(set.Type.String(), len(set.Value), set.Value[0][0].Value)
	// Output:
	// 300b06092a864886f70d01010b <nil>
	// 300d06092a864886f70d01010b0500 <nil> 5
	// 300c0603551d130101ff04023000 <nil>
	// 2.5.29.19 true [48 0] <nil>
	// 1.2.840.113549.1.9.14 1 x
}
