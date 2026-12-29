#!/usr/bin/env python3
"""Writes tables.blood from the tables of the Go package golang.org/x/net/html.

  python3 make_tables.py "$(go mod download -json golang.org/x/net@v0.65.0 | jq -r .Dir)/html" > tables.blood
"""
import re
import sys

source = sys.argv[1]


def read(name):
    return open(f"{source}/{name}", encoding="utf-8").read()


def go_map(text, name):
    body = re.search(r"var " + name + r" = map\[string\]\w+\{\n(.*?)\n\}", text, re.S).group(1)
    return re.findall(r'^\s*"([^"]*)":\s*(.*?),(?:\s*//.*)?$', body, re.M)


def variant(name):
    return "".join(part[:1].upper() + part[1:] for part in re.split(r"[-]", name))


def words(name, doc, names, width=110):
    """A sorted list of names as one text, each followed by a space."""
    lines, line = [], ""
    for word in names:
        if len(line) + len(word) > width:
            lines.append(line)
            line = ""
        line += word + " "
    lines.append(line)
    print(f"/// {doc}")
    print(f"pub const {name}: [str; {len(lines)}] = [")
    for line in lines:
        print(f'    "{line.strip()}",')
    print("]\n")


# Tags: every element name the parser, the cleaning and the layout tell apart.
used = set(re.findall(r"\ba\.([A-Z]\w*)", read("parse.go"))) - {"Atom", "Lookup", "Key", "Val", "Namespace", "Attr"}
named = {"AnnotationXml": "annotation-xml", "ForeignObject": "foreignObject"}
tags = {named.get(atom, atom.lower()) for atom in used}
tags |= {name for name, _ in go_map(read("const.go"), "isSpecialElementMap")}
tags |= {name for name, _ in go_map(read("foreign.go"), "breakout")}
tags |= set("""a abbr acronym area article aside b bdi bdo blockquote br caption center cite code col colgroup data dd
del details dfn div dl dt em figcaption figure font footer h1 h2 h3 h4 h5 h6 header hgroup hr i img ins kbd li map mark
nav ol p pre q rp rt rtc ruby s samp small span strike strong style sub summary sup table tbody td th thead time tr tt u
ul var wbr""".split())
tags = sorted(tags)
special = {name for name, _ in go_map(read("const.go"), "isSpecialElementMap")}
breakout = {name for name, _ in go_map(read("foreign.go"), "breakout")}

print("""/// Made by make_tables.py from golang.org/x/net/html (BSD licence, see LICENSE). Don't edit.
namespace emailpage.html

/// The element names the parser tells apart. `Other` is any other name.
@derive(Copy, Eq, Hash)
pub enum Tag {
    Other""")
for tag in tags:
    print(f"    {variant(tag)}")
print("}\n")
print(f"/// The tags by name, sorted by their bytes.")
print(f"const TAG_NAMES: [str; {len(tags)}] = [")
for tag in tags:
    print(f'    "{tag}",')
print("]\n")
print(f"const TAGS: [Tag; {len(tags)}] = [")
for tag in tags:
    print(f"    Tag.{variant(tag)},")
print("]\n")


def matcher(function, doc, names):
    print(f"/// {doc}")
    print(f"pub fn Tag.{function}(t: Tag) -> bool {{\n    match t {{")
    row = "        "
    rows = []
    for index, name in enumerate(sorted(names)):
        piece = ("" if index == 0 else "| ") + "." + variant(name) + " "
        if len(row) + len(piece) > 110:
            rows.append(row.rstrip())
            row = "            "
        row += piece
    rows.append(row + "=> true")
    print("\n".join(rows))
    print("        _ => false\n    }\n}\n")


matcher("is_special", "Elements with their own parsing rules, as section 12.2.4.2 of the HTML standard lists them.", special)
matcher("breaks_out", "Elements that end MathML and SVG, as section 12.2.6.5 lists them.", breakout)

for name, table, doc in [
    ("SVG_TAGS", "svgTagNameAdjustments", "SVG element names with capitals."),
    ("SVG_ATTRIBUTES", "svgAttributeAdjustments", "SVG attribute names with capitals."),
]:
    values = sorted(value.strip('"') for _, value in go_map(read("foreign.go"), table))
    words(name, doc, values)

entities = {}
text = read("entity.go")
for name, value in re.findall(r"^\s*\"(\w+;?)\":\s*'\\U([0-9A-F]{8})',$", text, re.M):
    entities[name] = (int(value, 16), 0)
for name, one, two in re.findall(r"^\s*\"(\w+;?)\":\s*\{'\\u([0-9A-F]{4})', '\\u([0-9A-F]{4})'\},$", text, re.M):
    entities[name] = (int(one, 16), int(two, 16))
names = sorted(entities)
assert len(names) == 2231, len(names)
print("/// The names of characters, such as `amp;`, sorted by their bytes and written one after the other.")
print("/// ENTITY_STARTS says where each one starts, and ENTITY_VALUES has the one or two characters it stands for.")
print('const ENTITY_NAMES: str = "' + "".join(names) + '"\n')
starts, at = [], 0
for name in names:
    starts.append(at)
    at += len(name)
starts.append(at)


def numbers(name, kind, values):
    print(f"const {name}: [{kind}; {len(values)}] = [")
    for index in range(0, len(values), 16):
        print("    " + ", ".join(str(value) for value in values[index:index + 16]) + ",")
    print("]\n")


numbers("ENTITY_STARTS", "u32", starts)
numbers("ENTITY_VALUES", "u32", [character for name in names for character in entities[name]])
