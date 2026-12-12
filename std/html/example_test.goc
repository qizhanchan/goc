package html_test

import (
	"fmt"
	"html"
)

func Example() {
	for _, s := range []string{"", "plain", `<a href="x">Tom & Jerry's</a>`, "&&<<>>\"\"''", "ünïcødé <b>"} {
		e := html.EscapeString(s)
		fmt.Printf("%q -> %q -> %v\n", s, e, html.UnescapeString(e) == s)
	}
	for _, s := range []string{
		"&lt;b&gt;bold&lt;/b&gt;", "&amp;amp;", "&aacute; &#225; &#xE1; &#XE1;", "&notit; &notin; &not",
		"&ampx &amp &lt3", "&#0; &#x110000; &#xD800; &#128; &#x9F; &#65", "&#; &#x; &# &", "a & b && c",
		"&NotEqualTilde; &nvlt; &bne;", "&unknownentity; &Afr; &copy;", "&quot&quot;&apos;", "end with &", "&&amp;&",
		"&AMP;&LT;&GT", "&frac12;&frac34x", "&#x1F600;&#128512;",
	} {
		fmt.Printf("%q -> %q\n", s, html.UnescapeString(s))
	}

	// Larger: a 1 MB-ish document escaped and unescaped a few times.
	doc := ""
	for i := 0; i < 2000; i++ {
		doc += "<p class=\"x\">Fish & chips 'n' stuff &copy; 2026 &#x263A; &rarr; done</p>\n"
	}
	total := 0
	for r := 0; r < 4; r++ {
		e := html.EscapeString(doc)
		u := html.UnescapeString(e)
		u2 := html.UnescapeString(doc)
		total += len(e) + len(u) + len(u2)
	}
	fmt.Println("big", len(doc), total)
	// Output:
	// "" -> "" -> true
	// "plain" -> "plain" -> true
	// "<a href=\"x\">Tom & Jerry's</a>" -> "&lt;a href=&#34;x&#34;&gt;Tom &amp; Jerry&#39;s&lt;/a&gt;" -> true
	// "&&<<>>\"\"''" -> "&amp;&amp;&lt;&lt;&gt;&gt;&#34;&#34;&#39;&#39;" -> true
	// "ünïcødé <b>" -> "ünïcødé &lt;b&gt;" -> true
	// "&lt;b&gt;bold&lt;/b&gt;" -> "<b>bold</b>"
	// "&amp;amp;" -> "&amp;"
	// "&aacute; &#225; &#xE1; &#XE1;" -> "á á á á"
	// "&notit; &notin; &not" -> "¬it; ∉ ¬"
	// "&ampx &amp &lt3" -> "&x & <3"
	// "&#0; &#x110000; &#xD800; &#128; &#x9F; &#65" -> "� � � € Ÿ A"
	// "&#; &#x; &# &" -> "&#; � &# &"
	// "a & b && c" -> "a & b && c"
	// "&NotEqualTilde; &nvlt; &bne;" -> "≂̸ <⃒ =⃥"
	// "&unknownentity; &Afr; &copy;" -> "&unknownentity; 𝔄 ©"
	// "&quot&quot;&apos;" -> "\"\"'"
	// "end with &" -> "end with &"
	// "&&amp;&" -> "&&&"
	// "&AMP;&LT;&GT" -> "&<>"
	// "&frac12;&frac34x" -> "½¾x"
	// "&#x1F600;&#128512;" -> "😀😀"
	// big 146000 2008000
}
