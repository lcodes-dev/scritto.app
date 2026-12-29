#!/usr/bin/env python3
"""Writes mailmessage/charsets.blood: the names encodings go by, and the characters of those that have one byte for each,
as the Go package golang.org/x/text has them. It needs Go. Run it in app/."""
import json
import re
import subprocess
import tempfile
from pathlib import Path

# What iconv calls the encodings with more than one byte for a character.
ICONV = {
    "gbk": "GB18030", "gb18030": "GB18030", "big5": "BIG5-HKSCS", "eucjp": "EUC-JP", "iso2022jp": "ISO-2022-JP", "shiftJIS": "CP932",
    "euckr": "CP949", "utf16be": "UTF-16BE", "utf16le": "UTF-16LE",
}
UPPER_HALVES = """package main
import ("encoding/json"; "os"; "golang.org/x/text/encoding/htmlindex")
func main() {
	upper := make([]byte, 128)
	for i := range upper { upper[i] = byte(128 + i) }
	answers := map[string]string{}
	for _, label := range os.Args[1:] {
		encoding, err := htmlindex.Get(label)
		if err != nil { panic(err) }
		text, _ := encoding.NewDecoder().Bytes(upper)
		answers[label] = string(text)
	}
	json.NewEncoder(os.Stdout).Encode(answers)
}
"""


MODULE = tempfile.TemporaryDirectory()


def go(*arguments):
    return subprocess.run(["go", *arguments], cwd=MODULE.name, check=True, capture_output=True, text=True).stdout


def upper_halves(labels):
    return json.loads(go("run", ".", *labels))


def wrapped(rows):
    lines, line = [], ""
    for row in rows:
        if line and len(line) + len(row) > 110:
            lines.append(line)
            line = ""
        line = f"{line}, {row}" if line else row
    return "".join(f"    {l}\n" for l in [*lines, line])


Path(MODULE.name, "main.go").write_text(UPPER_HALVES)
go("mod", "init", "charsets")
go("get", "golang.org/x/text@v0.45.0")
source = Path(go("list", "-m", "-f", "{{.Dir}}", "golang.org/x/text").strip(), "encoding/htmlindex/tables.go").read_text()
kinds = dict(re.findall(r'"([^"]+)":\s+(\w+),', source[source.index("var nameMap"):]))
single = {label: kind for label, kind in kinds.items() if kind not in ICONV and kind not in ("utf8", "replacement", "xUserDefined")}
halves = upper_halves(single)
tables = sorted(set(halves.values()))
names = {label: ICONV[kind] for label, kind in kinds.items() if kind in ICONV}
names |= {label: "UTF-8" for label, kind in kinds.items() if kind == "utf8"}
names |= {label: str(tables.index(half)) for label, half in halves.items()}
Path("mailmessage/charsets.blood").write_text(
    "/// Made by tools/make_charsets.py; don't edit.\nnamespace mailmessage\n\n"
    "/// The names encodings go by, in order, with the encoding's place in UPPER_HALVES or what `iconv` calls it.\n"
    f"const ENCODINGS: [(str, str); {len(names)}] = [\n" + wrapped(f'("{label}", "{name}")' for label, name in sorted(names.items())) + "]\n\n"
    "/// The characters of bytes 0x80 to 0xFF, for each encoding whose lower half is ASCII.\n"
    f"const UPPER_HALVES: [str; {len(tables)}] = [\n"
    + "".join('    "' + "".join(c if c.isalnum() or c == "\ufffd" else f"\\u{{{ord(c):x}}}" for c in table) + '"\n' for table in tables) + "]\n")
