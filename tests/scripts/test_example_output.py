"""Regression tests for scripts/example_output.py (Round 3, 06#18):
`// Unordered output:` survives a rewrite, and an example whose body holds a
raw string or a line comment with braces is delimited correctly."""
import os, sys, tempfile, unittest

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "scripts"))
import example_output as eo  # noqa: E402

SRC = """package x_test

func ExampleA() {
	s := `
}
{`
	fmt.Println(s) // a } in a comment
	if true { fmt.Println("}") }
	// Unordered output:
	// b
	// a
}

func ExampleB() {
	fmt.Println(1)
	// Output:
	// 1
}
"""


class ExampleOutputTest(unittest.TestCase):
    def test_blocks(self):
        lines = SRC.split("\n")
        exs = eo.examples(lines)
        self.assertEqual([n for n, _, _ in exs], ["ExampleA", "ExampleB"])
        _, s, e = exs[0]
        self.assertEqual(lines[e], "}")
        self.assertEqual(lines[e - 1], "\t// a")

    def test_unordered_kept(self):
        with tempfile.TemporaryDirectory() as d:
            p = os.path.join(d, "example_test.go")
            open(p, "w").write(SRC)
            eo.rewrite(p, {"ExampleA": ["x", "y"], "ExampleB": ["2"]})
            got = open(p).read()
        self.assertIn("\t// Unordered output:\n\t// x\n\t// y\n}", got)
        self.assertIn("\t// Output:\n\t// 2\n}", got)
        self.assertNotIn("// b", got)


if __name__ == "__main__":
    unittest.main()
